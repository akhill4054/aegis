package chat

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"
	"google.golang.org/adk/v2/agent"
	"google.golang.org/adk/v2/runner"
	"google.golang.org/adk/v2/session"
	"google.golang.org/genai"

	"aegis/internal/audit"
)

const AppName = "aegis"

var (
	ErrSessionNotFound         = errors.New("session not found")
	ErrProtectionUnavailable   = errors.New("protection service unavailable")
	ErrResponseProtectionError = errors.New("response protection service unavailable")
	ErrNoFinalResponse         = errors.New("no final response generated")
	ErrMissingValidationMeta   = errors.New("missing validation metadata")
)

// PIIProtector defines the security boundary for tokenizing prompts and detokenizing responses.
type PIIProtector interface {
	Tokenize(ctx context.Context, text, interactionID string) (string, error)
	Detokenize(ctx context.Context, text, interactionID string) (string, error)
}

// AuditRecorder records interaction lifecycle events and user feedback.
type AuditRecorder interface {
	StartInteraction(ctx context.Context, params audit.StartParams) error
	CompleteInteraction(ctx context.Context, params audit.CompleteParams) error
	FailInteraction(ctx context.Context, params audit.FailParams) error
	SubmitFeedback(ctx context.Context, params audit.FeedbackParams) error
}

// ChatResult contains the finalized output of a chat turn.
type ChatResult struct {
	SessionID     string
	InteractionID string
	Response      string
}

// ChatStreamEvent represents a single event emitted during a streaming chat turn.
type ChatStreamEvent struct {
	Type          string
	SessionID     string
	InteractionID string
	Stage         string
	Response      string
	ErrorCode     string
	ErrorMessage  string
}

// ChatService coordinates PII protection, ADK runner execution, and audit recording.
type ChatService struct {
	rootAgent      agent.Agent
	sessionService session.Service
	runner         *runner.Runner
	pii            PIIProtector
	audit          AuditRecorder
}

// NewChatService creates a ChatService with loosely coupled dependencies.
func NewChatService(
	rootAgent agent.Agent,
	sessionService session.Service,
	pii PIIProtector,
	auditRecorder AuditRecorder,
) (*ChatService, error) {
	r, err := runner.New(runner.Config{
		AppName:        AppName,
		Agent:          rootAgent,
		SessionService: sessionService,
	})
	if err != nil {
		return nil, fmt.Errorf("create ADK runner: %w", err)
	}

	return &ChatService{
		rootAgent:      rootAgent,
		sessionService: sessionService,
		runner:         r,
		pii:            pii,
		audit:          auditRecorder,
	}, nil
}

