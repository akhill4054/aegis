package agent

import (
	"context"
	"fmt"

	"google.golang.org/adk/v2/agent"
	"google.golang.org/adk/v2/agent/llmagent"
	"google.golang.org/adk/v2/model/gemini"
	"google.golang.org/genai"

	"aegis/internal/config"
)

func Initialize(ctx context.Context, cfg config.Config) (agent.Agent, error) {
	model, err := gemini.NewModel(ctx, cfg.GeminiModel, &genai.ClientConfig{
		Backend:  genai.BackendVertexAI,
		Project:  cfg.Project,
		Location: cfg.Location,
	})
	if err != nil {
		return nil, fmt.Errorf("create Gemini model: %w", err)
	}

	initialized, err := llmagent.New(llmagent.Config{
		Name:        "banking_assistant",
		Model:       model,
		Description: "Banking assistant agent (tools are not configured yet).",
		Instruction: "You are a banking assistant.",
	})
	if err != nil {
		return nil, fmt.Errorf("create ADK agent: %w", err)
	}
	return initialized, nil
}
