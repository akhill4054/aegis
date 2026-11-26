package main

import (
	"context"
	"log"
	"os"

	"google.golang.org/adk/v2/agent"
	"google.golang.org/adk/v2/cmd/launcher"
	"google.golang.org/adk/v2/cmd/launcher/universal"
	"google.golang.org/adk/v2/cmd/launcher/web"
	"google.golang.org/adk/v2/cmd/launcher/web/api"
	"google.golang.org/adk/v2/cmd/launcher/web/webui"

	aegisagent "aegis/internal/agent"
	"aegis/internal/config"
	"aegis/internal/platform"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("load configuration: %v", err)
	}

	platform.SetupLogging(cfg.LogLevel, false)

	ctx := context.Background()
	rootAgent, err := aegisagent.Initialize(ctx, cfg)
	if err != nil {
		log.Fatalf("initialize agent: %v", err)
	}

	adkConfig := &launcher.Config{
		AgentLoader: agent.NewSingleLoader(rootAgent),
	}

	args := os.Args[1:]
	if len(args) == 0 {
		args = []string{"web", "api", "webui"}
	}

	l := universal.NewLauncher(web.NewLauncher(webui.NewLauncher(), api.NewLauncher()))
	if err := l.Execute(ctx, adkConfig, args); err != nil {
		log.Fatalf("run ADK launcher: %v", err)
	}
}