// Chat runs a single non-streaming chat interaction through the compliance workflow.
func (s *ChatService) Chat(ctx context.Context, userID, requestedSessionID, rawMessage string) (ChatResult, error) {
	interactionID := uuid.NewString()
	startedAt := time.Now()

	if err := s.audit.StartInteraction(ctx, audit.StartParams{
		InteractionID: interactionID,
		UserRef:       strPtr(userID),
		RawPrompt:     strPtr(rawMessage),
	}); err != nil {
		slog.Error("Failed to start audit interaction", "mode", "chat", "interaction_id", interactionID, "error", err)
		return ChatResult{}, fmt.Errorf("start audit interaction: %w", err)
	}
	slog.Info("Chat interaction started", "mode", "chat", "interaction_id", interactionID, "has_session_id", requestedSessionID != "")

	stageLatencies := make(map[string]int64)
	var sessionID string
	var sanitizedMessage *string
	var tokenizedResponse *string
	var validatorDecision *string
	retryCount := 0
	currentStage := "tokenizing"

	fail := func(code, errType, message string) {
		latency := elapsedMS(startedAt)
		slog.Warn("Chat interaction failed",
			"mode", "chat",
			"interaction_id", interactionID,
			"session_id", sessionID,
			"stage", currentStage,
			"error_code", code,
			"error_type", errType,
			"latency_ms", latency,
		)
		var sid *string
		if sessionID != "" {
			sid = &sessionID
		}
		s.safeFailInteraction(ctx, audit.FailParams{
			InteractionID:     interactionID,
			SessionID:         sid,
			SanitizedPrompt:   sanitizedMessage,
			SanitizedResponse: tokenizedResponse,
			ValidatorDecision: validatorDecision,
			RetryCount:        retryCount,
			LatencyMS:         &latency,
			StageLatenciesMS:  stageLatencies,
			ErrorStage:        strPtr(currentStage),
			ErrorCode:         strPtr(code),
			ErrorType:         strPtr(errType),
			ErrorMessage:      strPtr(message),
		})
	}

	// Security boundary: tokenize before session operations or agent execution.
	stageStarted := time.Now()
	sanitized, err := s.pii.Tokenize(ctx, rawMessage, interactionID)
	if err != nil {
		slog.Error("[Chat API] PII tokenization failed", "interaction_id", interactionID, "error", err)
		fail("protection_unavailable", errorTypeName(err), "Service unavailable")
		return ChatResult{}, fmt.Errorf("%w: %v", ErrProtectionUnavailable, err)
	}
	sanitizedMessage = &sanitized
	stageLatencies["tokenizing"] = elapsedMS(stageStarted)

	currentStage = "session_resolution"
	stageStarted = time.Now()
	sessionID, err = s.resolveSession(ctx, userID, requestedSessionID)
	if err != nil {
		code := "processing_error"
		msg := "Unable to process request"
		if errors.Is(err, ErrSessionNotFound) {
			code = "session_not_found"
			msg = "Session not found"
		}
		fail(code, errorTypeName(err), msg)
		return ChatResult{}, err
	}
	stageLatencies["session_resolution"] = elapsedMS(stageStarted)

	currentStage = "workflow"
	stageStarted = time.Now()
	finalEvent, err := s.runWorkflow(ctx, userID, sessionID, interactionID, sanitized, nil)
	stageLatencies["workflow"] = elapsedMS(stageStarted)
	if err != nil {
		fail(classifyContextError(err), errorTypeName(err), errorMessageForFailure(err))
		return ChatResult{}, err
	}
	if finalEvent == nil || finalEvent.Content == nil {
		fail("no_final_response", "ErrNoFinalResponse", "No final response generated")
		return ChatResult{}, ErrNoFinalResponse
	}

	decision, retries, workflowLatencies := extractAuditMetadata(finalEvent)
	for k, v := range workflowLatencies {
		stageLatencies[k] = v
	}
	retryCount = retries
	if decision != "" {
		validatorDecision = &decision
	}

	rawTokenized := extractEventText(finalEvent)
	tokenizedResponse = &rawTokenized

	currentStage = "detokenizing"
	stageStarted = time.Now()
	response, err := s.pii.Detokenize(ctx, rawTokenized, interactionID)
	stageLatencies["detokenizing"] = elapsedMS(stageStarted)
	if err != nil {
		slog.Error("[Chat API] PII detokenization failed", "session_id", sessionID, "interaction_id", interactionID, "error", err)
		fail("response_protection_unavailable", errorTypeName(err), "Service unavailable")
		return ChatResult{}, fmt.Errorf("%w: %v", ErrResponseProtectionError, err)
	}

	if validatorDecision == nil {
		fail("missing_validation_metadata", "ErrMissingValidationMeta", "Missing validation metadata")
		return ChatResult{}, ErrMissingValidationMeta
	}

	currentStage = "audit"
	totalLatency := elapsedMS(startedAt)
	if err := s.audit.CompleteInteraction(ctx, audit.CompleteParams{
		InteractionID:     interactionID,
		SessionID:         &sessionID,
		SanitizedPrompt:   sanitized,
		SanitizedResponse: rawTokenized,
		RawResponse:       &response,
		ValidatorDecision: *validatorDecision,
		RetryCount:        retryCount,
		LatencyMS:         totalLatency,
		StageLatenciesMS:  stageLatencies,
	}); err != nil {
		fail("audit_error", errorTypeName(err), "Unable to record audit result")
		return ChatResult{}, fmt.Errorf("complete audit interaction: %w", err)
	}

	slog.Info("Chat interaction completed",
		"mode", "chat",
		"interaction_id", interactionID,
		"session_id", sessionID,
		"validator_decision", *validatorDecision,
		"retry_count", retryCount,
		"latency_ms", totalLatency,
		"stage_latencies_ms", stageLatencies,
	)

	return ChatResult{
		SessionID:     sessionID,
		InteractionID: interactionID,
		Response:      response,
	}, nil
}

