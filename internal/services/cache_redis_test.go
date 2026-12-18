package services

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"net"
	"os/exec"
	"strconv"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
)

func TestCacheServiceWithIsolatedRedis(t *testing.T) {
	bin, err := exec.LookPath("redis-server")
	if err != nil {
		t.Skip("redis-server not on PATH")
	}

	// Reserve an ephemeral loopback port. A fresh fixture password also ensures
	// that a different process claiming this port cannot receive our cache writes.
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := listener.Addr().(*net.TCPAddr).Port
	if err := listener.Close(); err != nil {
		t.Fatal(err)
	}
	var token [24]byte
	if _, err := rand.Read(token[:]); err != nil {
		t.Fatal(err)
	}
	password := hex.EncodeToString(token[:])
	dir := t.TempDir()
	server := exec.Command(bin, "--bind", "127.0.0.1", "--port", strconv.Itoa(port),
		"--requirepass", password, "--save", "", "--appendonly", "no", "--dir", dir)
	if err := server.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = server.Process.Kill()
		_ = server.Wait()
	})

	client := redis.NewClient(&redis.Options{
		Addr: net.JoinHostPort("127.0.0.1", strconv.Itoa(port)), Password: password, DialTimeout: 100 * time.Millisecond,
		MaxRetries: -1, ContextTimeoutEnabled: true,
	})
	t.Cleanup(func() { _ = client.Close() })

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	for {
		if err = client.Ping(ctx).Err(); err == nil {
			break
		}
		if ctx.Err() != nil {
			t.Fatalf("isolated Redis did not become ready: %v", err)
		}
		time.Sleep(25 * time.Millisecond)
	}

	cache := NewCacheService(client)
	for key, value := range map[string]string{
		"analytics:events:7": "42",
		"analytics:events:8": "9",
	} {
		if err := cache.Set(ctx, key, value); err != nil {
			t.Fatalf("Set %s: %v", key, err)
		}
	}
	for key, want := range map[string]string{
		"analytics:events:7": "42",
		"analytics:events:8": "9",
	} {
		got, err := cache.Get(ctx, key)
		if err != nil || got != want {
			t.Fatalf("Get %s = %q, %v; want %q", key, got, err, want)
		}
		ttl, err := client.PTTL(ctx, key).Result()
		if err != nil || ttl < 290*time.Second || ttl > 300*time.Second {
			t.Fatalf("Redis TTL for %s = %v, %v; want five minutes", key, ttl, err)
		}
	}
	if _, err := cache.Get(ctx, "analytics:events:9"); !errors.Is(err, redis.Nil) {
		t.Fatalf("missing project cache returned %v instead of redis.Nil", err)
	}
}
