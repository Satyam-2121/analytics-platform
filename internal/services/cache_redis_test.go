package services

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"strconv"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"

	"analytics-platform/internal/handlers"
	"analytics-platform/internal/middleware"
	"analytics-platform/internal/models"
	"analytics-platform/internal/repositories"
)

// Start a disposable Redis on loopback; only the subprocesses created here are stopped.
func isolatedRedis(t *testing.T) (*redis.Client, func() func()) {
	t.Helper()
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

	client := redis.NewClient(&redis.Options{
		Addr: net.JoinHostPort("127.0.0.1", strconv.Itoa(port)), Password: password, DialTimeout: 100 * time.Millisecond,
		MaxRetries: -1, ContextTimeoutEnabled: true,
	})
	t.Cleanup(func() { _ = client.Close() })

	start := func() func() {
		t.Helper()
		server := exec.Command(bin, "--bind", "127.0.0.1", "--port", strconv.Itoa(port),
			"--requirepass", password, "--save", "", "--appendonly", "no", "--dir", dir)
		if err := server.Start(); err != nil {
			t.Fatal(err)
		}
		stopped := false
		stop := func() {
			if stopped {
				return
			}
			stopped = true
			_ = server.Process.Kill()
			_ = server.Wait()
		}
		t.Cleanup(stop)
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		for {
			if err := client.Ping(ctx).Err(); err == nil {
				return stop
			}
			if ctx.Err() != nil {
				t.Fatal("isolated Redis did not become ready")
			}
			time.Sleep(25 * time.Millisecond)
		}
	}
	return client, start
}

func TestCacheServiceWithIsolatedRedis(t *testing.T) {
	client, start := isolatedRedis(t)
	start()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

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

type fixtureCountReader struct {
	total uint64
	calls int
}

func (r *fixtureCountReader) GetTotalEvents(context.Context, int) (uint64, error) {
	r.calls++
	return r.total, nil
}
func (r *fixtureCountReader) GetTopPages(context.Context, int) ([]repositories.PageStat, error) {
	return nil, nil
}

type fixtureProjectLookup struct{}

func (fixtureProjectLookup) GetByAPIKey(context.Context, string) (*models.Project, error) {
	return &models.Project{ID: 1}, nil
}

func TestAnalyticsCacheFallbackAndRefillAfterRedisRestart(t *testing.T) {
	client, start := isolatedRedis(t)
	stop := start()
	reader := &fixtureCountReader{total: 3}
	handler := middleware.APIKeyMiddleware(fixtureProjectLookup{}, handlers.NewAnalyticsHandler(reader, NewCacheService(client)).GetTotalEvents)
	get := func(want string, calls int) {
		t.Helper()
		req := httptest.NewRequest(http.MethodGet, "/analytics/events?project_id=1", nil)
		req.Header.Set("X-API-Key", "fixture-key")
		res := httptest.NewRecorder()
		handler(res, req)
		if res.Code != http.StatusOK || res.Body.String() != want+"\n" || reader.calls != calls {
			t.Fatalf("response %d %q, DB calls %d; want 200 %s and %d calls", res.Code, res.Body.String(), reader.calls, want, calls)
		}
	}
	get(`{"total_events":3}`, 1)
	reader.total = 4
	get(`{"total_events":3}`, 1) // cached count, not fresh storage
	stop()
	get(`{"total_events":4}`, 2) // actual Redis outage, stub storage still serves reads
	start()
	get(`{"total_events":4}`, 3) // new Redis is empty; cache is refilled
	reader.total = 5
	get(`{"total_events":4}`, 3)
}
