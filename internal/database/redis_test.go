package database

import "testing"

func TestNewRedisClientUsesConfiguredAddress(t *testing.T) {
	for _, tt := range []struct {
		name string
		env  string
		want string
	}{
		{"host port published by Compose", "", "localhost:6380"},
		{"in-network address override", "redis:6379", "redis:6379"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("REDIS_ADDR", tt.env)
			client := NewRedisClient()
			defer client.Close()
			options := client.Options()
			if options.Addr != tt.want {
				t.Errorf("address = %q, want %q", options.Addr, tt.want)
			}
			if !options.ContextTimeoutEnabled {
				t.Error("Redis should honor the cache operation's context deadline")
			}
		})
	}
}
