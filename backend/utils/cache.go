package utils

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/sync/singleflight"
	"rapor-smk-backend/config"
)

const maxMemCacheEntries = 2000

type memCacheEntry struct {
	data      []byte
	expiresAt time.Time
}

var (
	memCacheMu    sync.RWMutex
	memCacheStore = make(map[string]memCacheEntry)
	cacheSF       singleflight.Group

	// Monotonic invalidation epoch prevents a slow loader that started before an invalidation
	// from populating stale data back into the cache after invalidation completed.
	cacheInvalidationEpoch atomic.Uint64
)

// CacheGetRaw retrieves raw JSON bytes from Redis (when configured) or the in-memory fallback.
func CacheGetRaw(key string) ([]byte, bool) {
	if config.RDB != nil {
		ctx, cancel := context.WithTimeout(config.RedisCtx, 1500*time.Millisecond)
		defer cancel()
		raw, err := config.RDB.Get(ctx, key).Bytes()
		if err == nil && len(raw) > 0 {
			return raw, true
		}
		return nil, false
	}

	now := time.Now()
	memCacheMu.RLock()
	entry, ok := memCacheStore[key]
	memCacheMu.RUnlock()
	if !ok {
		return nil, false
	}
	if now.After(entry.expiresAt) {
		memCacheMu.Lock()
		if cur, exists := memCacheStore[key]; exists && now.After(cur.expiresAt) {
			delete(memCacheStore, key)
		}
		memCacheMu.Unlock()
		return nil, false
	}
	return entry.data, true
}

// CacheSetRaw stores raw JSON bytes in Redis (when configured) or the bounded in-memory fallback.
func CacheSetRaw(key string, data []byte, ttl time.Duration) {
	if len(data) == 0 || ttl <= 0 {
		return
	}
	if config.RDB != nil {
		ctx, cancel := context.WithTimeout(config.RedisCtx, 1500*time.Millisecond)
		defer cancel()
		_ = config.RDB.Set(ctx, key, data, ttl).Err()
		return
	}

	now := time.Now()
	memCacheMu.Lock()
	if len(memCacheStore) >= maxMemCacheEntries {
		// Evict expired entries first; if still full, drop oldest/arbitrary batch to keep memory bounded
		for k, v := range memCacheStore {
			if now.After(v.expiresAt) {
				delete(memCacheStore, k)
			}
		}
		if len(memCacheStore) >= maxMemCacheEntries {
			evicted := 0
			for k := range memCacheStore {
				delete(memCacheStore, k)
				evicted++
				if evicted >= maxMemCacheEntries/4 {
					break
				}
			}
		}
	}
	copied := make([]byte, len(data))
	copy(copied, data)
	memCacheStore[key] = memCacheEntry{
		data:      copied,
		expiresAt: now.Add(ttl),
	}
	memCacheMu.Unlock()
}

// CacheGetOrLoad returns a cached value of type T or invokes loader inside singleflight.
// Errors returned by loader are NEVER cached. If an invalidation happens while loader is running,
// the loaded value is returned to the caller but NOT written into the cache to avoid stale-cache poisoning.
func CacheGetOrLoad[T any](key string, ttl time.Duration, loader func() (T, error)) (T, bool, error) {
	var zero T
	if raw, ok := CacheGetRaw(key); ok {
		var cached T
		if err := json.Unmarshal(raw, &cached); err == nil {
			return cached, true, nil
		}
	}

	epochBefore := cacheInvalidationEpoch.Load()
	v, err, _ := cacheSF.Do(key, func() (interface{}, error) {
		// Re-check cache inside singleflight in case another caller populated it just before us
		if raw, ok := CacheGetRaw(key); ok {
			var cached T
			if uErr := json.Unmarshal(raw, &cached); uErr == nil {
				return cached, nil
			}
		}

		loaded, loadErr := loader()
		if loadErr != nil {
			return nil, loadErr
		}

		// Only populate cache if no invalidation occurred while loader was running
		if cacheInvalidationEpoch.Load() == epochBefore {
			if encoded, mErr := json.Marshal(loaded); mErr == nil {
				CacheSetRaw(key, encoded, ttl)
			}
		}
		return loaded, nil
	})
	if err != nil {
		return zero, false, err
	}

	typed, ok := v.(T)
	if !ok {
		return zero, false, nil
	}
	return typed, false, nil
}

