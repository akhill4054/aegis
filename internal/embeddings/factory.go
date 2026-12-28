package embeddings

import (
	"context"
	"fmt"

	"aegis/internal/config"
	"aegis/internal/search"
)

// NewProvider preserves the original constructor for callers without a context.
func NewProvider(cfg config.Config) (search.TextEmbedder, error) {
	return NewProviderWithContext(context.Background(), cfg)
}

// NewProviderWithContext propagates cancellation during provider initialization.
func NewProviderWithContext(ctx context.Context, cfg config.Config) (search.TextEmbedder, error) {
	switch cfg.EmbeddingProvider {
	case "", config.ProviderOllama:
		return newOllamaEmbedder(cfg)
	case config.ProviderVertexAI, "vertex-ai":
		return newVertexEmbedder(ctx, cfg)
	default:
		return nil, fmt.Errorf("unsupported embedding provider %q", cfg.EmbeddingProvider)
	}
}
