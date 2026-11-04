package middleware

import (
	"bytes"
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"rapor-smk-backend/config"
)

type memoryIdempotencyEntry struct {
	status    int
	body      []byte
	expiresAt time.Time
	pending   bool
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

// IdempotencyMiddleware prevents duplicate execution of batch mutations
// using atomic reservation locks in Redis or in-memory fallback cache with a 24-hour TTL.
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
		cacheKey := fmt.Sprintf("idempotency:%v:%s", userID, idempotencyKey)
		lockKey := fmt.Sprintf("idempotency:lock:%v:%s", userID, idempotencyKey)

		var inMemoryCompleted bool

		// 1. Try Redis cache & distributed lock
		if config.RDB != nil {
			// Check if a completed response was already cached
			cachedVal, err := config.RDB.Get(config.RedisCtx, cacheKey).Result()
			if err == nil && cachedVal != "" {
				c.Header("X-Idempotent-Replay", "true")
				c.Data(http.StatusOK, "application/json; charset=utf-8", []byte(cachedVal))
				c.Abort()
				return
			}

			// Atomic in-flight reservation: prevent concurrent duplicate requests from running at the same time
			acquired, err := config.RDB.SetNX(config.RedisCtx, lockKey, "PENDING", 60*time.Second).Result()
			if err != nil || !acquired {
				c.AbortWithStatusJSON(http.StatusConflict, gin.H{
					"status":  "error",
					"message": "Permintaan yang sama sedang diproses. Mohon tunggu beberapa saat.",
				})
				return
			}
			defer func() {
				_ = config.RDB.Del(config.RedisCtx, lockKey).Err()
			}()
		} else {
			// 2. In-memory fallback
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
				} else {
					if now.Before(entry.expiresAt) {
						memoryIdempotencyLock.Unlock()
						c.Header("X-Idempotent-Replay", "true")
						c.Data(entry.status, "application/json; charset=utf-8", entry.body)
						c.Abort()
						return
					}
				}
			}

			// Reserve lock in-memory
			memoryIdempotencyMap[cacheKey] = memoryIdempotencyEntry{
				pending:   true,
				expiresAt: now.Add(60 * time.Second),
			}
			memoryIdempotencyLock.Unlock()

			defer func() {
				if !inMemoryCompleted {
					memoryIdempotencyLock.Lock()
					if e, ok := memoryIdempotencyMap[cacheKey]; ok && e.pending {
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

		// If response was 2xx success, cache the response body
		if w.Status() >= 200 && w.Status() < 300 {
			respBody := w.body.Bytes()
			ttl := 24 * time.Hour

			if config.RDB != nil {
				_ = config.RDB.Set(config.RedisCtx, cacheKey, string(respBody), ttl).Err()
			} else {
				inMemoryCompleted = true
				memoryIdempotencyLock.Lock()
				memoryIdempotencyMap[cacheKey] = memoryIdempotencyEntry{
					status:    w.Status(),
					body:      respBody,
					expiresAt: time.Now().Add(ttl),
					pending:   false,
				}
				memoryIdempotencyLock.Unlock()
			}
		}
	}
}
