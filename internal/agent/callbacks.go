package agent

import (
	"log/slog"

	"google.golang.org/adk/v2/agent"
	"google.golang.org/adk/v2/model"
)

func beforeModelCallback(ctx agent.Context, _ *model.LLMRequest) (*model.LLMResponse, error) {
	// Capture the already-sanitized user message for audit.
	slog.Debug("Before model callback", "agent_name", ctx.AgentName())
	return nil, nil
}

func afterModelCallback(ctx agent.Context, _ *model.LLMResponse, _ error) (*model.LLMResponse, error) {
	slog.Info("Model invocation completed", "agent", ctx.AgentName())
	return nil, nil
}
