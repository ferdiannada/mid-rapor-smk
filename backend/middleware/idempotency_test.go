package middleware

import (
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
)

func TestIdempotencyMiddleware_ReplayAndInFlightLock(t *testing.T) {
	gin.SetMode(gin.TestMode)

	t.Run("Subsequent requests replay cached response", func(t *testing.T) {
		r := gin.New()
		var callCount int32

		r.Use(func(c *gin.Context) {
			c.Set("user_id", "user-123")
			c.Next()
		})
		r.Use(IdempotencyMiddleware())

		r.POST("/test", func(c *gin.Context) {
			atomic.AddInt32(&callCount, 1)
			c.JSON(http.StatusOK, gin.H{"message": "sukses", "count": atomic.LoadInt32(&callCount)})
		})

		// First request
		req1 := httptest.NewRequest(http.MethodPost, "/test", nil)
		req1.Header.Set("Idempotency-Key", "key-replay-test-1")
		w1 := httptest.NewRecorder()
		r.ServeHTTP(w1, req1)

		if w1.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d", w1.Code)
		}
		if atomic.LoadInt32(&callCount) != 1 {
			t.Fatalf("expected call count 1, got %d", callCount)
		}

		// Second request with exact same key
		req2 := httptest.NewRequest(http.MethodPost, "/test", nil)
		req2.Header.Set("Idempotency-Key", "key-replay-test-1")
		w2 := httptest.NewRecorder()
		r.ServeHTTP(w2, req2)

		if w2.Code != http.StatusOK {
			t.Fatalf("expected 200, got %d", w2.Code)
		}
		if w2.Header().Get("X-Idempotent-Replay") != "true" {
			t.Fatalf("expected X-Idempotent-Replay header to be true")
		}
		if atomic.LoadInt32(&callCount) != 1 {
			t.Fatalf("handler should not have been called again, got %d", callCount)
		}
	})

	t.Run("Concurrent duplicate requests get 409 Conflict", func(t *testing.T) {
		r := gin.New()
		var handlerExecutions int32

		r.Use(func(c *gin.Context) {
			c.Set("user_id", "user-456")
			c.Next()
		})
		r.Use(IdempotencyMiddleware())

		inFlightGate := make(chan struct{})
		handlerStarted := make(chan struct{})

		r.POST("/concurrent", func(c *gin.Context) {
			atomic.AddInt32(&handlerExecutions, 1)
			close(handlerStarted) // notify that first handler is inside
			<-inFlightGate       // simulate slow handler / waiting
			c.JSON(http.StatusOK, gin.H{"status": "ok"})
		})

		var wg sync.WaitGroup
		wg.Add(2)

		var code1, code2 int

		// Goroutine 1: enters handler and holds the gate
		go func() {
			defer wg.Done()
			req1 := httptest.NewRequest(http.MethodPost, "/concurrent", nil)
			req1.Header.Set("Idempotency-Key", "key-race-test-1")
			w1 := httptest.NewRecorder()
			r.ServeHTTP(w1, req1)
			code1 = w1.Code
		}()

		// Wait until handler 1 is firmly in-flight
		<-handlerStarted

		// Goroutine 2: sends identical request while handler 1 is still in-flight
		go func() {
			defer wg.Done()
			req2 := httptest.NewRequest(http.MethodPost, "/concurrent", nil)
			req2.Header.Set("Idempotency-Key", "key-race-test-1")
			w2 := httptest.NewRecorder()
			r.ServeHTTP(w2, req2)
			code2 = w2.Code
		}()

		// Allow slight tick for req2 to hit the middleware, then release req1
		time.Sleep(20 * time.Millisecond)
		close(inFlightGate)

		wg.Wait()

		// One should be 200 OK, the other must be 409 Conflict
		if code1 == http.StatusOK && code2 != http.StatusConflict {
			t.Errorf("expected code2 to be 409 Conflict, got %d", code2)
		} else if code2 == http.StatusOK && code1 != http.StatusConflict {
			t.Errorf("expected code1 to be 409 Conflict, got %d", code1)
		}

		if atomic.LoadInt32(&handlerExecutions) != 1 {
			t.Errorf("expected handler to execute exactly once, but executed %d times", handlerExecutions)
		}
	})

	t.Run("Failed requests release lock and allow subsequent retries", func(t *testing.T) {
		r := gin.New()
		var shouldFail = true

		r.Use(func(c *gin.Context) {
			c.Set("user_id", "user-789")
			c.Next()
		})
		r.Use(IdempotencyMiddleware())

		r.POST("/retryable", func(c *gin.Context) {
			if shouldFail {
				c.JSON(http.StatusInternalServerError, gin.H{"error": "temporary failure"})
				return
			}
			c.JSON(http.StatusOK, gin.H{"message": "success"})
		})

		// 1. Initial attempt fails
		req1 := httptest.NewRequest(http.MethodPost, "/retryable", nil)
		req1.Header.Set("Idempotency-Key", "key-retry-test-1")
		w1 := httptest.NewRecorder()
		r.ServeHTTP(w1, req1)

		if w1.Code != http.StatusInternalServerError {
			t.Fatalf("expected 500, got %d", w1.Code)
		}

		// 2. Retry with same key should not be blocked or replayed as error
		shouldFail = false
		req2 := httptest.NewRequest(http.MethodPost, "/retryable", nil)
		req2.Header.Set("Idempotency-Key", "key-retry-test-1")
		w2 := httptest.NewRecorder()
		r.ServeHTTP(w2, req2)

		if w2.Code != http.StatusOK {
			t.Fatalf("expected 200 on retry, got %d", w2.Code)
		}
	})
}
