package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/gin-gonic/gin"

	"aegis/internal/agent"
	"aegis/internal/api/routes"
	"aegis/internal/config"
	"aegis/internal/middleware"
	"aegis/internal/platform"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("load configuration: %v", err)
	}

	platform.SetupLogging(cfg.LogLevel, false)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if _, err := agent.Initialize(ctx, cfg); err != nil {
		log.Fatalf("initialize agent: %v", err)
	}

	router := gin.New()
	middleware.Register(router)
	routes.Register(router)

	if err := platform.Run(ctx, cfg.Address(), router); err != nil {
		log.Fatalf("run server: %v", err)
	}
}
