package database

import (
	"strings"
	"testing"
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
