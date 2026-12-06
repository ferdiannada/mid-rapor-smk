package middleware

import (
	"net/http"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gin-gonic/gin"
	"golang.org/x/time/rate"
)

type clientLimiter struct {
	limiter      *rate.Limiter
	lastSeenUnix int64
}

type IPRateLimiter struct {
	clients map[string]*clientLimiter
	mu      sync.RWMutex
	rate    rate.Limit
	burst   int
}

func NewIPRateLimiter(r rate.Limit, b int) *IPRateLimiter {
	i := &IPRateLimiter{
		clients: make(map[string]*clientLimiter),
		rate:    r,
		burst:   b,
	}

	// Periodically cleanup stale clients every 5 minutes
	go func() {
		ticker := time.NewTicker(5 * time.Minute)
		defer ticker.Stop()
		for range ticker.C {
			cutoff := time.Now().Add(-10 * time.Minute).Unix()
			i.mu.Lock()
			for ip, client := range i.clients {
				if atomic.LoadInt64(&client.lastSeenUnix) < cutoff {
					delete(i.clients, ip)
				}
			}
			i.mu.Unlock()
		}
	}()

	return i
}

// getLimiter uses a read-lock fast path with atomic lastSeen updates to eliminate write-lock contention on hot IPs.
func (i *IPRateLimiter) getLimiter(ip string) *rate.Limiter {
	now := time.Now().Unix()

	i.mu.RLock()
	client, exists := i.clients[ip]
	i.mu.RUnlock()
	if exists {
		atomic.StoreInt64(&client.lastSeenUnix, now)
		return client.limiter
	}

	i.mu.Lock()
	defer i.mu.Unlock()
	if client, exists = i.clients[ip]; exists {
		atomic.StoreInt64(&client.lastSeenUnix, now)
		return client.limiter
	}

	limiter := rate.NewLimiter(i.rate, i.burst)
	i.clients[ip] = &clientLimiter{
		limiter:      limiter,
		lastSeenUnix: now,
	}
	return limiter
}

// RateLimitMiddleware protects API from traffic spikes & DDoS
func RateLimitMiddleware(r rate.Limit, b int) gin.HandlerFunc {
	limiter := NewIPRateLimiter(r, b)

	return func(c *gin.Context) {
		ip := c.ClientIP()
		l := limiter.getLimiter(ip)

		if !l.Allow() {
			c.AbortWithStatusJSON(http.StatusTooManyRequests, gin.H{
				"status":  "error",
				"message": "Terlalu banyak permintaan dalam waktu singkat. Mohon tunggu beberapa saat...",
			})
			return
		}

		c.Next()
	}
}
