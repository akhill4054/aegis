package embeddings

import (
	"fmt"

	"aegis/internal/config"
	"aegis/internal/search"
)

// NewProvider selects the same embedding implementation for serving, seeding and evaluation.
func NewProvider(cfg config.Config) (search.TextEmbedder, error) {
	switch cfg.EmbeddingProvider {
	case "", config.ProviderOllama:
		origin := cfg.OllamaEmbeddingBaseURL
		if origin == "" {
			origin = cfg.OllamaBaseURL
		}
		return NewEmbedder(origin, cfg.EmbeddingModel, cfg.EmbeddingDimensions)
	default:
		return nil, fmt.Errorf("unsupported embedding provider %q", cfg.EmbeddingProvider)
	}
}