// CacheGetOrLoadCtx behaves like CacheGetOrLoad, but respects ctx cancellation while
// waiting for a singleflight load to finish. The shared loader runs under a detached
// bounded context so one caller cancelling does not abort other coalesced callers.
func CacheGetOrLoadCtx[T any](ctx context.Context, key string, ttl time.Duration, loader func(context.Context) (T, error)) (T, bool, error) {
	var zero T
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return zero, false, err
	}
	if raw, ok := CacheGetRaw(key); ok {
		var cached T
		if err := json.Unmarshal(raw, &cached); err == nil {
			return cached, true, nil
		}
	}

	epochBefore := cacheInvalidationEpoch.Load()
	ch := cacheSF.DoChan(key, func() (interface{}, error) {
		if raw, ok := CacheGetRaw(key); ok {
			var cached T
			if uErr := json.Unmarshal(raw, &cached); uErr == nil {
				return cached, nil
			}
		}

		loadCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
		defer cancel()

		loaded, loadErr := loader(loadCtx)
		if loadErr != nil {
			return nil, loadErr
		}

		if cacheInvalidationEpoch.Load() == epochBefore {
			if encoded, mErr := json.Marshal(loaded); mErr == nil {
				CacheSetRaw(key, encoded, ttl)
			}
		}
		return loaded, nil
	})

	select {
	case <-ctx.Done():
		return zero, false, ctx.Err()
	case res := <-ch:
		if res.Err != nil {
			return zero, false, res.Err
		}
		typed, ok := res.Val.(T)
		if !ok {
			return zero, false, nil
		}
		return typed, false, nil
	}
}

// InvalidateCacheKeys removes specific keys from Redis and in-memory fallback and advances the epoch.
func InvalidateCacheKeys(keys ...string) {
	if len(keys) == 0 {
		return
	}
	cacheInvalidationEpoch.Add(1)

	memCacheMu.Lock()
	for _, k := range keys {
		delete(memCacheStore, k)
	}
	memCacheMu.Unlock()

	if config.RDB != nil {
		ctx, cancel := context.WithTimeout(config.RedisCtx, 2*time.Second)
		defer cancel()
		_ = config.RDB.Del(ctx, keys...).Err()
	}
}

// InvalidateCachePrefix removes all keys matching prefix using non-blocking Redis SCAN + local map cleanup.
func InvalidateCachePrefix(prefix string) {
	if prefix == "" {
		return
	}
	cacheInvalidationEpoch.Add(1)

	memCacheMu.Lock()
	for k := range memCacheStore {
		if strings.HasPrefix(k, prefix) {
			delete(memCacheStore, k)
		}
	}
	memCacheMu.Unlock()

	if config.RDB != nil {
		ctx, cancel := context.WithTimeout(config.RedisCtx, 3*time.Second)
		defer cancel()
		var cursor uint64
		pattern := prefix + "*"
		for {
			keys, nextCursor, err := config.RDB.Scan(ctx, cursor, pattern, 200).Result()
			if err != nil {
				break
			}
			if len(keys) > 0 {
				_ = config.RDB.Del(ctx, keys...).Err()
			}
			cursor = nextCursor
			if cursor == 0 {
				break
			}
		}
	}
}

// ClearLocalCacheForTests resets the in-memory fallback cache (used in unit tests).
func ClearLocalCacheForTests() {
	cacheInvalidationEpoch.Add(1)
	memCacheMu.Lock()
	memCacheStore = make(map[string]memCacheEntry)
	memCacheMu.Unlock()
}
