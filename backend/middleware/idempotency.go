package middleware

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	"rapor-smk-backend/config"
	"rapor-smk-backend/utils"
)

const (
	idempotencyLockTTL          = 60 * time.Second
	idempotencyCacheTTL         = 24 * time.Hour
	maxMemoryIdempotencyEntries = 10000
)

type cachedIdempotencyResponse struct {
	Status int    `json:"status"`
	Body   string `json:"body"`
}

type memoryIdempotencyEntry struct {
	status    int
	body      []byte
	expiresAt time.Time
	pending   bool
	token     string
}

var (
	memoryIdempotencyMap  = make(map[string]memoryIdempotencyEntry)
	memoryIdempotencyLock sync.RWMutex
)

func init() {
	// Background ticker to prune expired memory cache entries every 30 minutes,
	// preventing unbounded memory growth when Redis is not used.
	go func() {
		ticker := time.NewTicker(30 * time.Minute)
		for range ticker.C {
			cleanupExpiredMemoryIdempotency()
		}
	}()
}

func cleanupExpiredMemoryIdempotency() {
	memoryIdempotencyLock.Lock()
	defer memoryIdempotencyLock.Unlock()
	now := time.Now()
	for k, v := range memoryIdempotencyMap {
		if now.After(v.expiresAt) {
			delete(memoryIdempotencyMap, k)
		}
	}
}

func evictMemoryIdempotencyIfNeededLocked(now time.Time) {
	if len(memoryIdempotencyMap) < maxMemoryIdempotencyEntries {
		return
	}
	// First prune expired entries
	for k, v := range memoryIdempotencyMap {
		if now.After(v.expiresAt) {
			delete(memoryIdempotencyMap, k)
		}
	}
	// If still over cap, evict completed entries to protect memory
	for k, v := range memoryIdempotencyMap {
		if len(memoryIdempotencyMap) < maxMemoryIdempotencyEntries {
			break
		}
		if !v.pending {
			delete(memoryIdempotencyMap, k)
		}
	}
}

type responseBodyWriter struct {
	gin.ResponseWriter
	body *bytes.Buffer
}

func (w responseBodyWriter) Write(b []byte) (int, error) {
	w.body.Write(b)
	return w.ResponseWriter.Write(b)
}

func (w responseBodyWriter) WriteString(s string) (int, error) {
	w.body.WriteString(s)
	return w.ResponseWriter.WriteString(s)
}

func decodeCachedRedisResponse(raw string) (int, []byte) {
	var parsed cachedIdempotencyResponse
	if err := json.Unmarshal([]byte(raw), &parsed); err == nil && parsed.Status >= 200 && parsed.Status < 300 {
		return parsed.Status, []byte(parsed.Body)
	}
	// Legacy format fallback (raw response body stored directly)
	return http.StatusOK, []byte(raw)
}

