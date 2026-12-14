package database

import (
	"context"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

const postgresStartupTimeout = 5 * time.Second

func ConnectPostgres() (*pgxpool.Pool, error) {
	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		databaseURL = "postgres://admin:admin@localhost:5432/analytics"
	}

	config, err := postgresStartupConfig(databaseURL)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), postgresStartupTimeout)
	defer cancel()
	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		return nil, err
	}

	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, err
	}

	fmt.Println("Connected to PostgreSQL")
	return pool, nil
}

func postgresStartupConfig(dsn string) (*pgxpool.Config, error) {
	config, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return nil, errors.New("invalid PostgreSQL connection configuration; check DATABASE_URL")
	}
	// Pool connection construction may outlive the caller waiting for Ping.
	if timeout := config.ConnConfig.ConnectTimeout; timeout <= 0 || timeout > postgresStartupTimeout {
		config.ConnConfig.ConnectTimeout = postgresStartupTimeout
	}
	return config, nil
}
