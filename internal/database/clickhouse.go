package database

import (
	"context"
	"errors"
	"fmt"
	"os"

	"github.com/ClickHouse/clickhouse-go/v2"
)

func ConnectClickHouse() (clickhouse.Conn, error) {
	dsn := os.Getenv("CLICKHOUSE_DSN")
	if dsn == "" {
		dsn = "clickhouse://admin:admin@localhost:9000/default"
	}

	options, err := clickhouse.ParseDSN(dsn)
	if err != nil {
		return nil, errors.New("invalid ClickHouse connection configuration; check CLICKHOUSE_DSN")
	}
	conn, err := clickhouse.Open(options)
	if err != nil {
		return nil, err
	}

	if err := conn.Ping(context.Background()); err != nil {
		conn.Close()
		return nil, err
	}

	fmt.Println("Connected to ClickHouse")

	return conn, nil
}
