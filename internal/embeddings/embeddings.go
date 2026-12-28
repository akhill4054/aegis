package embeddings

import (
	"time"

	"aegis/internal/embeddings/preprocess"
)

const (
	defaultEmbeddingDimensions = 768
	singleEmbedTimeout         = 60 * time.Second
	batchEmbedTimeout          = 120 * time.Second
)

// Keep the original entry points for callers using the embeddings package.
func PreprocessDocument(text string) string       { return preprocess.Document(text) }
func PreprocessDocuments(texts []string) []string { return preprocess.Documents(texts) }
func PreprocessQuery(query string) string         { return preprocess.Query(query) }
func NormalizeNumbers(text string) string         { return preprocess.NormalizeNumbers(text) }
