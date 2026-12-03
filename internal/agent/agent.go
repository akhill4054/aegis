package agent

import (
	"context"
	"fmt"

	"google.golang.org/adk/v2/agent"
	"google.golang.org/adk/v2/agent/llmagent"

	"aegis/internal/config"
	"aegis/internal/search"
)

// Initialize builds the Aegis root compliance workflow agent.
func Initialize(ctx context.Context, cfg config.Config, knowledgeService *search.KnowledgeService) (agent.Agent, error) {
	llm, err := NewModel(ctx, cfg)
	if err != nil {
		return nil, err
	}

	var callbacks []llmagent.BeforeModelCallback
	if cfg.DebugVertexInput && !cfg.UseLocalModel {
		callbacks = append(callbacks, debugVertexInput(cfg.GeminiModel))
	}

	orchestrator, err := NewOrchestratorAgent(ctx, llm, knowledgeService, callbacks...)
	if err != nil {
		return nil, fmt.Errorf("create orchestrator agent: %w", err)
	}

	validator, err := NewValidatorAgent(ctx, llm, knowledgeService, callbacks...)
	if err != nil {
		return nil, fmt.Errorf("create validator agent: %w", err)
	}

	rootAgent, err := NewComplianceWorkflow(orchestrator, validator, cfg.AppEnv)
	if err != nil {
		return nil, fmt.Errorf("create compliance workflow: %w", err)
	}
	return rootAgent, nil
}
