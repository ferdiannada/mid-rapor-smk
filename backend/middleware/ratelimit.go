package middleware

import (
	"net/http"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gin-gonic/gin"
	"golang.org/x/time/rate"
)

const maxRateLimiterClients = 20000

type clientLimiter struct {
	limiter      *rate.Limiter
	lastSeenUnix int64
}

type IPRateLimiter struct {
	clients    map[string]*clientLimiter
	mu         sync.RWMutex
	rate       rate.Limit
	burst      int
	maxClients int
	stopCh     chan struct{}
	stopOnce   sync.Once
}

func NewIPRateLimiter(r rate.Limit, b int) *IPRateLimiter {
	return newIPRateLimiterWithCap(r, b, maxRateLimiterClients)
}

func newIPRateLimiterWithCap(r rate.Limit, b int, maxClients int) *IPRateLimiter {
	if maxClients <= 0 {
		maxClients = maxRateLimiterClients
	}
	i := &IPRateLimiter{
		clients:    make(map[string]*clientLimiter),
		rate:       r,
		burst:      b,
		maxClients: maxClients,
		stopCh:     make(chan struct{}),
	}

	// Periodically cleanup stale clients every 5 minutes until Stop() is called
	go func() {
		ticker := time.NewTicker(5 * time.Minute)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				cutoff := time.Now().Add(-10 * time.Minute).Unix()
				i.mu.Lock()
				for ip, client := range i.clients {
					if atomic.LoadInt64(&client.lastSeenUnix) < cutoff {
						delete(i.clients, ip)
					}
				}
				i.mu.Unlock()
			case <-i.stopCh:
				return
			}
		}
	}()

	return i
}

// Stop terminates the background stale-client cleanup goroutine.
func (i *IPRateLimiter) Stop() {
	i.stopOnce.Do(func() {
		close(i.stopCh)
	})
}

func (i *IPRateLimiter) evictLocked(now int64) {
	if len(i.clients) < i.maxClients {
		return
	}
	// First evict stale entries older than 10 minutes
	cutoff := now - 600
	for ip, client := range i.clients {
		if atomic.LoadInt64(&client.lastSeenUnix) < cutoff {
			delete(i.clients, ip)
		}
	}
	if len(i.clients) < i.maxClients {
		return
	}
	// Still at cap under spoofed-IP burst: drop at least 10% (or 1 entry for small caps)
	toDrop := i.maxClients / 10
	if toDrop < 1 {
		toDrop = 1
	}
	dropped := 0
	for ip := range i.clients {
		delete(i.clients, ip)
		dropped++
		if dropped >= toDrop {
			break
		}
	}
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

	i.evictLocked(now)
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
