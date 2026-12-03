package agent

import (
	"encoding/json"
	"fmt"
	"log/slog"

	"google.golang.org/adk/v2/agent"
	"google.golang.org/adk/v2/agent/llmagent"
	"google.golang.org/adk/v2/model"
	"google.golang.org/genai"
)

func beforeModelCallback(ctx agent.Context, _ *model.LLMRequest) (*model.LLMResponse, error) {
	slog.Debug("Before model callback", "agent_name", ctx.AgentName())
	return nil, nil
}

func afterModelCallback(ctx agent.Context, _ *model.LLMResponse, _ error) (*model.LLMResponse, error) {
	slog.Info("Model invocation completed", "agent", ctx.AgentName())
	return nil, nil
}

// debugVertexInput observes the assembled SDK request body without logging headers.
func debugVertexInput(modelName string) llmagent.BeforeModelCallback {
	return func(ctx agent.Context, req *model.LLMRequest) (*model.LLMResponse, error) {
		if !slog.Default().Enabled(ctx, slog.LevelDebug) {
			return nil, nil
		}
		// Keep the logging hook scoped to this request.
		var cfg genai.GenerateContentConfig
		if req.Config != nil {
			cfg = *req.Config
		}
		var opts genai.HTTPOptions
		if cfg.HTTPOptions != nil {
			opts = *cfg.HTTPOptions
		}
		previous := opts.ExtrasRequestProvider
		opts.ExtrasRequestProvider = func(body map[string]any) map[string]any {
			if previous != nil {
				body = previous(body)
			}
			payload, err := json.MarshalIndent(body, "", "  ")
			if err != nil {
				slog.DebugContext(ctx, "Unable to encode Vertex input", "error", err)
				return body
			}
			// slog.TextHandler escapes newlines, so write the entire block together.
			fmt.Printf("level=DEBUG [VERTEX_INPUT] agent=%q model=%q invocation_id=%q\n%s\n",
				ctx.AgentName(), modelName, ctx.InvocationID(), payload)
			return body
		}
		cfg.HTTPOptions = &opts
		req.Config = &cfg
		return nil, nil
	}
}
