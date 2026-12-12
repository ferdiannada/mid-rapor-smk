package utils

import (
	"errors"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
)

func TestCacheGetOrLoad_SingleflightAndHit(t *testing.T) {
	ClearLocalCacheForTests()

	var calls atomic.Int32
	const workers = 40
	var wg sync.WaitGroup
	wg.Add(workers)

	for i := 0; i < workers; i++ {
		go func() {
			defer wg.Done()
			val, _, err := CacheGetOrLoad("test:sf:key", time.Minute, func() (string, error) {
				calls.Add(1)
				time.Sleep(20 * time.Millisecond)
				return "payload-ok", nil
			})
			if err != nil {
				t.Errorf("unexpected error: %v", err)
			}
			if val != "payload-ok" {
				t.Errorf("expected payload-ok, got %q", val)
			}
		}()
	}
	wg.Wait()

	if got := calls.Load(); got != 1 {
		t.Fatalf("expected singleflight to invoke loader once, got %d", got)
	}

	val, hit, err := CacheGetOrLoad("test:sf:key", time.Minute, func() (string, error) {
		calls.Add(1)
		return "should-not-run", nil
	})
	if err != nil || !hit || val != "payload-ok" {
		t.Fatalf("expected cache hit with payload-ok, got val=%q hit=%v err=%v", val, hit, err)
	}
	if got := calls.Load(); got != 1 {
		t.Fatalf("loader should not run on cache hit, calls=%d", got)
	}
}

func TestCacheGetOrLoad_NeverCachesErrors(t *testing.T) {
	ClearLocalCacheForTests()

	var calls atomic.Int32
	_, _, err := CacheGetOrLoad("test:err:key", time.Minute, func() (int, error) {
		calls.Add(1)
		return 0, errors.New("transient db failure")
	})
	if err == nil {
		t.Fatal("expected error on first call")
	}

	val, hit, err := CacheGetOrLoad("test:err:key", time.Minute, func() (int, error) {
		calls.Add(1)
		return 42, nil
	})
	if err != nil || hit || val != 42 {
		t.Fatalf("expected fresh load returning 42 after previous error, got val=%d hit=%v err=%v", val, hit, err)
	}
	if calls.Load() != 2 {
		t.Fatalf("expected 2 loader calls, got %d", calls.Load())
	}
}

func TestCacheGetOrLoad_InvalidationMidLoadDoesNotPoisonCache(t *testing.T) {
	ClearLocalCacheForTests()

	started := make(chan struct{})
	release := make(chan struct{})

	done := make(chan string, 1)
	go func() {
		val, _, err := CacheGetOrLoad("test:race:key", time.Minute, func() (string, error) {
			close(started)
			<-release
			return "stale-snapshot", nil
		})
		if err != nil {
			t.Errorf("unexpected error: %v", err)
		}
		done <- val
	}()

	<-started
	InvalidateCacheKeys("test:race:key")
	close(release)

	if got := <-done; got != "stale-snapshot" {
		t.Fatalf("in-flight caller should receive its loaded value, got %q", got)
	}

	// Next caller MUST NOT get stale-snapshot from cache because invalidation happened mid-load
	val, hit, err := CacheGetOrLoad("test:race:key", time.Minute, func() (string, error) {
		return "fresh-value", nil
	})
	if err != nil || hit || val != "fresh-value" {
		t.Fatalf("expected cache miss loading fresh-value, got val=%q hit=%v err=%v", val, hit, err)
	}
}

func TestInvalidateCachePrefix(t *testing.T) {
	ClearLocalCacheForTests()

	CacheSetRaw(CacheKeyGradeProgress("sem-1"), []byte(`["a"]`), time.Minute)
	CacheSetRaw(CacheKeyGradeProgress("sem-2"), []byte(`["b"]`), time.Minute)
	CacheSetRaw(CacheKeySubjects, []byte(`["keep"]`), time.Minute)

	InvalidateCachePrefix(CacheKeyGradeProgressPrefix)

	if _, ok := CacheGetRaw(CacheKeyGradeProgress("sem-1")); ok {
		t.Fatal("expected sem-1 grade progress key to be evicted")
	}
	if _, ok := CacheGetRaw(CacheKeyGradeProgress("sem-2")); ok {
		t.Fatal("expected sem-2 grade progress key to be evicted")
	}
	if _, ok := CacheGetRaw(CacheKeySubjects); !ok {
		t.Fatal("unrelated key master:subjects should remain cached")
	}
}

func TestParsePagination(t *testing.T) {
	gin.SetMode(gin.TestMode)

	// Disabled when omitted
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest("GET", "/api/v1/test", nil)
	if p := ParsePagination(c); p.Enabled {
		t.Fatal("expected pagination disabled when query params absent")
	}

	// Defaults & cap at 200
	w2 := httptest.NewRecorder()
	c2, _ := gin.CreateTestContext(w2)
	c2.Request = httptest.NewRequest("GET", "/api/v1/test?page=3&limit=500", nil)
	p := ParsePagination(c2)
	if !p.Enabled || p.Page != 3 || p.Limit != 200 || p.Offset != 400 {
		t.Fatalf("unexpected pagination params: %+v", p)
	}
}
