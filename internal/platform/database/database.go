package database

import (
	"context"
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Connect opens a PostgreSQL connection pool using databaseURL and verifies connectivity.
func Connect(ctx context.Context, databaseURL string) (*pgxpool.Pool, error) {
	connString, err := BuildPostgresURL(databaseURL)
	if err != nil {
		return nil, err
	}

	pool, err := pgxpool.New(ctx, connString)
	if err != nil {
		return nil, fmt.Errorf("create database pool: %w", err)
	}

	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping database: %w", err)
	}

	return pool, nil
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
