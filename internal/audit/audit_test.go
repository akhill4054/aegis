package audit

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/google/uuid"

	"aegis/internal/audit/models"
)

type fakeAuditRepo struct {
	started   bool
	completed bool
	failed    bool
	feedback  bool
	lastID    uuid.UUID
	latencies []byte
}

func (f *fakeAuditRepo) StartInteraction(_ context.Context, id uuid.UUID, _ models.StartParams) error {
	f.started = true
	f.lastID = id
	return nil
}

func (f *fakeAuditRepo) CompleteInteraction(_ context.Context, id uuid.UUID, _ models.CompleteParams, lat []byte) error {
	f.completed = true
	f.lastID = id
	f.latencies = lat
	return nil
}

func (f *fakeAuditRepo) FailInteraction(_ context.Context, id uuid.UUID, _ models.FailParams, lat []byte) error {
	f.failed = true
	f.lastID = id
	f.latencies = lat
	return nil
}

func (f *fakeAuditRepo) SubmitFeedback(_ context.Context, id uuid.UUID, _ models.FeedbackParams) error {
	f.feedback = true
	f.lastID = id
	return nil
}

func TestService_StartAndCompleteInteraction(t *testing.T) {
	repo := &fakeAuditRepo{}
	svc := NewService(repo)
	id := uuid.NewString()

	if err := svc.StartInteraction(context.Background(), StartParams{InteractionID: id}); err != nil {
		t.Fatalf("StartInteraction: %v", err)
	}
	if !repo.started || repo.lastID.String() != id {
		t.Fatalf("unexpected repo state after start: %+v", repo)
	}

	err := svc.CompleteInteraction(context.Background(), CompleteParams{
		InteractionID:     id,
		SanitizedPrompt:   "sanitized",
		ValidatorDecision: "APPROVED",
		RetryCount:        1,
		LatencyMS:         42,
		StageLatenciesMS:  map[string]int64{"searching": 10},
	})
	if err != nil {
		t.Fatalf("CompleteInteraction: %v", err)
	}
	if !repo.completed {
		t.Fatal("expected repo.CompleteInteraction to be called")
	}
	var lat map[string]int64
	if err := json.Unmarshal(repo.latencies, &lat); err != nil || lat["searching"] != 10 {
		t.Fatalf("unexpected latencies JSON: %s (err=%v)", repo.latencies, err)
	}
}

func TestService_ValidationErrors(t *testing.T) {
	svc := NewService(&fakeAuditRepo{})
	validID := uuid.NewString()

	if err := svc.StartInteraction(context.Background(), StartParams{InteractionID: "bad-id"}); err == nil {
		t.Fatal("expected error for invalid UUID")
	}
	if err := svc.CompleteInteraction(context.Background(), CompleteParams{InteractionID: validID, ValidatorDecision: "APPROVED"}); err == nil {
		t.Fatal("expected error for empty sanitized prompt")
	}
	if err := svc.CompleteInteraction(context.Background(), CompleteParams{InteractionID: validID, SanitizedPrompt: "x", ValidatorDecision: "MAYBE"}); err == nil {
		t.Fatal("expected error for invalid decision")
	}
	if err := svc.CompleteInteraction(context.Background(), CompleteParams{InteractionID: validID, SanitizedPrompt: "x", ValidatorDecision: "APPROVED", RetryCount: 2}); err == nil {
		t.Fatal("expected error for retry count > 1")
	}
	negLatency := int64(-1)
	if err := svc.FailInteraction(context.Background(), FailParams{InteractionID: validID, LatencyMS: &negLatency}); err == nil {
		t.Fatal("expected error for negative latency")
	}
	if err := svc.FailInteraction(context.Background(), FailParams{InteractionID: validID, StageLatenciesMS: map[string]int64{"s": -5}}); err == nil {
		t.Fatal("expected error for negative stage latency")
	}
}

func TestService_SubmitFeedback(t *testing.T) {
	repo := &fakeAuditRepo{}
	svc := NewService(repo)
	id := uuid.NewString()
	reason := "INCOMPLETE"
	tooLong := strings.Repeat("a", MaxFeedbackCommentLength+1)

	if err := svc.SubmitFeedback(context.Background(), FeedbackParams{InteractionID: id, Feedback: "INVALID"}); err == nil {
		t.Fatal("expected error for invalid feedback")
	}
	if err := svc.SubmitFeedback(context.Background(), FeedbackParams{InteractionID: id, Feedback: "DOWN", ReasonCode: newStr("BAD")}); err == nil {
		t.Fatal("expected error for invalid reason code")
	}
	if err := svc.SubmitFeedback(context.Background(), FeedbackParams{InteractionID: id, Feedback: "DOWN", Comment: &tooLong}); err == nil {
		t.Fatal("expected error for comment exceeding max length")
	}
	if err := svc.SubmitFeedback(context.Background(), FeedbackParams{InteractionID: id, Feedback: "DOWN", ReasonCode: &reason}); err != nil {
		t.Fatalf("SubmitFeedback: %v", err)
	}
	if !repo.feedback {
		t.Fatal("expected repo.SubmitFeedback to be called")
	}
}

func newStr(s string) *string { return &s }
