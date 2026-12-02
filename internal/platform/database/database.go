package database

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Connect opens a PostgreSQL connection pool using databaseURL and verifies connectivity.
func Connect(ctx context.Context, databaseURL string) (*pgxpool.Pool, error) {
	return ConnectWithStartupTimeout(ctx, databaseURL, 0)
}

// ConnectWithStartupTimeout retries transient ping failures within a positive startup window.
func ConnectWithStartupTimeout(ctx context.Context, databaseURL string, timeout time.Duration) (*pgxpool.Pool, error) {
	connString, err := BuildPostgresURL(databaseURL)
	if err != nil {
		return nil, err
	}

	pool, err := pgxpool.New(ctx, connString)
	if err != nil {
		return nil, fmt.Errorf("create database pool: %w", err)
	}

	if err := ping(ctx, pool, timeout); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping database: %w", err)
	}

	return pool, nil
}

func ping(ctx context.Context, pool *pgxpool.Pool, timeout time.Duration) error {
	if timeout <= 0 {
		return pool.Ping(ctx)
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	for delay := time.Second; ; delay = min(2*delay, 5*time.Second) {
		attempt, stop := context.WithTimeout(ctx, 5*time.Second)
		err := pool.Ping(attempt)
		stop()
		if err == nil {
			return nil
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if !retryable(err) {
			return err
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("%w (last ping: %v)", ctx.Err(), err)
		case <-time.After(delay):
		}
	}
}

func retryable(err error) bool {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return pgErr.Code == "57P03" || pgErr.Code == "53300"
	}
	var opErr *net.OpError
	return errors.As(err, &opErr) || errors.Is(err, io.EOF) || errors.Is(err, context.DeadlineExceeded)
}

// BuildPostgresURL converts a libpq key=value connection string into a postgresql:// URL.
// Existing postgres:// or postgresql:// URLs are returned unchanged.
func BuildPostgresURL(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", fmt.Errorf("DATABASE_URL is required")
	}

	if strings.HasPrefix(raw, "postgres://") || strings.HasPrefix(raw, "postgresql://") {
		return raw, nil
	}

	params := make(map[string]string)
	for _, item := range strings.Fields(raw) {
		key, value, ok := strings.Cut(item, "=")
		if !ok {
			return "", fmt.Errorf("invalid DATABASE_URL parameter %q", item)
		}
		params[key] = value
	}

	host := params["host"]
	if portStr := params["port"]; portStr != "" {
		if _, err := strconv.Atoi(portStr); err != nil {
			return "", fmt.Errorf("invalid DATABASE_URL port %q: %w", portStr, err)
		}
		host = host + ":" + portStr
	}

	var userInfo *url.Userinfo
	if user := params["user"]; user != "" {
		if password, hasPassword := params["password"]; hasPassword {
			userInfo = url.UserPassword(user, password)
		} else {
			userInfo = url.User(user)
		}
	}

	u := &url.URL{
		Scheme: "postgresql",
		User:   userInfo,
		Host:   host,
	}
	if dbname := params["dbname"]; dbname != "" {
		u.Path = "/" + dbname
	}

	return u.String(), nil
}
