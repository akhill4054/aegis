package app

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/adk/v2/agent"
	"google.golang.org/adk/v2/session"

	aegisagent "aegis/internal/agent"
	"aegis/internal/config"
	"aegis/internal/embeddings"
	"aegis/internal/platform"
	"aegis/internal/platform/database"
	"aegis/internal/search"
	searchrepo "aegis/internal/search/repository"
	"aegis/internal/security/pii"
)

// App holds the shared runtime dependencies for Aegis entrypoints.
type App struct {
	Config         config.Config
	Pool           *pgxpool.Pool
	PIIService     *pii.PIIService
	RootAgent      agent.Agent
	SessionService session.Service
}

// New loads configuration and initializes the shared Aegis dependencies.
func New(ctx context.Context) (*App, error) {
	a, err := NewWorkflow(ctx)
	if err != nil {
		return nil, err
	}
	a.SessionService, err = database.NewSessionService(a.Pool, a.Config.ADKAutoMigrate)
	if err != nil {
		a.Close()
		return nil, fmt.Errorf("initialize session service: %w", err)
	}
	slog.Info("Session service initialized")
	return a, nil
}

// NewWorkflow initializes agent dependencies without opening a persistent session store.
// Callers provide their own session service and must close the returned App.
func NewWorkflow(ctx context.Context) (*App, error) {
	cfg, err := config.Load()
	if err != nil {
		return nil, fmt.Errorf("load configuration: %w", err)
	}

	jsonLogs := platform.UseJSONLogs(cfg.AppEnv)
	platform.SetupLogging(cfg.LogLevel, jsonLogs)
	slog.Info("Configuration loaded",
		"app_env", cfg.AppEnv,
		"log_level", cfg.LogLevel,
		"json_logs", jsonLogs,
		"project", cfg.Project,
		"location", cfg.Location,
	)

	pool, err := database.ConnectWithStartupTimeout(ctx, cfg.DatabaseURL, cfg.DatabaseStartupTimeout)
	if err != nil {
		return nil, fmt.Errorf("connect database: %w", err)
	}
	slog.Info("Database connection pool initialized")

	piiService, err := pii.NewPIIService(ctx, cfg)
	if err != nil {
		pool.Close()
		return nil, fmt.Errorf("initialize PII service: %w", err)
	}
	slog.Info("PII service initialized", "dlp_mode", cfg.DLPMode)

	embedder, err := embeddings.NewProviderWithContext(ctx, cfg)
	if err != nil {
		if closeErr := piiService.Close(); closeErr != nil {
			slog.Warn("Failed to close PII service during cleanup", "error", closeErr)
		}
		pool.Close()
		return nil, fmt.Errorf("initialize embedder: %w", err)
	}
	slog.Info("Embedder initialized",
		"provider", cfg.EmbeddingProvider,
		"model", cfg.EmbeddingModel,
		"dimensions", cfg.EmbeddingDimensions,
	)

	knowledgeService := search.NewKnowledgeService(
		searchrepo.NewKnowledgeRepository(pool, cfg.PolicyMinTermCoverage),
		piiService,
		embedder,
		cfg.PolicyMaxDistance,
	)

	rootAgent, err := aegisagent.Initialize(ctx, cfg, knowledgeService)
	if err != nil {
		if closeErr := piiService.Close(); closeErr != nil {
			slog.Warn("Failed to close PII service during cleanup", "error", closeErr)
		}
		pool.Close()
		return nil, fmt.Errorf("initialize agent: %w", err)
	}
	slog.Info("Agent initialized", "use_local_model", cfg.UseLocalModel)

	return &App{
		Config:     cfg,
		Pool:       pool,
		PIIService: piiService,
		RootAgent:  rootAgent,
	}, nil
}

// Close releases resources held by the application.
func (a *App) Close() {
	if a == nil {
		return
	}
	if a.PIIService != nil {
		if err := a.PIIService.Close(); err != nil {
			slog.Warn("Failed to close PII service", "error", err)
		} else {
			slog.Info("PII service closed")
		}
	}
	if a.Pool != nil {
		a.Pool.Close()
		slog.Info("Database connection pool closed")
	}
}
