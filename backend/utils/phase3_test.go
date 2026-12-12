package utils

import (
	"context"
	"errors"
	"net/http/httptest"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"
)

func TestCacheGetOrLoadCtx_RespectsCancellation(t *testing.T) {
	ClearLocalCacheForTests()

	// 1. Pre-cancelled context must not invoke loader at all
	called := false
	preCancelled, cancelPre := context.WithCancel(context.Background())
	cancelPre()
	_, _, err := CacheGetOrLoadCtx[string](preCancelled, "ctx-test:pre", time.Minute, func(ctx context.Context) (string, error) {
		called = true
		return "should-not-run", nil
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}
	if called {
		t.Fatal("loader should not be invoked when caller context is already cancelled")
	}

	// 2. Caller cancelling while singleflight loader is slow unblocks immediately
	releaseLoader := make(chan struct{})
	defer close(releaseLoader)

	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Millisecond)
	defer cancel()

	start := time.Now()
	_, _, err = CacheGetOrLoadCtx[string](ctx, "ctx-test:slow", time.Minute, func(loadCtx context.Context) (string, error) {
		<-releaseLoader
		return "eventually-loaded", nil
	})
	elapsed := time.Since(start)

	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expected context.DeadlineExceeded, got %v", err)
	}
	if elapsed > 500*time.Millisecond {
		t.Fatalf("CacheGetOrLoadCtx blocked too long after ctx expiry: %v", elapsed)
	}
}

func TestBcryptLimit_HashCompareAndCancellation(t *testing.T) {
	ctx := context.Background()
	hash, err := BcryptHash(ctx, []byte("secret-pass-123"), bcrypt.MinCost)
	if err != nil {
		t.Fatalf("BcryptHash failed: %v", err)
	}
	if err := BcryptCompare(ctx, hash, []byte("secret-pass-123")); err != nil {
		t.Fatalf("BcryptCompare failed for valid password: %v", err)
	}
	if err := BcryptCompare(ctx, hash, []byte("wrong-pass")); err == nil {
		t.Fatal("expected error for wrong password")
	}

	// Pre-cancelled context must fail immediately
	cancelledCtx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := BcryptHash(cancelledCtx, []byte("abc"), bcrypt.MinCost); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled from BcryptHash, got %v", err)
	}
	if err := BcryptCompare(cancelledCtx, hash, []byte("secret-pass-123")); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled from BcryptCompare, got %v", err)
	}

	// Fill all global semaphore slots and verify waiting caller cancels cleanly
	slots := cap(bcryptSem)
	for i := 0; i < slots; i++ {
		bcryptSem <- struct{}{}
	}
	defer func() {
		for i := 0; i < slots; i++ {
			<-bcryptSem
		}
	}()

	waitCtx, waitCancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer waitCancel()
	if err := BcryptCompare(waitCtx, hash, []byte("secret-pass-123")); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expected context.DeadlineExceeded when semaphore full, got %v", err)
	}
}

func TestStreamingDeadlineWriter_WritesData(t *testing.T) {
	rec := httptest.NewRecorder()
	w := NewStreamingDeadlineWriter(rec, time.Minute)
	payload := []byte("streaming-zip-chunk-data")
	n, err := w.Write(payload)
	if err != nil {
		t.Fatalf("Write returned error: %v", err)
	}
	if n != len(payload) {
		t.Fatalf("short write: got %d want %d", n, len(payload))
	}
	if rec.Body.String() != string(payload) {
		t.Fatalf("unexpected body: got %q want %q", rec.Body.String(), string(payload))
	}
}
