package middleware

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"rapor-smk-backend/config"
	"rapor-smk-backend/models"
	"rapor-smk-backend/utils"
)

type cachedUserAuthState struct {
	ID                string          `json:"id"`
	Name              string          `json:"name"`
	Email             string          `json:"email"`
	Role              models.UserRole `json:"role"`
	NipNik            string          `json:"nip_nik"`
	Phone             string          `json:"phone"`
	DapodikID         string          `json:"dapodik_id"`
	IsActive          bool            `json:"is_active"`
	IsInitialPassword bool            `json:"is_initial_password"`
	Version           uint64          `json:"version"`
	ExpiresAt         time.Time       `json:"expires_at"`
}

const (
	userAuthCacheTTL       = 30 * time.Second
	maxLocalUserAuthCached = 2000
	ctxAuthUserKey         = "auth_user"
)

var (
	userAuthCacheMu sync.RWMutex
	userAuthCache   = make(map[string]cachedUserAuthState)
	userAuthGen     = make(map[string]uint64)
)

func (s cachedUserAuthState) toUser() models.User {
	return models.User{
		ID:                s.ID,
		Name:              s.Name,
		Email:             s.Email,
		Role:              s.Role,
		NipNik:            s.NipNik,
		Phone:             s.Phone,
		DapodikID:         s.DapodikID,
		IsActive:          s.IsActive,
		IsInitialPassword: s.IsInitialPassword,
	}
}

// GetAuthenticatedUser retrieves the live user snapshot stored by AuthMiddleware to avoid
// redundant users-table queries in downstream handlers (e.g. GET /auth/me).
func GetAuthenticatedUser(c *gin.Context) (*models.User, bool) {
	if c == nil {
		return nil, false
	}
	v, exists := c.Get(ctxAuthUserKey)
	if !exists {
		return nil, false
	}
	u, ok := v.(models.User)
	if !ok || u.ID == "" {
		return nil, false
	}
	return &u, true
}

// InvalidateUserAuthCache immediately evicts a user's cached auth state across local memory and Redis,
// bumping a monotonic generation counter so concurrent in-flight DB reads cannot re-populate stale state.
func InvalidateUserAuthCache(userID string) {
	if userID == "" {
		return
	}
	userAuthCacheMu.Lock()
	userAuthGen[userID]++
	delete(userAuthCache, userID)
	userAuthCacheMu.Unlock()

	if config.RDB != nil {
		ctx, cancel := context.WithTimeout(config.RedisCtx, 1500*time.Millisecond)
		defer cancel()
		pipe := config.RDB.Pipeline()
		pipe.Incr(ctx, utils.CacheKeyUserAuthVerPrefix+userID)
		pipe.Del(ctx, utils.CacheKeyUserAuthPrefix+userID)
		_, _ = pipe.Exec(ctx)
	}
}

// ClearUserAuthCacheForTests resets local auth cache state for unit tests.
func ClearUserAuthCacheForTests() {
	userAuthCacheMu.Lock()
	userAuthCache = make(map[string]cachedUserAuthState)
	userAuthGen = make(map[string]uint64)
	userAuthCacheMu.Unlock()
}

func currentUserAuthVersion(userID string) uint64 {
	if config.RDB != nil {
		ctx, cancel := context.WithTimeout(config.RedisCtx, 1*time.Second)
		defer cancel()
		v, err := config.RDB.Get(ctx, utils.CacheKeyUserAuthVerPrefix+userID).Uint64()
		if err == nil {
			return v
		}
		return 0
	}

	userAuthCacheMu.RLock()
	v := userAuthGen[userID]
	userAuthCacheMu.RUnlock()
	return v
}

