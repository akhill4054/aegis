package embeddings

import (
	"context"
	"fmt"

	"aegis/internal/config"
	"aegis/internal/search"
)

// NewProviderWithContext propagates cancellation during provider initialization.
// The environment loader blocks Vertex until corpus compatibility checks are in place.
func NewProviderWithContext(ctx context.Context, cfg config.Config) (search.TextEmbedder, error) {
	if cfg.EmbeddingProvider == config.ProviderVertexAI {
		return newVertexEmbedder(ctx, cfg)
	}
	return NewProvider(cfg)
}

// NewProvider preserves the original Ollama constructor for existing callers.
func NewProvider(cfg config.Config) (search.TextEmbedder, error) {
	switch cfg.EmbeddingProvider {
	case "", config.ProviderOllama:
		return newOllamaEmbedder(cfg)
	default:
		return nil, fmt.Errorf("unsupported embedding provider %q", cfg.EmbeddingProvider)
	}
}