// IdempotencyMiddleware prevents duplicate execution of batch mutations
// using owner-scoped atomic reservation locks in Redis (Lua compare-and-delete)
// or bounded in-memory fallback cache with a 24-hour TTL.
func IdempotencyMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		// Only check idempotent mutations (POST, PUT, PATCH)
		if c.Request.Method != http.MethodPost && c.Request.Method != http.MethodPut && c.Request.Method != http.MethodPatch {
			c.Next()
			return
		}

		idempotencyKey := c.GetHeader("Idempotency-Key")
		if idempotencyKey == "" {
			c.Next()
			return
		}

		userID, _ := c.Get("user_id")
		routePath := c.FullPath()
		if routePath == "" {
			routePath = c.Request.URL.Path
		}
		keyScope := fmt.Sprintf("%v:%s:%s:%s", userID, c.Request.Method, routePath, idempotencyKey)
		cacheKey := "idempotency:" + keyScope
		lockKey := "idempotency:lock:" + keyScope

		useRedis := config.RDB != nil
		var redisLock *utils.RedisLock
		var inMemoryToken string
		var inMemoryCompleted bool

		// 1. Try Redis cache & owner-scoped distributed lock
		if useRedis {
			cachedVal, err := config.RDB.Get(config.RedisCtx, cacheKey).Result()
			if err == nil && cachedVal != "" {
				status, body := decodeCachedRedisResponse(cachedVal)
				c.Header("X-Idempotent-Replay", "true")
				c.Data(status, "application/json; charset=utf-8", body)
				c.Abort()
				return
			}
			if err != nil && err != redis.Nil {
				log.Printf("[Idempotency] Redis GET error (%v); falling back to in-memory lock", err)
				useRedis = false
			}
		}

		if useRedis {
			lock, acquired, err := utils.AcquireRedisLock(config.RedisCtx, config.RDB, lockKey, idempotencyLockTTL)
			if err != nil {
				log.Printf("[Idempotency] Redis lock error (%v); falling back to in-memory lock", err)
				useRedis = false
			} else if !acquired {
				c.AbortWithStatusJSON(http.StatusConflict, gin.H{
					"status":  "error",
					"message": "Permintaan yang sama sedang diproses. Mohon tunggu beberapa saat.",
				})
				return
			} else {
				redisLock = lock
				defer func() {
					_ = redisLock.Release(config.RedisCtx)
				}()
			}
		}

		// 2. Bounded in-memory fallback (when Redis is absent or temporarily unavailable)
		if !useRedis {
			memoryIdempotencyLock.Lock()
			entry, found := memoryIdempotencyMap[cacheKey]
			now := time.Now()

			if found {
				if entry.pending {
					if now.Before(entry.expiresAt) {
						memoryIdempotencyLock.Unlock()
						c.AbortWithStatusJSON(http.StatusConflict, gin.H{
							"status":  "error",
							"message": "Permintaan yang sama sedang diproses. Mohon tunggu beberapa saat.",
						})
						return
					}
					// Lock expired, allow takeover
				} else if now.Before(entry.expiresAt) {
					memoryIdempotencyLock.Unlock()
					c.Header("X-Idempotent-Replay", "true")
					c.Data(entry.status, "application/json; charset=utf-8", entry.body)
					c.Abort()
					return
				}
			}

			evictMemoryIdempotencyIfNeededLocked(now)
			inMemoryToken = uuid.NewString()
			memoryIdempotencyMap[cacheKey] = memoryIdempotencyEntry{
				pending:   true,
				token:     inMemoryToken,
				expiresAt: now.Add(idempotencyLockTTL),
			}
			memoryIdempotencyLock.Unlock()

			defer func() {
				if !inMemoryCompleted {
					memoryIdempotencyLock.Lock()
					if e, ok := memoryIdempotencyMap[cacheKey]; ok && e.pending && e.token == inMemoryToken {
						delete(memoryIdempotencyMap, cacheKey)
					}
					memoryIdempotencyLock.Unlock()
				}
			}()
		}

		// Intercept response to cache it if successful
		w := &responseBodyWriter{
			body:           bytes.NewBuffer(nil),
			ResponseWriter: c.Writer,
		}
		c.Writer = w

		c.Next()

		// If response was 2xx success, cache both HTTP status and response body
		if w.Status() >= 200 && w.Status() < 300 {
			respBody := append([]byte(nil), w.body.Bytes()...)

			if useRedis && config.RDB != nil {
				payload, err := json.Marshal(cachedIdempotencyResponse{
					Status: w.Status(),
					Body:   string(respBody),
				})
				if err == nil {
					_ = config.RDB.Set(config.RedisCtx, cacheKey, string(payload), idempotencyCacheTTL).Err()
				}
			} else {
				inMemoryCompleted = true
				memoryIdempotencyLock.Lock()
				evictMemoryIdempotencyIfNeededLocked(time.Now())
				memoryIdempotencyMap[cacheKey] = memoryIdempotencyEntry{
					status:    w.Status(),
					body:      respBody,
					expiresAt: time.Now().Add(idempotencyCacheTTL),
					pending:   false,
				}
				memoryIdempotencyLock.Unlock()
			}
		}
	}
}
