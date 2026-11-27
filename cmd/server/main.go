package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/gin-gonic/gin"
	"google.golang.org/adk/v2/session"

	"aegis/internal/agent"
	"aegis/internal/api/dependencies"
	"aegis/internal/api/routes"
	"aegis/internal/chat"
	"aegis/internal/config"
	"aegis/internal/domain/repository"
	"aegis/internal/middleware"
	"aegis/internal/platform"
	"aegis/internal/platform/audit"
	"aegis/internal/platform/database"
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

	rootAgent, err := agent.Initialize(ctx, cfg)
	if err != nil {
		log.Fatalf("initialize agent: %v", err)
	}

	var (
		authMiddleware gin.HandlerFunc
		chatService    *chat.ChatService
	)
	if cfg.DatabaseURL != "" {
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

		authClient, err := dependencies.NewFirebaseAuthClient(ctx, cfg.Project)
		if err != nil {
			log.Fatalf("initialize Firebase auth: %v", err)
		}

		auditService := audit.NewService(repository.NewAuditRepository(pool))
		chatService, err = chat.NewChatService(rootAgent, session.InMemoryService(), piiService, auditService)
		if err != nil {
			log.Fatalf("initialize chat service: %v", err)
		}
		authMiddleware = dependencies.RequireAuth(authClient)
	}

	router := gin.New()
	middleware.Register(router)
	routes.Register(router, authMiddleware, chatService)

	if err := platform.Run(ctx, cfg.Address(), router); err != nil {
		log.Fatalf("run server: %v", err)
	}
}
