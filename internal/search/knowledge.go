package search

import (
	"context"
	"fmt"
	"log/slog"
	"maps"
	"strings"

	"aegis/internal/search/models"
)

const (
	defaultTopK        = 3
	defaultMaxDistance = 0.50
)

// PIIProtector tokenizes sensitive values before policy content is embedded and stored.
type PIIProtector interface {
	Tokenize(ctx context.Context, text, interactionID string) (string, error)
}

// TextEmbedder generates vector embeddings for queries and policy chunks.
type TextEmbedder interface {
	EmbeddingInfo() (provider, model string)
	EmbedText(ctx context.Context, text string) ([]float64, error)
	EmbedDocuments(ctx context.Context, texts []string) ([][]float64, error)
}

// KnowledgeRepository defines the persistence operations required by KnowledgeService.
type KnowledgeRepository interface {
	ReplaceDocumentPolicies(
		ctx context.Context,
		documentCode string,
		documentMetadata map[string]any,
		chunks []models.PolicyChunkRecord,
	) (int64, error)
	SearchPolicyChunks(
		ctx context.Context,
		query string,
		queryEmbedding []float64,
		maxDistance float64,
		opts models.SearchOptions,
	) ([]models.PolicySearchResult, error)
}

// KnowledgeService manages document-scoped policy chunking workflows and semantic retrieval.
type KnowledgeService struct {
	repo        KnowledgeRepository
	pii         PIIProtector
	embedder    TextEmbedder
	maxDistance float64
}

// NewKnowledgeService creates a KnowledgeService with loosely coupled dependencies.
func NewKnowledgeService(
	repo KnowledgeRepository,
	pii PIIProtector,
	embedder TextEmbedder,
	maxDistance float64,
) *KnowledgeService {
	if maxDistance <= 0 {
		maxDistance = defaultMaxDistance
	}
	return &KnowledgeService{
		repo:        repo,
		pii:         pii,
		embedder:    embedder,
		maxDistance: maxDistance,
	}
}

// AddPolicy validates, tokenizes, embeds, and replaces all policy chunks for a document.
// It returns the document ID.
func (s *KnowledgeService) AddPolicy(ctx context.Context, p models.AddPolicyParams) (int64, error) {
	documentCode := strings.TrimSpace(p.DocumentCode)
	if documentCode == "" {
		return 0, fmt.Errorf("document_code is required")
	}
	if len(p.Policies) == 0 {
		return 0, fmt.Errorf("policies cannot be empty")
	}

	slog.Info("Starting AddPolicy", "document_code", documentCode, "chunk_count", len(p.Policies))

	sanitizedContents := make([]string, len(p.Policies))
	chunkIndices := make([]int, len(p.Policies))

	for i, chunk := range p.Policies {
		if strings.TrimSpace(chunk.Content) == "" {
			return 0, fmt.Errorf("policy chunk at index %d has empty content", i)
		}

		sanitized, err := s.pii.Tokenize(ctx, chunk.Content, "")
		if err != nil {
			return 0, fmt.Errorf("tokenize policy chunk %d: %w", i, err)
		}
		sanitizedContents[i] = sanitized

		idx := i
		if chunk.ChunkIndex != nil {
			idx = *chunk.ChunkIndex
		}
		if idx < 0 {
			return 0, fmt.Errorf("policy chunk at index %d has negative chunk_index %d", i, idx)
		}
		chunkIndices[i] = idx
	}
	slog.Info("Tokenized policy chunks", "document_code", documentCode, "chunk_count", len(sanitizedContents))

	// Generate all embeddings before opening the DB transaction.
	embeddings, err := s.embedder.EmbedDocuments(ctx, sanitizedContents)
	if err != nil {
		return 0, fmt.Errorf("embed policy chunks: %w", err)
	}
	if len(embeddings) != len(sanitizedContents) {
		return 0, fmt.Errorf("embedding count %d does not match chunk count %d", len(embeddings), len(sanitizedContents))
	}
	slog.Info("Generated policy chunk embeddings", "document_code", documentCode, "embedding_count", len(embeddings))

	provider, model := s.embedder.EmbeddingInfo()
	records := make([]models.PolicyChunkRecord, len(sanitizedContents))
	for i := range sanitizedContents {
		metadata := make(map[string]any, len(p.Policies[i].Metadata)+3)
		maps.Copy(metadata, p.Policies[i].Metadata)
		metadata["embedding_provider"] = provider
		metadata["embedding_model"] = model
		metadata["embedding_dimensions"] = len(embeddings[i])

		records[i] = models.PolicyChunkRecord{
			ChunkIndex: chunkIndices[i],
			Content:    sanitizedContents[i],
			Embedding:  embeddings[i],
			Metadata:   metadata,
		}
	}

	documentID, err := s.repo.ReplaceDocumentPolicies(ctx, documentCode, p.DocumentMetadata, records)
	if err != nil {
		return 0, err
	}
	slog.Info("Completed AddPolicy", "document_code", documentCode, "document_id", documentID, "chunk_count", len(records))

	return documentID, nil
}

// SearchPolicies finds policy chunks semantically similar to query and returns
// each matched chunk together with its related document record.
func (s *KnowledgeService) SearchPolicies(ctx context.Context, query string, opts models.SearchOptions) ([]models.PolicySearchResult, error) {
	queryEmbedding, err := s.embedder.EmbedText(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("embed query: %w", err)
	}

	if opts.TopK <= 0 {
		opts.TopK = defaultTopK
	}

	return s.repo.SearchPolicyChunks(ctx, query, queryEmbedding, s.maxDistance, opts)
}
