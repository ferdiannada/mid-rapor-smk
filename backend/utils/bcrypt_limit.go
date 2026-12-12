package utils

import (
	"context"
	"runtime"

	"golang.org/x/crypto/bcrypt"
)

var bcryptSem chan struct{}

func init() {
	slots := runtime.NumCPU() / 2
	if slots < 2 {
		slots = 2
	}
	if slots > 8 {
		slots = 8
	}
	bcryptSem = make(chan struct{}, slots)
}

func acquireBcryptSlot(ctx context.Context) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	select {
	case bcryptSem <- struct{}{}:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// BcryptHash hashes a password while respecting the global CPU-bounded bcrypt semaphore
// and request/job context cancellation so bursts of login or Dapodik sync operations
// cannot saturate all CPU cores.
func BcryptHash(ctx context.Context, password []byte, cost int) ([]byte, error) {
	if err := acquireBcryptSlot(ctx); err != nil {
		return nil, err
	}
	defer func() { <-bcryptSem }()
	return bcrypt.GenerateFromPassword(password, cost)
}

// BcryptCompare verifies a password against a bcrypt hash using the global bcrypt semaphore
// and honoring context cancellation while waiting for a slot.
func BcryptCompare(ctx context.Context, hashedPassword, password []byte) error {
	if err := acquireBcryptSlot(ctx); err != nil {
		return err
	}
	defer func() { <-bcryptSem }()
	return bcrypt.CompareHashAndPassword(hashedPassword, password)
}
