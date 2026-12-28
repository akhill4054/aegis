package embeddings

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"strings"

	"aegis/internal/config"
	"aegis/internal/embeddings/preprocess"
)

// Embedder generates vector embeddings using an Ollama /api/embed endpoint.
type Embedder struct {
	baseURL    string
	model      string
	dimensions int
	client     *http.Client
}

func (e *Embedder) EmbeddingInfo() (provider, model string) {
	return config.ProviderOllama, e.model
}

func newOllamaEmbedder(cfg config.Config) (*Embedder, error) {
	origin := cfg.OllamaEmbeddingBaseURL
	if origin == "" {
		origin = cfg.OllamaBaseURL
	}
	return NewEmbedder(origin, cfg.EmbeddingModel, cfg.EmbeddingDimensions)
}

// NewEmbedder creates an Embedder configured with the given Ollama base URL, model, and vector dimensions.
func NewEmbedder(baseURL, model string, dimensions int) (*Embedder, error) {
	base := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if base == "" {
		return nil, fmt.Errorf("OLLAMA_BASE_URL is required")
	}
	model = strings.TrimSpace(model)
	if model == "" {
		return nil, fmt.Errorf("EMBEDDING_MODEL is required")
	}
	if dimensions <= 0 {
		dimensions = defaultEmbeddingDimensions
	}

	return &Embedder{
		baseURL:    base,
		model:      model,
		dimensions: dimensions,
		client:     &http.Client{},
	}, nil
}

type embedRequest struct {
	Model string `json:"model"`
	Input any    `json:"input"`
}

type embedResponse struct {
	Embeddings [][]float64 `json:"embeddings"`
}

// EmbedText returns the embedding vector for a single query text input.
// The input is normalized compatibly with document preprocessing before embedding.
func (e *Embedder) EmbedText(ctx context.Context, text string) ([]float64, error) {
	reqCtx, cancel := context.WithTimeout(ctx, singleEmbedTimeout)
	defer cancel()

	slog.Debug("EmbedText (raw)", "text", text)

	processed := preprocess.Query(text)
	slog.Debug("EmbedText (processed)", "text", processed)

	embeddings, err := e.embed(reqCtx, processed)
	if err != nil {
		return nil, err
	}
	if len(embeddings) == 0 {
		return nil, fmt.Errorf("embedding response contained no vectors")
	}
	if len(embeddings[0]) != e.dimensions {
		return nil, fmt.Errorf("expected %d dimensions, received %d", e.dimensions, len(embeddings[0]))
	}
	return embeddings[0], nil
}

// EmbedDocuments returns embedding vectors for a batch of documents.
// Documents are preprocessed into a new slice so caller-owned originals remain unchanged.
func (e *Embedder) EmbedDocuments(ctx context.Context, texts []string) ([][]float64, error) {
	if len(texts) == 0 {
		return nil, nil
	}

	reqCtx, cancel := context.WithTimeout(ctx, batchEmbedTimeout)
	defer cancel()

	processed := preprocess.Documents(texts)

	embeddings, err := e.embed(reqCtx, processed)
	if err != nil {
		return nil, err
	}
	if len(embeddings) != len(texts) {
		return nil, fmt.Errorf("embedding count doesn't match input count")
	}
	for _, item := range embeddings {
		if len(item) != e.dimensions {
			return nil, fmt.Errorf("unexpected embedding dimensions: expected %d, received %d", e.dimensions, len(item))
		}
	}
	return embeddings, nil
}

func (e *Embedder) embed(ctx context.Context, input any) ([][]float64, error) {
	body, err := json.Marshal(embedRequest{
		Model: e.model,
		Input: input,
	})
	if err != nil {
		return nil, fmt.Errorf("marshal embed request: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, e.baseURL+"/api/embed", bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("build embed request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := e.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("request embeddings: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("embed request failed with status %d", resp.StatusCode)
	}

	var parsed embedResponse
	if err := json.NewDecoder(resp.Body).Decode(&parsed); err != nil {
		return nil, fmt.Errorf("decode embed response: %w", err)
	}
	return parsed.Embeddings, nil
}
