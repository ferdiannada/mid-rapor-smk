package middleware

import (
	"fmt"
	"sync"
	"testing"

	"golang.org/x/time/rate"
)

func TestIPRateLimiter_BoundedCapAndCleanStop(t *testing.T) {
	const capLimit = 50
	limiter := newIPRateLimiterWithCap(rate.Limit(100), 100, capLimit)
	defer limiter.Stop()

	var wg sync.WaitGroup
	for g := 0; g < 4; g++ {
		wg.Add(1)
		go func(worker int) {
			defer wg.Done()
			for j := 0; j < 60; j++ {
				ip := fmt.Sprintf("10.0.%d.%d", worker, j)
				l := limiter.getLimiter(ip)
				if l == nil {
					t.Errorf("nil limiter returned for %s", ip)
				}
			}
		}(g)
	}
	wg.Wait()

	limiter.mu.RLock()
	count := len(limiter.clients)
	limiter.mu.RUnlock()

	if count > capLimit {
		t.Fatalf("rate limiter clients map exceeded cap: got %d, max %d", count, capLimit)
	}

	// Stop must be idempotent
	limiter.Stop()
	limiter.Stop()
}
