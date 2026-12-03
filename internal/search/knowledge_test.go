package search

import (
	"context"
	"reflect"
	"testing"

	"aegis/internal/search/models"
)

type fakePII struct{}

func (fakePII) Tokenize(_ context.Context, text, _ string) (string, error) {
	return "TOK:" + text, nil
}

type fakeEmbedder struct {
	queryVec []float64
	docVecs  [][]float64
}

func (f fakeEmbedder) EmbedText(_ context.Context, _ string) ([]float64, error) {
	return f.queryVec, nil
}

func (f fakeEmbedder) EmbedDocuments(_ context.Context, texts []string) ([][]float64, error) {
	if f.docVecs != nil {
		return f.docVecs, nil
	}
	out := make([][]float64, len(texts))
	for i := range texts {
		out[i] = []float64{float64(i + 1), 0}
	}
	return out, nil
}

type fakeKnowledgeRepo struct {
	gotDocCode  string
	gotChunks   []models.PolicyChunkRecord
	gotTopK     int
	gotMaxDist  float64
	returnDocID int64
}

func (f *fakeKnowledgeRepo) ReplaceDocumentPolicies(_ context.Context, docCode string, _ map[string]any, chunks []models.PolicyChunkRecord) (int64, error) {
	f.gotDocCode = docCode
	f.gotChunks = chunks
	return f.returnDocID, nil
}

func (f *fakeKnowledgeRepo) SearchPolicyChunks(_ context.Context, _ string, _ []float64, maxDistance float64, opts models.SearchOptions) ([]models.PolicySearchResult, error) {
	f.gotTopK = opts.TopK
	f.gotMaxDist = maxDistance
	return []models.PolicySearchResult{{Content: "match"}}, nil
}

func TestKnowledgeService_AddPolicy(t *testing.T) {
	repo := &fakeKnowledgeRepo{returnDocID: 42}
	svc := NewKnowledgeService(repo, fakePII{}, fakeEmbedder{}, 0)

	customIdx := 5
	docID, err := svc.AddPolicy(context.Background(), models.AddPolicyParams{
		DocumentCode: "  DOC-1  ",
		Policies: []models.PolicyChunkInput{
			{Content: "first"},
			{Content: "second", ChunkIndex: &customIdx},
		},
	})
	if err != nil {
		t.Fatalf("AddPolicy: %v", err)
	}
	if docID != 42 || repo.gotDocCode != "DOC-1" {
		t.Fatalf("got docID=%d docCode=%q, want 42 and DOC-1", docID, repo.gotDocCode)
	}
	if repo.gotChunks[0].Content != "TOK:first" || repo.gotChunks[0].ChunkIndex != 0 {
		t.Fatalf("unexpected chunk 0: %+v", repo.gotChunks[0])
	}
	if repo.gotChunks[1].Content != "TOK:second" || repo.gotChunks[1].ChunkIndex != 5 {
		t.Fatalf("unexpected chunk 1: %+v", repo.gotChunks[1])
	}
}

func TestKnowledgeService_AddPolicy_Validation(t *testing.T) {
	svc := NewKnowledgeService(&fakeKnowledgeRepo{}, fakePII{}, fakeEmbedder{}, 0.4)
	neg := -1

	if _, err := svc.AddPolicy(context.Background(), models.AddPolicyParams{DocumentCode: "  "}); err == nil {
		t.Fatal("expected error for blank document code")
	}
	if _, err := svc.AddPolicy(context.Background(), models.AddPolicyParams{DocumentCode: "DOC"}); err == nil {
		t.Fatal("expected error for empty policies")
	}
	if _, err := svc.AddPolicy(context.Background(), models.AddPolicyParams{
		DocumentCode: "DOC",
		Policies:     []models.PolicyChunkInput{{Content: "  "}},
	}); err == nil {
		t.Fatal("expected error for empty chunk content")
	}
	if _, err := svc.AddPolicy(context.Background(), models.AddPolicyParams{
		DocumentCode: "DOC",
		Policies:     []models.PolicyChunkInput{{Content: "ok", ChunkIndex: &neg}},
	}); err == nil {
		t.Fatal("expected error for negative chunk index")
	}

	mismatchSvc := NewKnowledgeService(&fakeKnowledgeRepo{}, fakePII{}, fakeEmbedder{docVecs: [][]float64{}}, 0.4)
	if _, err := mismatchSvc.AddPolicy(context.Background(), models.AddPolicyParams{
		DocumentCode: "DOC",
		Policies:     []models.PolicyChunkInput{{Content: "ok"}},
	}); err == nil {
		t.Fatal("expected error for embedding count mismatch")
	}
}

func TestKnowledgeService_SearchPolicies_Defaults(t *testing.T) {
	repo := &fakeKnowledgeRepo{}
	svc := NewKnowledgeService(repo, fakePII{}, fakeEmbedder{queryVec: []float64{0.1, 0.2}}, 0)

	results, err := svc.SearchPolicies(context.Background(), "kyc", models.SearchOptions{})
	if err != nil {
		t.Fatalf("SearchPolicies: %v", err)
	}
	if repo.gotTopK != defaultTopK || repo.gotMaxDist != defaultMaxDistance {
		t.Fatalf("got topK=%d maxDist=%v, want %d and %v", repo.gotTopK, repo.gotMaxDist, defaultTopK, defaultMaxDistance)
	}
	if !reflect.DeepEqual(results, []models.PolicySearchResult{{Content: "match"}}) {
		t.Fatalf("unexpected results: %+v", results)
	}
}
