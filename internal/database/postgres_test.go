package database

import (
	"strings"
	"testing"
	"time"
)

func TestConnectPostgresInvalidDatabaseURL(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://example:test-password@localhost:not-a-port/analytics")
	pool, err := ConnectPostgres()
	if pool != nil {
		pool.Close()
		t.Fatal("invalid DATABASE_URL returned a connection pool")
	}
	if err == nil {
		t.Fatal("invalid DATABASE_URL was accepted")
	}
	if !strings.Contains(err.Error(), "DATABASE_URL") || strings.Contains(err.Error(), "test-password") {
		t.Fatal("expected an error identifying DATABASE_URL without exposing credentials")
	}
}

func TestPostgresStartupPreservesShorterConfiguredTimeout(t *testing.T) {
	for _, tc := range []struct {
		params string
		want   time.Duration
	}{
		{"", postgresStartupTimeout},
		{"?connect_timeout=1", time.Second},
		{"?connect_timeout=30", postgresStartupTimeout},
	} {
		config, err := postgresStartupConfig("postgres://example:pw@localhost/db" + tc.params)
		if err != nil {
			t.Fatal(err)
		}
		if got := config.ConnConfig.ConnectTimeout; got != tc.want {
			t.Errorf("%q: got %s, want %s", tc.params, got, tc.want)
		}
	}
}
