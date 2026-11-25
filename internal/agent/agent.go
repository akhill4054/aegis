package agent

import (
	"context"
	"fmt"

	"google.golang.org/adk/v2/agent"
	"google.golang.org/adk/v2/agent/llmagent"

	"aegis/internal/config"
)

func Initialize(ctx context.Context, cfg config.Config) (agent.Agent, error) {
	model, err := NewModel(ctx, cfg)
	if err != nil {
		return nil, err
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
