package app

import (
	"context"
	"fmt"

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
	cfg, err := config.Load()
	if err != nil {
		return nil, fmt.Errorf("load configuration: %w", err)
	}

	platform.SetupLogging(cfg.LogLevel, false)

	pool, err := database.ConnectWithStartupTimeout(ctx, cfg.DatabaseURL, cfg.DatabaseStartupTimeout)
	if err != nil {
		return nil, fmt.Errorf("connect database: %w", err)
	}

	piiService, err := pii.NewPIIService(ctx, cfg)
	if err != nil {
		pool.Close()
		return nil, fmt.Errorf("initialize PII service: %w", err)
	}

	embedder, err := embeddings.NewEmbedder(cfg.OllamaBaseURL, cfg.EmbeddingModel, cfg.EmbeddingDimensions)
	if err != nil {
		piiService.Close()
		pool.Close()
		return nil, fmt.Errorf("initialize embedder: %w", err)
	}

	knowledgeService := search.NewKnowledgeService(
		searchrepo.NewKnowledgeRepository(pool),
		piiService,
		embedder,
		cfg.PolicyMaxDistance,
	)

	rootAgent, err := aegisagent.Initialize(ctx, cfg, knowledgeService)
	if err != nil {
		piiService.Close()
		pool.Close()
		return nil, fmt.Errorf("initialize agent: %w", err)
	}

	sessionService, err := database.NewSessionService(pool, cfg.ADKAutoMigrate)
	if err != nil {
		piiService.Close()
		pool.Close()
		return nil, fmt.Errorf("initialize session service: %w", err)
	}

	return &App{
		Config:         cfg,
		Pool:           pool,
		PIIService:     piiService,
		RootAgent:      rootAgent,
		SessionService: sessionService,
	}, nil
}

// Close releases resources held by the application.
func (a *App) Close() {
	if a == nil {
		return
	}
	if a.PIIService != nil {
		a.PIIService.Close()
	}
	if a.Pool != nil {
		a.Pool.Close()
	}
}