// StreamChat runs a streaming chat interaction, invoking emit for each lifecycle event.
// Session resolution runs before emitting "start" so lookup errors return directly.
func (s *ChatService) StreamChat(
	ctx context.Context,
	userID string,
	requestedSessionID string,
	rawMessage string,
	emit func(ChatStreamEvent) error,
) error {
	interactionID := uuid.NewString()
	startedAt := time.Now()

	if err := s.audit.StartInteraction(ctx, audit.StartParams{
		InteractionID: interactionID,
		UserRef:       strPtr(userID),
		RawPrompt:     strPtr(rawMessage),
	}); err != nil {
		slog.Error("Failed to start audit interaction", "mode", "stream", "interaction_id", interactionID, "error", err)
		return fmt.Errorf("start audit interaction: %w", err)
	}
	slog.Info("Chat interaction started", "mode", "stream", "interaction_id", interactionID, "has_session_id", requestedSessionID != "")

	stageStarted := time.Now()
	sessionID, err := s.resolveSession(ctx, userID, requestedSessionID)
	if err != nil {
		latency := elapsedMS(startedAt)
		code := "processing_error"
		msg := "Unable to process request"
		if errors.Is(err, ErrSessionNotFound) {
			code = "session_not_found"
			msg = "Session not found"
		}
		slog.Warn("Chat interaction failed",
			"mode", "stream",
			"interaction_id", interactionID,
			"stage", "session_resolution",
			"error_code", code,
			"error_type", errorTypeName(err),
			"latency_ms", latency,
		)
		s.safeFailInteraction(ctx, audit.FailParams{
			InteractionID: interactionID,
			LatencyMS:     &latency,
			ErrorStage:    strPtr("session_resolution"),
			ErrorCode:     strPtr(code),
			ErrorType:     strPtr(errorTypeName(err)),
			ErrorMessage:  strPtr(msg),
		})
		return err
	}

	stageLatencies := map[string]int64{
		"session_resolution": elapsedMS(stageStarted),
	}
	var sanitizedMessage *string
	var tokenizedResponse *string
	var validatorDecision *string
	retryCount := 0
	currentStage := "start"
	auditFinalized := false

	failOnce := func(code, errType, message string) {
		if auditFinalized {
			return
		}
		auditFinalized = true
		latency := elapsedMS(startedAt)
		slog.Warn("Chat interaction failed",
			"mode", "stream",
			"interaction_id", interactionID,
			"session_id", sessionID,
			"stage", currentStage,
			"error_code", code,
			"error_type", errType,
			"latency_ms", latency,
		)
		s.safeFailInteraction(ctx, audit.FailParams{
			InteractionID:     interactionID,
			SessionID:         &sessionID,
			SanitizedPrompt:   sanitizedMessage,
			SanitizedResponse: tokenizedResponse,
			ValidatorDecision: validatorDecision,
			RetryCount:        retryCount,
			LatencyMS:         &latency,
			StageLatenciesMS:  stageLatencies,
			ErrorStage:        strPtr(currentStage),
			ErrorCode:         strPtr(code),
			ErrorType:         strPtr(errType),
			ErrorMessage:      strPtr(message),
		})
	}
	defer func() {
		if !auditFinalized {
			failOnce("stream_interrupted", "", "Stream ended before completion")
		}
	}()

	if err := emit(ChatStreamEvent{
		Type:          "start",
		SessionID:     sessionID,
		InteractionID: interactionID,
	}); err != nil {
		failOnce("client_disconnected", errorTypeName(err), "Client disconnected")
		return err
	}

	currentStage = "tokenizing"
	if err := emit(ChatStreamEvent{
		Type:          "status",
		SessionID:     sessionID,
		InteractionID: interactionID,
		Stage:         "tokenizing",
	}); err != nil {
		failOnce("client_disconnected", errorTypeName(err), "Client disconnected")
		return err
	}

	// Security boundary: never proceed with raw input if DLP fails.
	stageStarted = time.Now()
	sanitized, err := s.pii.Tokenize(ctx, rawMessage, interactionID)
	stageLatencies["tokenizing"] = elapsedMS(stageStarted)
	if err != nil {
		slog.Error("[Chat API] PII tokenization failed", "mode", "stream", "session_id", sessionID, "interaction_id", interactionID, "error", err)
		failOnce("protection_unavailable", errorTypeName(err), "Protection service unavailable")
		_ = emit(ChatStreamEvent{
			Type:          "error",
			SessionID:     sessionID,
			InteractionID: interactionID,
			ErrorCode:     "protection_unavailable",
			ErrorMessage:  "Protection service unavailable",
		})
		return fmt.Errorf("%w: %v", ErrProtectionUnavailable, err)
	}
	sanitizedMessage = &sanitized

	currentStage = "workflow"
	stageStarted = time.Now()
	finalEvent, err := s.runWorkflow(ctx, userID, sessionID, interactionID, sanitized, func(stage string) error {
		return emit(ChatStreamEvent{
			Type:          "status",
			SessionID:     sessionID,
			InteractionID: interactionID,
			Stage:         stage,
		})
	})
	stageLatencies["workflow"] = elapsedMS(stageStarted)
	if err != nil {
		code := classifyContextError(err)
		failOnce(code, errorTypeName(err), errorMessageForFailure(err))
		if code != "client_disconnected" && code != "request_cancelled" {
			_ = emit(ChatStreamEvent{
				Type:          "error",
				SessionID:     sessionID,
				InteractionID: interactionID,
				ErrorCode:     "processing_error",
				ErrorMessage:  "Unable to process request",
			})
		}
		return err
	}

	if finalEvent == nil || finalEvent.Content == nil {
		failOnce("no_final_response", "ErrNoFinalResponse", "No final response generated")
		_ = emit(ChatStreamEvent{
			Type:          "error",
			SessionID:     sessionID,
			InteractionID: interactionID,
			ErrorCode:     "no_final_response",
			ErrorMessage:  "No final response generated",
		})
		return ErrNoFinalResponse
	}

	decision, retries, workflowLatencies := extractAuditMetadata(finalEvent)
	for k, v := range workflowLatencies {
		stageLatencies[k] = v
	}
	retryCount = retries
	if decision != "" {
		validatorDecision = &decision
	}
	rawTokenized := extractEventText(finalEvent)
	tokenizedResponse = &rawTokenized

	currentStage = "detokenizing"
	if err := emit(ChatStreamEvent{
		Type:          "status",
		SessionID:     sessionID,
		InteractionID: interactionID,
		Stage:         "detokenizing",
	}); err != nil {
		failOnce("client_disconnected", errorTypeName(err), "Client disconnected")
		return err
	}

	stageStarted = time.Now()
	response, err := s.pii.Detokenize(ctx, rawTokenized, interactionID)
	stageLatencies["detokenizing"] = elapsedMS(stageStarted)
	if err != nil {
		slog.Error("[Chat API] PII detokenization failed", "mode", "stream", "session_id", sessionID, "interaction_id", interactionID, "error", err)
		failOnce("response_protection_unavailable", errorTypeName(err), "Response protection service unavailable")
		_ = emit(ChatStreamEvent{
			Type:          "error",
			SessionID:     sessionID,
			InteractionID: interactionID,
			ErrorCode:     "response_protection_unavailable",
			ErrorMessage:  "Response protection service unavailable",
		})
		return fmt.Errorf("%w: %v", ErrResponseProtectionError, err)
	}

	if validatorDecision == nil {
		failOnce("missing_validation_metadata", "ErrMissingValidationMeta", "Missing validation metadata")
		_ = emit(ChatStreamEvent{
			Type:          "error",
			SessionID:     sessionID,
			InteractionID: interactionID,
			ErrorCode:     "processing_error",
			ErrorMessage:  "Unable to process request",
		})
		return ErrMissingValidationMeta
	}

	currentStage = "audit"
	totalLatency := elapsedMS(startedAt)
	if err := s.audit.CompleteInteraction(ctx, audit.CompleteParams{
		InteractionID:     interactionID,
		SessionID:         &sessionID,
		SanitizedPrompt:   sanitized,
		SanitizedResponse: rawTokenized,
		RawResponse:       &response,
		ValidatorDecision: *validatorDecision,
		RetryCount:        retryCount,
		LatencyMS:         totalLatency,
		StageLatenciesMS:  stageLatencies,
	}); err != nil {
		failOnce("audit_error", errorTypeName(err), "Unable to process request")
		return fmt.Errorf("complete audit interaction: %w", err)
	}
	auditFinalized = true

	slog.Info("Chat interaction completed",
		"mode", "stream",
		"interaction_id", interactionID,
		"session_id", sessionID,
		"validator_decision", *validatorDecision,
		"retry_count", retryCount,
		"latency_ms", totalLatency,
		"stage_latencies_ms", stageLatencies,
	)

	return emit(ChatStreamEvent{
		Type:          "complete",
		SessionID:     sessionID,
		InteractionID: interactionID,
		Response:      response,
	})
}

