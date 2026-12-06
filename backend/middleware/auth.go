package middleware

import (
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"rapor-smk-backend/config"
	"rapor-smk-backend/models"
	"rapor-smk-backend/utils"
)

type cachedUserAuthState struct {
	role              models.UserRole
	isActive          bool
	isInitialPassword bool
	expiresAt         time.Time
}

var (
	userAuthCache   = make(map[string]cachedUserAuthState)
	userAuthCacheMu sync.RWMutex
)

const userAuthCacheTTL = 30 * time.Second

// InvalidateUserAuthCache immediately evicts a user's cached auth state (call on deactivation, role change, or password reset/change).
func InvalidateUserAuthCache(userID string) {
	if userID == "" {
		return
	}
	userAuthCacheMu.Lock()
	delete(userAuthCache, userID)
	userAuthCacheMu.Unlock()
}

func getLiveUserAuthState(userID string) (cachedUserAuthState, bool) {
	now := time.Now()
	userAuthCacheMu.RLock()
	entry, ok := userAuthCache[userID]
	userAuthCacheMu.RUnlock()
	if ok && now.Before(entry.expiresAt) {
		return entry, true
	}

	var liveUser models.User
	if err := config.DB.Select("id, role, is_active, is_initial_password").First(&liveUser, "id = ?", userID).Error; err != nil {
		return cachedUserAuthState{}, false
	}

	state := cachedUserAuthState{
		role:              liveUser.Role,
		isActive:          liveUser.IsActive,
		isInitialPassword: liveUser.IsInitialPassword,
		expiresAt:         now.Add(userAuthCacheTTL),
	}

	userAuthCacheMu.Lock()
	userAuthCache[userID] = state
	userAuthCacheMu.Unlock()

	return state, true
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

		// Verify live account status and role (30s in-memory cache with immediate invalidation on mutation)
		if config.DB != nil {
			state, exists := getLiveUserAuthState(claims.UserID)
			if !exists {
				utils.Unauthorized(c, "Akun tidak ditemukan atau telah dihapus. Silakan login kembali.")
				return
			}
			if !state.isActive {
				utils.Unauthorized(c, "Akun Anda telah dinonaktifkan oleh Administrator.")
				return
			}
			effectiveRole = state.role
			isInitialPassword = state.isInitialPassword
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
