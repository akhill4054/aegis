package embeddings

import "testing"

func TestOllamaEmbeddingInfo(t *testing.T) {
	embedder, err := NewEmbedder("http://localhost:11434", "local-model:v2", 768)
	if err != nil {
		t.Fatal(err)
	}
	provider, model := embedder.EmbeddingInfo()
	if provider != "ollama" || model != "local-model:v2" {
		t.Fatalf("unexpected embedding info: %q, %q", provider, model)
	}
}

func TestVertexEmbeddingInfo(t *testing.T) {
	// Reading metadata needs no client or credentials.
	provider, model := (&vertexEmbedder{}).EmbeddingInfo()
	if provider != "vertex_ai" || model != "gemini-embedding-001" {
		t.Fatalf("unexpected embedding info: %q, %q", provider, model)
	}
}
