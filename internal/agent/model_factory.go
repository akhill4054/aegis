package agent

import (
	"context"
	"fmt"
	"strings"

	"github.com/openai/openai-go/v3/option"
	"google.golang.org/adk/v2/model"
	"google.golang.org/adk/v2/model/gemini"
	"google.golang.org/adk/v2/model/openaimodel"
	"google.golang.org/genai"

	"aegis/internal/config"
)

// NewModel initializes the ADK LLM configured by cfg.
// When USE_LOCAL_MODEL is true, it connects to Ollama's OpenAI-compatible
// chat completions endpoint; otherwise it uses Vertex AI Gemini.
func NewModel(ctx context.Context, cfg config.Config) (model.LLM, error) {
	if cfg.UseLocalModel {
		modelName := stripOllamaPrefix(cfg.LocalModel)
		origin := cfg.OllamaChatBaseURL
		if origin == "" {
			origin = cfg.OllamaBaseURL
		}
		baseURL := ollamaChatBaseURL(origin)

		llm, err := openaimodel.NewModel(ctx, modelName, &openaimodel.ClientConfig{
			APIKey:  "ollama",
			BaseURL: baseURL,
			API:     openaimodel.APIChatCompletions,
			Options: []option.RequestOption{
				option.WithJSONSet("think", cfg.LocalModelThink),
			},
		})
		if err != nil {
			return nil, fmt.Errorf("create local model %q: %w", cfg.LocalModel, err)
		}
		return llm, nil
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

func stripOllamaPrefix(modelName string) string {
	name := strings.TrimSpace(modelName)
	for _, prefix := range []string{"ollama_chat/", "ollama/"} {
		if strings.HasPrefix(name, prefix) {
			return strings.TrimPrefix(name, prefix)
		}
	}
	return name
}

func ollamaChatBaseURL(rawBaseURL string) string {
	base := strings.TrimRight(strings.TrimSpace(rawBaseURL), "/")
	if strings.HasSuffix(base, "/v1") {
		return base
	}
	return base + "/v1"
}
