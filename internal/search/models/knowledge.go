package models

// PolicyChunkInput represents a pre-chunked policy to persist under a document.
type PolicyChunkInput struct {
	ChunkIndex *int
	Content    string
	Metadata   map[string]any
}

// PolicyChunkRecord represents a tokenized and embedded policy chunk ready for persistence.
type PolicyChunkRecord struct {
	ChunkIndex int
	Content    string
	Embedding  []float64
	Metadata   map[string]any
}

// AddPolicyParams holds the document and its policy chunks to store.
type AddPolicyParams struct {
	DocumentCode     string
	DocumentMetadata map[string]any
	Policies         []PolicyChunkInput
}

// SearchOptions configures optional filters and result count for policy search.
type SearchOptions struct {
	TopK         int
	DocumentCode string
	DocumentID   *int64
}

// PolicySearchResult contains a matched policy chunk along with its parent document.
type PolicySearchResult struct {
	DocumentID       int64
	DocumentCode     string
	DocumentMetadata map[string]any
	ChunkID          int64
	ChunkIndex       int
	Content          string
	Metadata         map[string]any
	Distance         float64
	RRFScore         float64
	KeywordScore     float64 `json:"keyword_score,omitempty"`
}
