package database

import (
	"context"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/ClickHouse/clickhouse-go/v2"
)

const clickHouseStartupTimeout = 5 * time.Second

func ConnectClickHouse() (clickhouse.Conn, error) {
	dsn := os.Getenv("CLICKHOUSE_DSN")
	if dsn == "" {
		dsn = "clickhouse://admin:admin@localhost:9000/default"
	}

	options, err := clickhouse.ParseDSN(dsn)
	if err != nil {
		return nil, errors.New("invalid ClickHouse connection configuration; check CLICKHOUSE_DSN")
	}
	// The native driver uses DialTimeout for TCP and the initial handshake.
	// Those happen before the ping can apply its context deadline.
	options.DialTimeout = capClickHouseDialTimeout(options.DialTimeout)
	conn, err := clickhouse.Open(options)
	if err != nil {
		return nil, err
	}

	if err := pingClickHouse(conn.Ping); err != nil {
		conn.Close()
		return nil, err
	}

	fmt.Println("Connected to ClickHouse")

	return conn, nil
}

func pingClickHouse(ping func(context.Context) error) error {
	ctx, cancel := context.WithTimeout(context.Background(), clickHouseStartupTimeout)
	defer cancel()
	return ping(ctx)
}

func capClickHouseDialTimeout(configured time.Duration) time.Duration {
	if configured > 0 && configured < clickHouseStartupTimeout {
		return configured
	}
	return clickHouseStartupTimeout
}
