package audit

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

const MaxFeedbackCommentLength = 1000

var (
	ErrNotFound     = errors.New("interaction not found")
	ErrInvalidState = errors.New("audit record not found in STARTED state")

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

// StartParams holds fields recorded when an interaction begins.
type StartParams struct {
	InteractionID string
	SessionID     *string
	UserRef       *string
	RawPrompt     *string
}

// CompleteParams holds fields recorded when an interaction succeeds.
type CompleteParams struct {
	InteractionID     string
	SessionID         *string
	SanitizedPrompt   string
	SanitizedResponse string
	RawResponse       *string
	ValidatorDecision string
	RetryCount        int
	LatencyMS         int64
	StageLatenciesMS  map[string]int64
}

// FailParams holds fields recorded when an interaction fails.
type FailParams struct {
	InteractionID     string
	SessionID         *string
	SanitizedPrompt   *string
	SanitizedResponse *string
	RawResponse       *string
	ValidatorDecision *string
	RetryCount        int
	LatencyMS         *int64
	StageLatenciesMS  map[string]int64
	ErrorStage        *string
	ErrorCode         *string
	ErrorType         *string
	ErrorMessage      *string
}

// FeedbackParams holds fields for submitting user feedback on an interaction.
type FeedbackParams struct {
	InteractionID string
	UserRef       string
	Feedback      string
	ReasonCode    *string
	Comment       *string
}

// Service persists interaction audit records and user feedback in PostgreSQL.
type Service struct {
	pool *pgxpool.Pool
}

// NewService creates an audit Service backed by pool.
func NewService(pool *pgxpool.Pool) *Service {
	return &Service{pool: pool}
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

// StartInteraction inserts an audit_logs row in the STARTED state.
func (s *Service) StartInteraction(ctx context.Context, p StartParams) error {
	id, err := normalizeInteractionID(p.InteractionID)
	if err != nil {
		return err
	}

	const query = `
		INSERT INTO audit_logs (
			interaction_id,
			session_id,
			user_ref,
			execution_status,
			raw_prompt,
			started_at,
			created_at,
			updated_at
		)
		VALUES ($1, $2, $3, 'STARTED', $4, NOW(), NOW(), NOW())
	`
	_, err = s.pool.Exec(ctx, query, id, p.SessionID, p.UserRef, p.RawPrompt)
	return err
}

// CompleteInteraction transitions a STARTED audit_logs row to SUCCEEDED.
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

	const query = `
		UPDATE audit_logs
		SET
			session_id = COALESCE($1, session_id),
			execution_status = 'SUCCEEDED',
			sanitized_prompt = $2,
			sanitized_response = $3,
			raw_response = $4,
			validator_decision = $5,
			retry_count = $6,
			latency_ms = $7,
			stage_latencies_ms = $8,
			completed_at = NOW(),
			updated_at = NOW()
		WHERE interaction_id = $9
		  AND execution_status = 'STARTED'
	`
	tag, err := s.pool.Exec(
		ctx,
		query,
		p.SessionID,
		p.SanitizedPrompt,
		p.SanitizedResponse,
		p.RawResponse,
		p.ValidatorDecision,
		p.RetryCount,
		p.LatencyMS,
		latenciesJSON,
		id,
	)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("cannot complete audit record %s: %w", id, ErrInvalidState)
	}
	return nil
}

// FailInteraction transitions a STARTED audit_logs row to FAILED.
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

	const query = `
		UPDATE audit_logs
		SET
			session_id = COALESCE($1, session_id),
			execution_status = 'FAILED',
			sanitized_prompt = COALESCE($2, sanitized_prompt),
			sanitized_response = COALESCE($3, sanitized_response),
			raw_response = COALESCE($4, raw_response),
			validator_decision = COALESCE($5, validator_decision),
			retry_count = $6,
			latency_ms = $7,
			stage_latencies_ms = $8,
			error_stage = $9,
			error_code = $10,
			error_type = $11,
			error_message = $12,
			completed_at = NOW(),
			updated_at = NOW()
		WHERE interaction_id = $13
		  AND execution_status = 'STARTED'
	`
	tag, err := s.pool.Exec(
		ctx,
		query,
		p.SessionID,
		p.SanitizedPrompt,
		p.SanitizedResponse,
		p.RawResponse,
		p.ValidatorDecision,
		p.RetryCount,
		p.LatencyMS,
		latenciesJSON,
		p.ErrorStage,
		p.ErrorCode,
		p.ErrorType,
		p.ErrorMessage,
		id,
	)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("cannot fail audit record %s: %w", id, ErrInvalidState)
	}
	return nil
}

// SubmitFeedback upserts a single feedback record for an interaction owned by user_ref.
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

	const query = `
		INSERT INTO interaction_feedback (
			interaction_id,
			user_ref,
			feedback,
			reason_code,
			comment,
			created_at,
			updated_at
		)
		SELECT
			a.interaction_id,
			a.user_ref,
			$1,
			$2,
			$3,
			NOW(),
			NOW()
		FROM audit_logs AS a
		WHERE a.interaction_id = $4
		  AND a.user_ref = $5
		ON CONFLICT (interaction_id) DO UPDATE SET
			feedback = EXCLUDED.feedback,
			reason_code = EXCLUDED.reason_code,
			comment = EXCLUDED.comment,
			updated_at = NOW()
		WHERE interaction_feedback.user_ref = EXCLUDED.user_ref
	`
	tag, err := s.pool.Exec(ctx, query, p.Feedback, p.ReasonCode, p.Comment, id, p.UserRef)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}
