package main

import (
	"context"
	"fmt"
	"log/slog"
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

	if err := run(ctx); err != nil {
		slog.Error("Server exited with error", "error", err)
		os.Exit(1)
	}
	slog.Info("Server exited cleanly")
}

func run(ctx context.Context) error {
	a, err := app.New(ctx)
	if err != nil {
		return fmt.Errorf("initialize app: %w", err)
	}
	defer a.Close()
	slog.Info("Starting Aegis server", "app_env", a.Config.AppEnv, "address", a.Config.Address())

	authClient, err := auth.NewFirebaseAuthClient(ctx, a.Config.FirebaseProject)
	if err != nil {
		return fmt.Errorf("initialize Firebase auth: %w", err)
	}
	slog.Info("Firebase auth client initialized", "project", a.Config.Project)

	auditService := audit.NewService(auditrepo.NewAuditRepository(a.Pool, a.Config.AuditStoreRaw))
	chatService, err := chat.NewChatService(a.RootAgent, a.SessionService, a.PIIService, auditService)
	if err != nil {
		return fmt.Errorf("initialize chat service: %w", err)
	}
	slog.Info("Chat service initialized")

	if platform.UseJSONLogs(a.Config.AppEnv) {
		gin.SetMode(gin.ReleaseMode)
	}
	router := gin.New()
	middleware.Register(router)
	routes.Register(router, auth.RequireAuth(authClient), chatService)
	slog.Info("HTTP routes registered", "gin_mode", gin.Mode(), "address", a.Config.Address())

	if err := platform.Run(ctx, a.Config.Address(), router); err != nil {
		return fmt.Errorf("run server: %w", err)
	}
	return nil
}