func getLiveUserAuthState(reqCtx context.Context, userID string) (cachedUserAuthState, bool, error) {
	if reqCtx == nil {
		reqCtx = context.Background()
	}
	now := time.Now()

	// 1. Check distributed Redis cache first when available
	if config.RDB != nil {
		ctx, cancel := context.WithTimeout(config.RedisCtx, 1500*time.Millisecond)
		raw, err := config.RDB.Get(ctx, utils.CacheKeyUserAuthPrefix+userID).Bytes()
		cancel()
		if err == nil && len(raw) > 0 {
			var entry cachedUserAuthState
			if uErr := json.Unmarshal(raw, &entry); uErr == nil && entry.ID == userID {
				return entry, true, nil
			}
		}
	} else {
		userAuthCacheMu.RLock()
		entry, ok := userAuthCache[userID]
		userAuthCacheMu.RUnlock()
		if ok && now.Before(entry.ExpiresAt) {
			return entry, true, nil
		}
	}

	verBefore := currentUserAuthVersion(userID)

	var liveUser models.User
	err := config.DB.WithContext(reqCtx).
		Select("id, name, email, role, nip_nik, phone, dapodik_id, is_active, is_initial_password").
		First(&liveUser, "id = ?", userID).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return cachedUserAuthState{}, false, nil
		}
		return cachedUserAuthState{}, false, err
	}

	state := cachedUserAuthState{
		ID:                liveUser.ID,
		Name:              liveUser.Name,
		Email:             liveUser.Email,
		Role:              liveUser.Role,
		NipNik:            liveUser.NipNik,
		Phone:             liveUser.Phone,
		DapodikID:         liveUser.DapodikID,
		IsActive:          liveUser.IsActive,
		IsInitialPassword: liveUser.IsInitialPassword,
		Version:           verBefore,
		ExpiresAt:         now.Add(userAuthCacheTTL),
	}

	// Only write into cache if no invalidation occurred while the DB read was in flight
	if config.RDB != nil {
		if currentUserAuthVersion(userID) == verBefore {
			if encoded, mErr := json.Marshal(state); mErr == nil {
				ctx, cancel := context.WithTimeout(config.RedisCtx, 1500*time.Millisecond)
				_ = config.RDB.Set(ctx, utils.CacheKeyUserAuthPrefix+userID, encoded, userAuthCacheTTL).Err()
				cancel()
			}
		}
	} else {
		userAuthCacheMu.Lock()
		if userAuthGen[userID] == verBefore {
			if len(userAuthCache) >= maxLocalUserAuthCached {
				for k, v := range userAuthCache {
					if now.After(v.ExpiresAt) {
						delete(userAuthCache, k)
					}
				}
				if len(userAuthCache) >= maxLocalUserAuthCached {
					evicted := 0
					for k := range userAuthCache {
						delete(userAuthCache, k)
						evicted++
						if evicted >= maxLocalUserAuthCached/4 {
							break
						}
					}
				}
			}
			userAuthCache[userID] = state
		}
		userAuthCacheMu.Unlock()
	}

	return state, true, nil
}

func AuthMiddleware(cfg *config.Config) gin.HandlerFunc {
	return func(c *gin.Context) {
		authHeader := c.GetHeader("Authorization")
		if authHeader == "" {
			utils.Unauthorized(c, "Token otentikasi tidak ditemukan. Silakan login terlebih dahulu.")
			return
		}

		parts := strings.SplitN(authHeader, " ", 2)
		if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
			utils.Unauthorized(c, "Format header otentikasi tidak valid. Gunakan format 'Bearer <token>'.")
			return
		}

		tokenStr := strings.TrimSpace(parts[1])
		claims, err := utils.ValidateToken(tokenStr, cfg.JWTSecret)
		if err != nil {
			utils.Unauthorized(c, "Token tidak valid atau telah kedaluwarsa. Silakan login kembali.")
			return
		}

		effectiveRole := claims.Role
		isInitialPassword := claims.IsInitialPassword

		// Verify live account status and role (30s Redis/local cache with monotonic version guard)
		if config.DB != nil {
			state, exists, dbErr := getLiveUserAuthState(c.Request.Context(), claims.UserID)
			if dbErr != nil {
				utils.InternalError(c, "Gagal memverifikasi status sesi pengguna")
				return
			}
			if !exists {
				utils.Unauthorized(c, "Akun tidak ditemukan atau telah dihapus. Silakan login kembali.")
				return
			}
			if !state.IsActive {
				utils.Unauthorized(c, "Akun Anda telah dinonaktifkan oleh Administrator.")
				return
			}
			effectiveRole = state.Role
			isInitialPassword = state.IsInitialPassword
			c.Set(ctxAuthUserKey, state.toUser())
		}

		// Enforce mandatory password change server-side (allow only /auth/me and /auth/change-password)
		if isInitialPassword {
			reqPath := c.Request.URL.Path
			if reqPath != "/api/v1/auth/me" && reqPath != "/api/v1/auth/change-password" {
				utils.Forbidden(c, "Anda wajib mengganti kata sandi awal terlebih dahulu sebelum mengakses fitur lain.")
				return
			}
		}

		// Store in context
		c.Set("user_id", claims.UserID)
		c.Set("email", claims.Email)
		c.Set("name", claims.Name)
		c.Set("role", effectiveRole)
		c.Set("user_role", string(effectiveRole))
		c.Set("is_initial_password", isInitialPassword)

		c.Next()
	}
}
