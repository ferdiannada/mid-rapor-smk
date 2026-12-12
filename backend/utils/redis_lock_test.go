package utils

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
)

// miniRedisServer is a minimal in-memory RESP2 server supporting SET NX PX, GET, DEL, EVAL/EVALSHA
// (for releaseLockScript) and HELLO/CLIENT commands so go-redis/v9 can exercise AcquireRedisLock & Release
// without external Redis dependencies.
type miniRedisServer struct {
	ln    net.Listener
	mu    sync.Mutex
	store map[string]string
}

func startMiniRedis(t *testing.T) *miniRedisServer {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("failed to listen: %v", err)
	}
	srv := &miniRedisServer{
		ln:    ln,
		store: make(map[string]string),
	}
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go srv.handleConn(conn)
		}
	}()
	t.Cleanup(func() { _ = ln.Close() })
	return srv
}

func (s *miniRedisServer) addr() string {
	return s.ln.Addr().String()
}

func readRESPArray(r *bufio.Reader) ([]string, error) {
	line, err := r.ReadString('\n')
	if err != nil {
		return nil, err
	}
	line = strings.TrimRight(line, "\r\n")
	if !strings.HasPrefix(line, "*") {
		return nil, fmt.Errorf("unexpected RESP prefix: %q", line)
	}
	n, err := strconv.Atoi(line[1:])
	if err != nil {
		return nil, err
	}
	args := make([]string, 0, n)
	for i := 0; i < n; i++ {
		lenLine, err := r.ReadString('\n')
		if err != nil {
			return nil, err
		}
		lenLine = strings.TrimRight(lenLine, "\r\n")
		strLen, err := strconv.Atoi(strings.TrimPrefix(lenLine, "$"))
		if err != nil {
			return nil, err
		}
		buf := make([]byte, strLen+2)
		if _, err := io.ReadFull(r, buf); err != nil {
			return nil, err
		}
		args = append(args, string(buf[:strLen]))
	}
	return args, nil
}

func (s *miniRedisServer) handleConn(conn net.Conn) {
	defer conn.Close()
	r := bufio.NewReader(conn)
	w := bufio.NewWriter(conn)

	for {
		args, err := readRESPArray(r)
		if err != nil || len(args) == 0 {
			return
		}
		cmd := strings.ToUpper(args[0])
		switch cmd {
		case "HELLO":
			_, _ = w.WriteString("-ERR unknown command 'HELLO'\r\n")
		case "CLIENT":
			_, _ = w.WriteString("+OK\r\n")
		case "PING":
			_, _ = w.WriteString("+PONG\r\n")
		case "SET":
			key, val := args[1], args[2]
			nx := false
			for _, opt := range args[3:] {
				if strings.EqualFold(opt, "NX") {
					nx = true
				}
			}
			s.mu.Lock()
			_, exists := s.store[key]
			if nx && exists {
				s.mu.Unlock()
				_, _ = w.WriteString("$-1\r\n")
			} else {
				s.store[key] = val
				s.mu.Unlock()
				_, _ = w.WriteString("+OK\r\n")
			}
		case "GET":
			s.mu.Lock()
			val, ok := s.store[args[1]]
			s.mu.Unlock()
			if !ok {
				_, _ = w.WriteString("$-1\r\n")
			} else {
				_, _ = w.WriteString(fmt.Sprintf("$%d\r\n%s\r\n", len(val), val))
			}
		case "EVALSHA":
			// Force go-redis to fall back to EVAL so we inspect the exact script/key/arg
			_, _ = w.WriteString("-NOSCRIPT No matching script\r\n")
		case "EVAL":
			// EVAL script numkeys key arg
			key := args[3]
			token := args[4]
			s.mu.Lock()
			if cur, ok := s.store[key]; ok && cur == token {
				delete(s.store, key)
				s.mu.Unlock()
				_, _ = w.WriteString(":1\r\n")
			} else {
				s.mu.Unlock()
				_, _ = w.WriteString(":0\r\n")
			}
		default:
			_, _ = w.WriteString("+OK\r\n")
		}
		_ = w.Flush()
	}
}

func TestAcquireRedisLock_OwnerScopedRelease(t *testing.T) {
	srv := startMiniRedis(t)
	rdb := redis.NewClient(&redis.Options{
		Addr:            srv.addr(),
		Protocol:        2,
		DisableIdentity: true,
	})
	defer rdb.Close()

	ctx := context.Background()

	// 1. Holder A acquires lock
	lockA, acquired, err := AcquireRedisLock(ctx, rdb, "lock:test", 30*time.Second)
	if err != nil || !acquired || lockA == nil {
		t.Fatalf("expected lockA to be acquired, acquired=%v err=%v", acquired, err)
	}

	// 2. Concurrent Holder B must fail to acquire while Holder A holds lock
	lockB, acquiredB, err := AcquireRedisLock(ctx, rdb, "lock:test", 30*time.Second)
	if err != nil || acquiredB || lockB != nil {
		t.Fatalf("expected lockB contention, acquired=%v err=%v", acquiredB, err)
	}

	// 3. Simulate TTL expiry + takeover by Holder C (overwrite key with C's token)
	srv.mu.Lock()
	srv.store["lock:test"] = "holder-c-token"
	srv.mu.Unlock()

	// 4. Stale Holder A calls Release(): atomic Lua compare-and-delete MUST NOT delete Holder C's lock!
	if err := lockA.Release(ctx); err != nil {
		t.Fatalf("unexpected error releasing stale lockA: %v", err)
	}
	srv.mu.Lock()
	remaining := srv.store["lock:test"]
	srv.mu.Unlock()
	if remaining != "holder-c-token" {
		t.Fatalf("stale lockA deleted Holder C's lock! remaining=%q", remaining)
	}

	// 5. Real Holder C releases its own lock
	lockC := &RedisLock{rdb: rdb, key: "lock:test", token: "holder-c-token"}
	if err := lockC.Release(ctx); err != nil {
		t.Fatalf("unexpected error releasing lockC: %v", err)
	}
	srv.mu.Lock()
	_, stillExists := srv.store["lock:test"]
	srv.mu.Unlock()
	if stillExists {
		t.Fatal("expected lockC release to remove lock key")
	}
}
