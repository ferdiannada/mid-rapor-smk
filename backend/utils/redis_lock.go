package utils

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
)

var releaseLockScript = redis.NewScript(`
if redis.call("get", KEYS[1]) == ARGV[1] then
	return redis.call("del", KEYS[1])
end
return 0
`)

// RedisLock represents an owner-scoped distributed lock in Redis.
// Releasing it uses an atomic Lua compare-and-delete so an expired holder
// can never delete another holder's lock.
type RedisLock struct {
	rdb   *redis.Client
	key   string
	token string
}

// AcquireRedisLock attempts to acquire a Redis lock using SET NX with a unique owner token.
// Returns (lock, true, nil) on success, (nil, false, nil) when held by another caller,
// or (nil, false, err) when Redis fails.
func AcquireRedisLock(ctx context.Context, rdb *redis.Client, key string, ttl time.Duration) (*RedisLock, bool, error) {
	if rdb == nil {
		return nil, false, nil
	}
	token := uuid.NewString()
	acquired, err := rdb.SetNX(ctx, key, token, ttl).Result()
	if err != nil {
		return nil, false, err
	}
	if !acquired {
		return nil, false, nil
	}
	return &RedisLock{
		rdb:   rdb,
		key:   key,
		token: token,
	}, true, nil
}

// Release atomically deletes the lock key only if its value still matches this lock's token.
func (l *RedisLock) Release(ctx context.Context) error {
	if l == nil || l.rdb == nil {
		return nil
	}
	_, err := releaseLockScript.Run(ctx, l.rdb, []string{l.key}, l.token).Result()
	if err == redis.Nil {
		return nil
	}
	return err
}

// Token returns the unique owner token of this lock (useful for testing/diagnostics).
func (l *RedisLock) Token() string {
	if l == nil {
		return ""
	}
	return l.token
}
