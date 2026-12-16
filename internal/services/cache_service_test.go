package services

import (
	"context"
	"errors"
	"net"
	"reflect"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
)

type cacheCommandHook struct {
	run redis.ProcessHook
}

func (h cacheCommandHook) DialHook(redis.DialHook) redis.DialHook {
	return func(context.Context, string, string) (net.Conn, error) {
		return nil, errors.New("test must not open a Redis connection")
	}
}

func (h cacheCommandHook) ProcessHook(redis.ProcessHook) redis.ProcessHook { return h.run }
func (h cacheCommandHook) ProcessPipelineHook(next redis.ProcessPipelineHook) redis.ProcessPipelineHook {
	return next
}

func TestCacheOperationsUseBoundedContextsAndExpireCounts(t *testing.T) {
	client := redis.NewClient(&redis.Options{Addr: "127.0.0.1:1"})
	defer client.Close()

	cache := NewCacheService(client)
	parent, cancel := context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
	defer cancel()
	parentDeadline, _ := parent.Deadline()
	want := [][]any{{"set", "analytics:events:7", "42", "ex", int64(300)}, {"get", "analytics:events:7"}}
	got := 0

	client.AddHook(cacheCommandHook{run: func(ctx context.Context, cmd redis.Cmder) error {
		if got >= len(want) {
			t.Fatalf("unexpected cache command: %v", cmd.Args())
		}
		if !reflect.DeepEqual(cmd.Args(), want[got]) {
			t.Errorf("command = %#v, want %#v", cmd.Args(), want[got])
		}
		deadline, ok := ctx.Deadline()
		if got == 0 {
			if !ok || time.Until(deadline) > 300*time.Millisecond {
				t.Errorf("write did not use the 300 ms deadline: %v", deadline)
			}
		} else if !ok || !deadline.Equal(parentDeadline) || !errors.Is(ctx.Err(), context.DeadlineExceeded) {
			t.Errorf("read did not inherit the caller's expired deadline: %v, %v", deadline, ctx.Err())
		}
		got++
		return ctx.Err()
	}})

	if err := cache.Set(context.Background(), "analytics:events:7", "42"); err != nil {
		t.Fatalf("set: %v", err)
	}
	if _, err := cache.Get(parent, "analytics:events:7"); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("get error = %v, want caller deadline", err)
	}
	if got != len(want) {
		t.Fatalf("observed %d commands, want %d", got, len(want))
	}
}
