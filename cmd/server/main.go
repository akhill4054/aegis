package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/gin-gonic/gin"

	"aegis/internal/api/routes"
	"aegis/internal/app"
	"aegis/internal/audit"
	auditrepo "aegis/internal/audit/repository"
	"aegis/internal/auth"
	"aegis/internal/chat"
	"aegis/internal/middleware"
	"aegis/internal/platform"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	a, err := app.New(ctx)
	if err != nil {
		log.Fatalf("initialize app: %v", err)
	}
	defer a.Close()

	authClient, err := auth.NewFirebaseAuthClient(ctx, a.Config.FirebaseProject)
	if err != nil {
		log.Fatalf("initialize Firebase auth: %v", err)
	}

	auditService := audit.NewService(auditrepo.NewAuditRepository(a.Pool, a.Config.AuditStoreRaw))
	chatService, err := chat.NewChatService(a.RootAgent, a.SessionService, a.PIIService, auditService)
	if err != nil {
		log.Fatalf("initialize chat service: %v", err)
	}

	router := gin.New()
	middleware.Register(router)
	routes.Register(router, auth.RequireAuth(authClient), chatService)

	if err := platform.Run(ctx, a.Config.Address(), router); err != nil {
		log.Fatalf("run server: %v", err)
	}
}
