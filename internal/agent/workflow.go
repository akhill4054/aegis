package agent

import (
	"fmt"
	"iter"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"
	"google.golang.org/adk/v2/agent"
	"google.golang.org/adk/v2/session"
	"google.golang.org/genai"

	"aegis/internal/platform"
)

const (
	policySearchToolName = "search_policies"
	unverifiedAnswerText = "I couldn't verify this answer against the available banking policies, so I can't provide it as confirmed advice."
)

type complianceWorkflow struct {
	name         string
	orchestrator agent.Agent
	validator    agent.Agent
	appEnv       string
}

// NewComplianceWorkflow creates the root agent that orchestrates answer
// generation, independent validation, and at most one revision cycle.
func NewComplianceWorkflow(orchestrator, validator agent.Agent, appEnv string) (agent.Agent, error) {
	w := &complianceWorkflow{
		name:         "aegis",
		orchestrator: orchestrator,
		validator:    validator,
		appEnv:       strings.ToLower(strings.TrimSpace(appEnv)),
	}

	return agent.New(agent.Config{
		Name:        w.name,
		Description: "Banking assistant with independent policy validation.",
		SubAgents:   []agent.Agent{orchestrator, validator},
		Run:         w.run,
	})
}

func (w *complianceWorkflow) run(ctx agent.InvocationContext) iter.Seq2[*session.Event, error] {
	return func(yield func(*session.Event, error) bool) {
		interactionID, err := extractInteractionID(ctx, w.appEnv)
		if err != nil {
			slog.Error("Workflow failed to extract interaction_id", "error", err)
			yield(nil, err)
			return
		}
		slog.Info("Workflow started", "interaction_id", interactionID)
		var usage platform.TokenUsage
		defer usage.LogSummary(interactionID)

		stageLatenciesMS := make(map[string]int64)
		state := ctx.Session().State()

		// Reset turn-scoped keys so prior-turn validation state cannot leak.
		for _, key := range []string{
			"candidate_answer",
			"validation_result",
		} {
			if err := state.Set(key, ""); err != nil {
				slog.Error("Workflow failed to reset state key", "interaction_id", interactionID, "key", key, "error", err)
				yield(nil, fmt.Errorf("reset state key %q: %w", key, err))
				return
			}
		}

		retryCount := 0

		// Generate initial answer.
		if !yield(w.statusEvent(ctx, "generating"), nil) {
			return
		}
		stageStarted := time.Now()
		searchingEmitted := false
		for event, err := range w.orchestrator.Run(ctx) {
			if err != nil {
				slog.Error("Orchestrator run failed", "interaction_id", interactionID, "retry_count", retryCount, "error", err)
				yield(nil, err)
				return
			}
			usage.LogCall(interactionID, event)
			if !searchingEmitted && hasPolicySearchCall(event) {
				if !yield(w.statusEvent(ctx, "searching"), nil) {
					return
				}
				searchingEmitted = true
			}
			if !yield(event, nil) {
				return
			}
		}
		stageLatenciesMS["generating"] = elapsedMS(stageStarted)

		slog.Debug("Answer generated", "interaction_id", interactionID, "retry_count", retryCount)

		candidate := stateString(state, "candidate_answer")

		// Initial generation already saw the user message. Share its text only
		// with validation and any subsequent revision in this invocation.
		if input := ctx.UserContent(); input != nil {
			var parts []string
			for _, part := range input.Parts {
				if part != nil && !part.Thought && strings.TrimSpace(part.Text) != "" {
					parts = append(parts, part.Text)
				}
			}
			if len(parts) > 0 {
				if err := state.Set("temp:question", strings.Join(parts, "\n")); err != nil {
					yield(nil, fmt.Errorf("set question: %w", err))
					return
				}
			}
		}

		// First validation.
		if !yield(w.statusEvent(ctx, "validating"), nil) {
			return
		}
		stageStarted = time.Now()
		for event, err := range w.validator.Run(ctx) {
			if err != nil {
				slog.Error("Validator run failed", "interaction_id", interactionID, "retry_count", retryCount, "error", err)
				yield(nil, err)
				return
			}
			usage.LogCall(interactionID, event)
			if !yield(event, nil) {
				return
			}
		}
		stageLatenciesMS["validating"] = elapsedMS(stageStarted)

		verdict := stateString(state, "validation_result")
		if isApproved(verdict) {
			slog.Info("Workflow completed",
				"interaction_id", interactionID,
				"decision", "APPROVED",
				"retry_count", retryCount,
				"stage_latencies_ms", stageLatenciesMS,
			)
			yield(w.finalEvent(ctx, candidate, interactionID, "APPROVED", retryCount, stageLatenciesMS), nil)
			return
		}

		// Exactly one correction attempt.
		retryCount = 1
		slog.Info("Validation rejected initial answer; retrying", "interaction_id", interactionID, "retry_count", retryCount)
		if !yield(w.statusEvent(ctx, "revising"), nil) {
			return
		}
		stageStarted = time.Now()
		for event, err := range w.orchestrator.Run(ctx) {
			if err != nil {
				slog.Error("Orchestrator revision run failed", "interaction_id", interactionID, "retry_count", retryCount, "error", err)
				yield(nil, err)
				return
			}
			usage.LogCall(interactionID, event)
			if !yield(event, nil) {
				return
			}
		}
		stageLatenciesMS["revising"] = elapsedMS(stageStarted)

		slog.Debug("Answer generated", "interaction_id", interactionID, "retry_count", retryCount)

		candidate = stateString(state, "candidate_answer")

		// Final validation.
		if !yield(w.statusEvent(ctx, "validating"), nil) {
			return
		}
		stageStarted = time.Now()
		for event, err := range w.validator.Run(ctx) {
			if err != nil {
				slog.Error("Final validator run failed", "interaction_id", interactionID, "retry_count", retryCount, "error", err)
				yield(nil, err)
				return
			}
			usage.LogCall(interactionID, event)
			if !yield(event, nil) {
				return
			}
		}
		stageLatenciesMS["validating"] += elapsedMS(stageStarted)

		verdict = stateString(state, "validation_result")
		decision := "REJECTED"
		finalResponse := unverifiedAnswerText
		if isApproved(verdict) {
			decision = "APPROVED"
			finalResponse = candidate
			slog.Info("Workflow completed",
				"interaction_id", interactionID,
				"decision", decision,
				"retry_count", retryCount,
				"stage_latencies_ms", stageLatenciesMS,
			)
		} else {
			slog.Warn("Workflow completed with rejected answer",
				"interaction_id", interactionID,
				"decision", decision,
				"retry_count", retryCount,
				"stage_latencies_ms", stageLatenciesMS,
			)
		}

		yield(w.finalEvent(ctx, finalResponse, interactionID, decision, retryCount, stageLatenciesMS), nil)
	}
}

