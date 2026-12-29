package main

import (
	"context"
	"errors"
	"time"

	"aegis/internal/audit"
	"google.golang.org/adk/v2/session"
)

type toolCall struct {
	ID         string         `json:"id"`
	Agent      string         `json:"agent"`
	Name       string         `json:"name"`
	Args       map[string]any `json:"args"`
	AtMS       int64          `json:"at_ms"`
	Status     string         `json:"status"`
	ResponseMS *int64         `json:"response_ms,omitempty"`
}

type usage struct {
	Calls    int   `json:"calls"`
	Input    int32 `json:"input"`
	Output   int32 `json:"output"`
	Thinking int32 `json:"thinking"`
	Cached   int32 `json:"cached"`
	Total    int32 `json:"total"`
}

type result struct {
	Question       string           `json:"question"`
	StartedAt      time.Time        `json:"started_at"`
	TimeoutSeconds float64          `json:"timeout_seconds"`
	ID             string           `json:"id"`
	Interaction    string           `json:"interaction_id"`
	Answer         string           `json:"answer"`
	Decision       string           `json:"validator_decision"`
	Retries        int              `json:"retry_count"`
	Latency        int64            `json:"latency_ms"`
	Stages         map[string]int64 `json:"stage_latencies_ms"`
	Error          string           `json:"error,omitempty"`
	ErrorStage     *string          `json:"error_stage,omitempty"`
	Usage          *usage           `json:"usage"`
	Tools          []toolCall       `json:"tool_calls"`
}

func (r *result) StartInteraction(_ context.Context, p audit.StartParams) error {
	r.Interaction = p.InteractionID
	return nil
}
func (r *result) CompleteInteraction(_ context.Context, p audit.CompleteParams) error {
	r.Decision, r.Retries, r.Stages = p.ValidatorDecision, p.RetryCount, p.StageLatenciesMS
	return nil
}
func (r *result) FailInteraction(_ context.Context, p audit.FailParams) error {
	r.ErrorStage, r.Stages, r.Retries = p.ErrorStage, p.StageLatenciesMS, p.RetryCount
	if p.ErrorCode != nil {
		r.Error = *p.ErrorCode
	}
	if p.ValidatorDecision != nil {
		r.Decision = *p.ValidatorDecision
	}
	return nil
}
func (*result) SubmitFeedback(context.Context, audit.FeedbackParams) error {
	return errors.New("feedback unavailable during evaluation")
}

// Each question owns its own event stream. Keep tool arguments and response
// metadata, without persisting model thoughts, intermediate text or tool payloads.
type traceSession struct {
	session.Service
	start time.Time
	row   *result
}

func (s *traceSession) AppendEvent(ctx context.Context, sess session.Session, e *session.Event) error {
	if err := s.Service.AppendEvent(ctx, sess, e); err != nil {
		return err
	}
	if e.Partial {
		return nil
	}
	r := s.row
	if m := e.UsageMetadata; m != nil {
		if r.Usage == nil {
			r.Usage = &usage{}
		}
		u := r.Usage
		u.Calls++
		u.Input += m.PromptTokenCount
		u.Output += m.CandidatesTokenCount
		u.Thinking += m.ThoughtsTokenCount
		u.Cached += m.CachedContentTokenCount
		u.Total += m.TotalTokenCount
	}
	if e.Content == nil {
		return nil
	}
	at := time.Since(s.start).Milliseconds()
	for _, part := range e.Content.Parts {
		if part == nil {
			continue
		}
		if f := part.FunctionCall; f != nil {
			r.Tools = append(r.Tools, toolCall{ID: f.ID, Agent: e.Author, Name: f.Name, Args: f.Args, AtMS: at, Status: "requested"})
		}
		if f := part.FunctionResponse; f != nil {
			for i := range r.Tools {
				call := &r.Tools[i]
				if call.Status != "requested" || call.Name != f.Name || (f.ID != "" && call.ID != "" && call.ID != f.ID) {
					continue
				}
				call.Status = "responded"
				if f.Response["error"] != nil {
					call.Status = "error"
				}
				call.ResponseMS = &at
				break
			}
		}
	}
	return nil
}