// SubmitFeedback delegates feedback persistence to the audit recorder.
func (s *ChatService) SubmitFeedback(ctx context.Context, params audit.FeedbackParams) error {
	return s.audit.SubmitFeedback(ctx, params)
}

func (s *ChatService) resolveSession(ctx context.Context, userID, requestedSessionID string) (string, error) {
	if requestedSessionID != "" {
		resp, err := s.sessionService.Get(ctx, &session.GetRequest{
			AppName:   AppName,
			UserID:    userID,
			SessionID: requestedSessionID,
		})
		if err != nil {
			if errors.Is(err, session.ErrNotFound) {
				return "", ErrSessionNotFound
			}
			return "", fmt.Errorf("get session: %w", err)
		}
		if resp == nil || resp.Session == nil {
			return "", ErrSessionNotFound
		}
		return requestedSessionID, nil
	}

	sessionID := uuid.NewString()
	_, err := s.sessionService.Create(ctx, &session.CreateRequest{
		AppName:   AppName,
		UserID:    userID,
		SessionID: sessionID,
	})
	if err != nil {
		return "", fmt.Errorf("create session: %w", err)
	}
	return sessionID, nil
}

func (s *ChatService) runWorkflow(
	ctx context.Context,
	userID string,
	sessionID string,
	interactionID string,
	sanitizedMessage string,
	onStatus func(stage string) error,
) (*session.Event, error) {
	msg := &genai.Content{
		Role:  genai.RoleUser,
		Parts: []*genai.Part{genai.NewPartFromText(sanitizedMessage)},
	}
	labels := map[string]string{
		"interaction_id": interactionID,
	}
	runCfg := agent.RunConfig{
		Labels: &labels,
	}

	var finalEvent *session.Event
	for event, err := range s.runner.Run(ctx, userID, sessionID, msg, runCfg) {
		if err != nil {
			return nil, err
		}
		if stage := extractStatusStage(event); stage != "" {
			if onStatus != nil {
				if err := onStatus(stage); err != nil {
					return nil, err
				}
			}
			continue
		}
		if event != nil && event.Author == s.rootAgent.Name() && event.IsFinalResponse() {
			finalEvent = event
		}
	}
	return finalEvent, nil
}

