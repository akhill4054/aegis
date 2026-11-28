package main

import (
	"context"
	"log"
	"os"

	"google.golang.org/adk/v2/agent"
	"google.golang.org/adk/v2/artifact"
	"google.golang.org/adk/v2/cmd/launcher"
	"google.golang.org/adk/v2/cmd/launcher/universal"
	"google.golang.org/adk/v2/cmd/launcher/web"
	"google.golang.org/adk/v2/cmd/launcher/web/api"
	"google.golang.org/adk/v2/cmd/launcher/web/webui"
	"google.golang.org/adk/v2/tool"

	aegisagent "aegis/internal/agent"
	"aegis/internal/agent/tools"
	"aegis/internal/config"
	"aegis/internal/domain/repository"
	"aegis/internal/platform"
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

	ctx := context.Background()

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

	rootAgent, err := aegisagent.Initialize(ctx, cfg, []tool.Tool{policySearchTool})
	if err != nil {
		log.Fatalf("initialize agent: %v", err)
	}

	sessionService, err := database.NewSessionService(pool)
	if err != nil {
		log.Fatalf("initialize session service: %v", err)
	}

	adkConfig := &launcher.Config{
		AgentLoader:     agent.NewSingleLoader(rootAgent),
		SessionService:  sessionService,
		ArtifactService: artifact.InMemoryService(),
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
