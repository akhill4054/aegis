package database

import (
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"google.golang.org/adk/v2/session"
	dbsession "google.golang.org/adk/v2/session/database"
	"gorm.io/driver/postgres"
)

// NewSessionService creates an ADK database-backed session.Service reusing pool
// and optionally runs AutoMigrate to ensure the required session and event tables exist.
func NewSessionService(pool *pgxpool.Pool, autoMigrate bool) (session.Service, error) {
	if pool == nil {
		return nil, fmt.Errorf("database pool is required")
	}

	sqlDB := stdlib.OpenDBFromPool(pool)
	svc, err := dbsession.NewSessionService(postgres.New(postgres.Config{
		Conn: sqlDB,
	}))
	if err != nil {
		return nil, fmt.Errorf("create database session service: %w", err)
	}

	if !autoMigrate {
		return svc, nil
	}
	if err := dbsession.AutoMigrate(svc); err != nil {
		return nil, fmt.Errorf("auto-migrate database session tables: %w", err)
	}

	return svc, nil
}
