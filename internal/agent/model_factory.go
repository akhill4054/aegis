package agent

import (
	"context"
	"fmt"

	"google.golang.org/adk/v2/model"
	"google.golang.org/adk/v2/model/gemini"
	"google.golang.org/genai"

	"aegis/internal/config"
)

// NewModel initializes the ADK LLM configured by cfg.
func NewModel(ctx context.Context, cfg config.Config) (model.LLM, error) {
	if cfg.UseLocalModel {
		return nil, fmt.Errorf(
			"local model %q (%s, think=%t) is not configured for the Go ADK runtime yet",
			cfg.LocalModel,
			cfg.OllamaBaseURL,
			cfg.LocalModelThink,
		)
	}

	llm, err := gemini.NewModel(ctx, cfg.GeminiModel, &genai.ClientConfig{
		Backend:  genai.BackendVertexAI,
		Project:  cfg.Project,
		Location: cfg.Location,
	})
	if err != nil {
		return nil, fmt.Errorf("create Gemini model: %w", err)
	}
	return llm, nil
}
