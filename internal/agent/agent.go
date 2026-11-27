package agent

import (
	"context"
	"fmt"

	"google.golang.org/adk/v2/agent"
	"google.golang.org/adk/v2/tool"

	"aegis/internal/config"
)

// Initialize builds the Aegis root compliance workflow agent.
func Initialize(ctx context.Context, cfg config.Config, tools []tool.Tool) (agent.Agent, error) {
	llm, err := NewModel(ctx, cfg)
	if err != nil {
		return nil, err
	}

	orchestrator, err := NewOrchestratorAgent(llm, tools)
	if err != nil {
		return nil, fmt.Errorf("create orchestrator agent: %w", err)
	}

	validator, err := NewValidatorAgent(llm, tools)
	if err != nil {
		return nil, fmt.Errorf("create validator agent: %w", err)
	}

	rootAgent, err := NewComplianceWorkflow(orchestrator, validator, cfg.AppEnv)
	if err != nil {
		return nil, fmt.Errorf("create compliance workflow: %w", err)
	}
	return rootAgent, nil
}