func (s *ChatService) safeFailInteraction(ctx context.Context, params audit.FailParams) {
	if err := s.audit.FailInteraction(context.WithoutCancel(ctx), params); err != nil {
		slog.Error("[Chat API] Failed to record FAILED audit status", "interaction_id", params.InteractionID, "error", err)
	}
}

func extractStatusStage(event *session.Event) string {
	if event == nil || event.CustomMetadata == nil {
		return ""
	}
	stage, ok := event.CustomMetadata["aegis_status"].(string)
	if !ok {
		return ""
	}
	return stage
}

func extractEventText(event *session.Event) string {
	if event == nil || event.Content == nil {
		return ""
	}
	var b strings.Builder
	for _, part := range event.Content.Parts {
		if part != nil {
			b.WriteString(part.Text)
		}
	}
	return b.String()
}

func extractAuditMetadata(event *session.Event) (string, int, map[string]int64) {
	if event == nil || event.CustomMetadata == nil {
		return "", 0, nil
	}
	raw, ok := event.CustomMetadata["aegis_audit"].(map[string]any)
	if !ok {
		return "", 0, nil
	}

	decision, _ := raw["validator_decision"].(string)
	retryCount, _ := raw["retry_count"].(int)

	var latencies map[string]int64
	if rawLat, ok := raw["stage_latencies_ms"].(map[string]int64); ok {
		latencies = make(map[string]int64, len(rawLat))
		for k, v := range rawLat {
			latencies[k] = v
		}
	}
	return decision, retryCount, latencies
}

func classifyContextError(err error) string {
	if errors.Is(err, context.Canceled) {
		return "request_cancelled"
	}
	return "processing_error"
}

func errorMessageForFailure(err error) string {
	if errors.Is(err, context.Canceled) {
		return "Request cancelled"
	}
	return "Unable to process request"
}

func errorTypeName(err error) string {
	if err == nil {
		return ""
	}
	return fmt.Sprintf("%T", err)
}

func elapsedMS(startedAt time.Time) int64 {
	return time.Since(startedAt).Milliseconds()
}

func strPtr(s string) *string {
	return &s
}
