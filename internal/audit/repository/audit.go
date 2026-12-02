package repository

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"aegis/internal/audit/models"
)

var (
	ErrNotFound     = errors.New("interaction not found")
	ErrInvalidState = errors.New("audit record not found in STARTED state")
)

// AuditRepository persists interaction audit records and user feedback in PostgreSQL.
type AuditRepository struct {
	storeRaw bool
	pool     *pgxpool.Pool
}

// NewAuditRepository creates an AuditRepository backed by pool.
func NewAuditRepository(pool *pgxpool.Pool, storeRaw bool) *AuditRepository {
	return &AuditRepository{pool: pool, storeRaw: storeRaw}
}

func (r *AuditRepository) raw(value *string) *string {
	if !r.storeRaw {
		return nil
	}
	return value
}

// StartInteraction inserts an audit_logs row in the STARTED state.
func (r *AuditRepository) StartInteraction(ctx context.Context, id uuid.UUID, p models.StartParams) error {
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
	_, err := r.pool.Exec(ctx, query, id, p.SessionID, p.UserRef, r.raw(p.RawPrompt))
	return err
}

// CompleteInteraction transitions a STARTED audit_logs row to SUCCEEDED.
func (r *AuditRepository) CompleteInteraction(ctx context.Context, id uuid.UUID, p models.CompleteParams, latenciesJSON []byte) error {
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
	tag, err := r.pool.Exec(
		ctx,
		query,
		p.SessionID,
		p.SanitizedPrompt,
		p.SanitizedResponse,
		r.raw(p.RawResponse),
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
func (r *AuditRepository) FailInteraction(ctx context.Context, id uuid.UUID, p models.FailParams, latenciesJSON []byte) error {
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
	tag, err := r.pool.Exec(
		ctx,
		query,
		p.SessionID,
		p.SanitizedPrompt,
		p.SanitizedResponse,
		r.raw(p.RawResponse),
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
func (r *AuditRepository) SubmitFeedback(ctx context.Context, id uuid.UUID, p models.FeedbackParams) error {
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
	tag, err := r.pool.Exec(ctx, query, p.Feedback, p.ReasonCode, p.Comment, id, p.UserRef)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}
