package database

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestClickHouseStartupPingHasDeadlineAndReleasesContext(t *testing.T) {
	var observed context.Context
	sentinel := errors.New("database unavailable")
	err := pingClickHouse(func(ctx context.Context) error {
		observed = ctx
		deadline, ok := ctx.Deadline()
		if remaining := time.Until(deadline); !ok || remaining <= 0 || remaining > clickHouseStartupTimeout {
			t.Fatalf("expected a positive startup deadline of at most %s", clickHouseStartupTimeout)
		}
		return sentinel
	})
	if !errors.Is(err, sentinel) || !errors.Is(observed.Err(), context.Canceled) {
		t.Fatalf("got ping error %v and context error %v", err, observed.Err())
	}
}

func TestInvalidClickHouseDSNErrorOmitsCredentials(t *testing.T) {
	t.Setenv("CLICKHOUSE_DSN", "clickhouse://test-user:test-password@localhost:not-a-port/default")
	conn, err := ConnectClickHouse()
	if conn != nil {
		_ = conn.Close()
		t.Fatal("invalid DSN should not open a connection")
	}
	if err == nil || !strings.Contains(err.Error(), "CLICKHOUSE_DSN") || strings.Contains(err.Error(), "test-password") {
		t.Fatalf("expected sanitized CLICKHOUSE_DSN error, got %v", err)
	}
}

func TestClickHouseDialTimeoutKeepsShorterConfiguredTimeout(t *testing.T) {
	for _, tc := range []struct{ configured, want time.Duration }{
		{0, clickHouseStartupTimeout},
		{30 * time.Second, clickHouseStartupTimeout},
		{500 * time.Millisecond, 500 * time.Millisecond},
	} {
		if got := capClickHouseDialTimeout(tc.configured); got != tc.want {
			t.Errorf("dial timeout %s: got %s, want %s", tc.configured, got, tc.want)
		}
	}
}
