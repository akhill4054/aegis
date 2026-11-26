package audit

import (
	"context"
	"encoding/json"
	"fmt"
	"unicode/utf8"

	"github.com/google/uuid"

	"aegis/internal/domain/models"
	"aegis/internal/domain/repository"
)

const MaxFeedbackCommentLength = 1000

var (
	ErrNotFound     = repository.ErrNotFound
	ErrInvalidState = repository.ErrInvalidState

	validDecisions = map[string]struct{}{
		"APPROVED": {},
		"REJECTED": {},
	}
	validFeedback = map[string]struct{}{
		"UP":   {},
		"DOWN": {},
	}
	validReasonCodes = map[string]struct{}{
		"INACCURATE": {},
		"INCOMPLETE": {},
		"IRRELEVANT": {},
		"UNHELPFUL":  {},
		"UNSAFE":     {},
		"OTHER":      {},
	}
)

type (
	StartParams    = models.StartParams
	CompleteParams = models.CompleteParams
	FailParams     = models.FailParams
	FeedbackParams = models.FeedbackParams
)

// Repository defines the persistence operations required by Service.
type Repository interface {
	StartInteraction(ctx context.Context, id uuid.UUID, p models.StartParams) error
	CompleteInteraction(ctx context.Context, id uuid.UUID, p models.CompleteParams, latenciesJSON []byte) error
	FailInteraction(ctx context.Context, id uuid.UUID, p models.FailParams, latenciesJSON []byte) error
	SubmitFeedback(ctx context.Context, id uuid.UUID, p models.FeedbackParams) error
}

// Service validates and records interaction audit lifecycle events and user feedback.
type Service struct {
	repo Repository
}

// NewService creates an audit Service backed by repo.
func NewService(repo Repository) *Service {
	return &Service{repo: repo}
}

func normalizeInteractionID(raw string) (uuid.UUID, error) {
	id, err := uuid.Parse(raw)
	if err != nil {
		return uuid.Nil, fmt.Errorf("invalid interaction_id %q: %w", raw, err)
	}
	return id, nil
}

func validateStageLatencies(latencies map[string]int64) ([]byte, error) {
	if latencies == nil {
		return nil, nil
	}
	for stage, value := range latencies {
		if value < 0 {
			return nil, fmt.Errorf("invalid latency for stage %q: must be non-negative", stage)
		}
	}
	encoded, err := json.Marshal(latencies)
	if err != nil {
		return nil, fmt.Errorf("marshal stage_latencies_ms: %w", err)
	}
	return encoded, nil
}

func validateCompletionFields(validatorDecision *string, retryCount int, latencyMS *int64) error {
	if validatorDecision != nil {
		if _, ok := validDecisions[*validatorDecision]; !ok {
			return fmt.Errorf("invalid validator decision %q", *validatorDecision)
		}
	}
	if retryCount != 0 && retryCount != 1 {
		return fmt.Errorf("retry_count must be 0 or 1")
	}
	if latencyMS != nil && *latencyMS < 0 {
		return fmt.Errorf("latency_ms cannot be negative")
	}
	return nil
}

// StartInteraction validates and records an audit_logs row in the STARTED state.
func (s *Service) StartInteraction(ctx context.Context, p StartParams) error {
	id, err := normalizeInteractionID(p.InteractionID)
	if err != nil {
		return err
	}
	return s.repo.StartInteraction(ctx, id, p)
}

// CompleteInteraction validates fields and transitions a STARTED audit record to SUCCEEDED.
func (s *Service) CompleteInteraction(ctx context.Context, p CompleteParams) error {
	if p.SanitizedPrompt == "" {
		return fmt.Errorf("missing sanitized prompt; refusing to complete audit record")
	}
	if err := validateCompletionFields(&p.ValidatorDecision, p.RetryCount, &p.LatencyMS); err != nil {
		return err
	}
	id, err := normalizeInteractionID(p.InteractionID)
	if err != nil {
		return err
	}
	latenciesJSON, err := validateStageLatencies(p.StageLatenciesMS)
	if err != nil {
		return err
	}
	return s.repo.CompleteInteraction(ctx, id, p, latenciesJSON)
}

// FailInteraction validates fields and transitions a STARTED audit record to FAILED.
func (s *Service) FailInteraction(ctx context.Context, p FailParams) error {
	if err := validateCompletionFields(p.ValidatorDecision, p.RetryCount, p.LatencyMS); err != nil {
		return err
	}
	id, err := normalizeInteractionID(p.InteractionID)
	if err != nil {
		return err
	}
	latenciesJSON, err := validateStageLatencies(p.StageLatenciesMS)
	if err != nil {
		return err
	}
	return s.repo.FailInteraction(ctx, id, p, latenciesJSON)
}

// SubmitFeedback validates and upserts a single feedback record for an interaction.
func (s *Service) SubmitFeedback(ctx context.Context, p FeedbackParams) error {
	if _, ok := validFeedback[p.Feedback]; !ok {
		return fmt.Errorf("invalid feedback value %q", p.Feedback)
	}
	if p.ReasonCode != nil {
		if _, ok := validReasonCodes[*p.ReasonCode]; !ok {
			return fmt.Errorf("invalid feedback reason code %q", *p.ReasonCode)
		}
	}
	if p.Comment != nil && utf8.RuneCountInString(*p.Comment) > MaxFeedbackCommentLength {
		return fmt.Errorf("feedback comment exceeds maximum length")
	}
	id, err := normalizeInteractionID(p.InteractionID)
	if err != nil {
		return err
	}
	return s.repo.SubmitFeedback(ctx, id, p)
}
