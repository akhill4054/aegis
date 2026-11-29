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

	"aegis/internal/app"
)

func main() {
	ctx := context.Background()

	a, err := app.New(ctx)
	if err != nil {
		log.Fatalf("initialize app: %v", err)
	}
	defer a.Close()

	adkConfig := &launcher.Config{
		AgentLoader:     agent.NewSingleLoader(a.RootAgent),
		SessionService:  a.SessionService,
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
