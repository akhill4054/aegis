package embeddings

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"
	"sync"

	"google.golang.org/genai"

	"aegis/internal/config"
	"aegis/internal/embeddings/preprocess"
)

const (
	vertexModel       = "gemini-embedding-001"
	vertexConcurrency = 4
)

type vertexEmbedder struct {
	client *genai.Client
	slots  chan struct{}
}

func (e *vertexEmbedder) EmbeddingInfo() (provider, model string) {
	return config.ProviderVertexAI, vertexModel
}

func newVertexEmbedder(ctx context.Context, cfg config.Config) (*vertexEmbedder, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if strings.TrimSpace(cfg.Project) == "" || strings.TrimSpace(cfg.EmbeddingLocation) == "" {
		return nil, errors.New("Vertex embeddings require GOOGLE_CLOUD_PROJECT and an embedding location")
	}
	if cfg.EmbeddingModel != vertexModel || cfg.EmbeddingDimensions != defaultEmbeddingDimensions {
		return nil, fmt.Errorf("Vertex embeddings require %s with %d dimensions", vertexModel, defaultEmbeddingDimensions)
	}
	client, err := genai.NewClient(ctx, &genai.ClientConfig{
		Backend:  genai.BackendVertexAI,
		Project:  cfg.Project,
		Location: cfg.EmbeddingLocation,
	})
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, errors.New("initialize Vertex embedding client: check project, location and application default credentials")
	}
	return &vertexEmbedder{client: client, slots: make(chan struct{}, vertexConcurrency)}, nil
}

// Acquire before spawning workers so concurrent batches and queries share one limit.
func (e *vertexEmbedder) acquire(ctx context.Context) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case e.slots <- struct{}{}:
		return nil
	}
}

func (e *vertexEmbedder) EmbedText(ctx context.Context, text string) ([]float64, error) {
	ctx, cancel := context.WithTimeout(ctx, singleEmbedTimeout)
	defer cancel()
	if err := e.acquire(ctx); err != nil {
		return nil, err
	}
	defer func() { <-e.slots }()
	return e.embed(ctx, preprocess.Query(text), "RETRIEVAL_QUERY")
}

func (e *vertexEmbedder) EmbedDocuments(ctx context.Context, texts []string) ([][]float64, error) {
	if len(texts) == 0 {
		return nil, nil
	}
	ctx, stop := context.WithTimeout(ctx, batchEmbedTimeout)
	defer stop()
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	vectors := make([][]float64, len(texts))
	var wg sync.WaitGroup
	for i, text := range preprocess.Documents(texts) {
		if err := e.acquire(ctx); err != nil {
			break
		}
		wg.Go(func() {
			defer func() { <-e.slots }()
			requestCtx, done := context.WithTimeout(ctx, singleEmbedTimeout)
			defer done()
			vector, err := e.embed(requestCtx, text, "RETRIEVAL_DOCUMENT")
			if err != nil {
				cancel(fmt.Errorf("embed document %d: %w", i+1, err))
				return
			}
			vectors[i] = vector
		})
	}
	wg.Wait()
	if err := context.Cause(ctx); err != nil {
		return nil, err
	}
	return vectors, nil
}

func (e *vertexEmbedder) embed(ctx context.Context, text, task string) ([]float64, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if strings.TrimSpace(text) == "" {
		return nil, errors.New("empty Vertex embedding input after preprocessing")
	}
	resp, err := e.client.Models.EmbedContent(ctx, vertexModel, genai.Text(text), &genai.EmbedContentConfig{
		TaskType:             task,
		OutputDimensionality: genai.Ptr(int32(defaultEmbeddingDimensions)),
		HTTPOptions: &genai.HTTPOptions{
			// The SDK omits a false AutoTruncate field on the wire.
			ExtraBody:    map[string]any{"embedContentConfig": map[string]any{"autoTruncate": false}},
			RetryOptions: &genai.HTTPRetryOptions{Attempts: genai.Ptr(int32(3))},
		},
	})
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		// SDK errors may contain request text or the raw response.
		var apiErr genai.APIError
		if errors.As(err, &apiErr) {
			return nil, fmt.Errorf("Vertex embedding request failed (HTTP %d)", apiErr.Code)
		}
		return nil, errors.New("Vertex embedding request failed")
	}
	if resp == nil || len(resp.Embeddings) != 1 || resp.Embeddings[0] == nil {
		return nil, errors.New("expected exactly one Vertex embedding")
	}
	item := resp.Embeddings[0]
	if resp.Truncated || (item.Statistics != nil && item.Statistics.Truncated) {
		return nil, errors.New("Vertex embedding input was truncated")
	}
	if len(item.Values) != defaultEmbeddingDimensions {
		return nil, fmt.Errorf("expected %d Vertex embedding dimensions, received %d", defaultEmbeddingDimensions, len(item.Values))
	}
	vector := make([]float64, len(item.Values))
	nonzero := false
	for i, v := range item.Values {
		vector[i] = float64(v)
		if math.IsNaN(vector[i]) || math.IsInf(vector[i], 0) {
			return nil, errors.New("non-finite Vertex embedding value")
		}
		nonzero = nonzero || v != 0
	}
	if !nonzero {
		return nil, errors.New("zero Vertex embedding cannot be used for cosine search")
	}
	return vector, nil
}
