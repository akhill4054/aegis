package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/gin-gonic/gin"
	"google.golang.org/adk/v2/tool"

	"aegis/internal/agent"
	"aegis/internal/agent/tools"
	"aegis/internal/api/dependencies"
	"aegis/internal/api/routes"
	"aegis/internal/chat"
	"aegis/internal/config"
	"aegis/internal/domain/repository"
	"aegis/internal/middleware"
	"aegis/internal/platform"
	"aegis/internal/platform/audit"
	"aegis/internal/platform/database"
	"aegis/internal/search"
	"aegis/internal/security/pii"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("load configuration: %v", err)
	}

	platform.SetupLogging(cfg.LogLevel, false)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := database.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("connect database: %v", err)
	}
	defer pool.Close()

	piiService, err := pii.NewPIIService(ctx, cfg)
	if err != nil {
		log.Fatalf("initialize PII service: %v", err)
	}
	defer piiService.Close()

	embedder, err := search.NewEmbedder(cfg.OllamaBaseURL, cfg.EmbeddingModel, cfg.EmbeddingDimensions)
	if err != nil {
		log.Fatalf("initialize embedder: %v", err)
	}
	knowledgeService := search.NewKnowledgeService(
		repository.NewKnowledgeRepository(pool),
		piiService,
		embedder,
		cfg.PolicyMaxDistance,
	)
	policySearchTool, err := tools.NewPolicySearchTool(knowledgeService)
	if err != nil {
		log.Fatalf("initialize policy search tool: %v", err)
	}

	rootAgent, err := agent.Initialize(ctx, cfg, []tool.Tool{policySearchTool})
	if err != nil {
		log.Fatalf("initialize agent: %v", err)
	}

	authClient, err := dependencies.NewFirebaseAuthClient(ctx, cfg.Project)
	if err != nil {
		log.Fatalf("initialize Firebase auth: %v", err)
	}

	sessionService, err := database.NewSessionService(pool)
	if err != nil {
		log.Fatalf("initialize session service: %v", err)
	}

	auditService := audit.NewService(repository.NewAuditRepository(pool))
	chatService, err := chat.NewChatService(rootAgent, sessionService, piiService, auditService)
	if err != nil {
		log.Fatalf("initialize chat service: %v", err)
	}

	router := gin.New()
	middleware.Register(router)
	routes.Register(router, dependencies.RequireAuth(authClient), chatService)

	if err := platform.Run(ctx, cfg.Address(), router); err != nil {
		log.Fatalf("run server: %v", err)
	}
}