func extractInteractionID(ctx agent.InvocationContext, appEnv string) (string, error) {
	if runCfg := ctx.RunConfig(); runCfg != nil && runCfg.Labels != nil {
		if id := (*runCfg.Labels)["interaction_id"]; id != "" {
			return id, nil
		}
	}

	if appEnv == "local" {
		return uuid.NewString(), nil
	}

	return "", fmt.Errorf("missing interaction_id in run_config.labels")
}

func elapsedMS(startedAt time.Time) int64 {
	return time.Since(startedAt).Milliseconds()
}

func stateString(state session.State, key string) string {
	val, err := state.Get(key)
	if err != nil {
		return ""
	}
	s, ok := val.(string)
	if !ok {
		return ""
	}
	return s
}

func isApproved(verdict string) bool {
	return strings.HasPrefix(strings.TrimSpace(verdict), "APPROVED")
}

func hasPolicySearchCall(event *session.Event) bool {
	if event == nil {
		return false
	}
	for call := range event.FunctionCalls() {
		if call != nil && call.Name == policySearchToolName {
			return true
		}
	}
	return false
}

func (w *complianceWorkflow) statusEvent(ctx agent.InvocationContext, stage string) *session.Event {
	event := session.NewEvent(ctx, ctx.InvocationID())
	event.Author = w.name
	event.Branch = ctx.Branch()
	event.Partial = true
	event.CustomMetadata = map[string]any{
		"aegis_status": stage,
	}
	return event
}

func (w *complianceWorkflow) finalEvent(
	ctx agent.InvocationContext,
	answer string,
	interactionID string,
	validatorDecision string,
	retryCount int,
	stageLatenciesMS map[string]int64,
) *session.Event {
	event := session.NewEvent(ctx, ctx.InvocationID())
	event.Author = w.name
	event.Branch = ctx.Branch()
	event.Content = &genai.Content{
		Role:  genai.RoleModel,
		Parts: []*genai.Part{genai.NewPartFromText(answer)},
	}
	event.CustomMetadata = map[string]any{
		"interaction_id": interactionID,
		"aegis_audit": map[string]any{
			"validator_decision": validatorDecision,
			"retry_count":        retryCount,
			"stage_latencies_ms": stageLatenciesMS,
		},
	}
	return event
}
