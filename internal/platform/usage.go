package platform

import (
	"log/slog"

	"google.golang.org/adk/v2/session"
)

// TokenUsage accumulates reported model usage for one workflow invocation.
type TokenUsage struct {
	calls, input, output, thinking, cached, toolInput, total int64
}

// LogCall skips streaming fragments because ADK includes usage in the final event.
func (u *TokenUsage) LogCall(interactionID string, event *session.Event) {
	if event == nil || event.Partial || event.UsageMetadata == nil {
		return
	}

	m := event.UsageMetadata
	u.calls++
	u.input += int64(m.PromptTokenCount)
	u.output += int64(m.CandidatesTokenCount)
	u.thinking += int64(m.ThoughtsTokenCount)
	u.cached += int64(m.CachedContentTokenCount)
	u.toolInput += int64(m.ToolUsePromptTokenCount)
	// Cached tokens are already included in the prompt count.
	u.total += int64(m.TotalTokenCount)

	slog.Info("[TOKENS]",
		"interaction_id", interactionID,
		"agent", event.Author,
		"call", u.calls,
		"input", m.PromptTokenCount,
		"output", m.CandidatesTokenCount,
		"thinking", m.ThoughtsTokenCount,
		"cached", m.CachedContentTokenCount,
		"tool_input", m.ToolUsePromptTokenCount,
		"total", m.TotalTokenCount,
	)
}

// LogSummary reports all usage observed before the workflow exited.
func (u *TokenUsage) LogSummary(interactionID string) {
	slog.Info("[TOKENS_SUMMARY]",
		"interaction_id", interactionID,
		"calls", u.calls,
		"input", u.input,
		"output", u.output,
		"thinking", u.thinking,
		"cached", u.cached,
		"tool_input", u.toolInput,
		"total", u.total,
	)
}
