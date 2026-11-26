package platform

import (
	"log/slog"

	"google.golang.org/adk/v2/session"
)

// LogTokenUsage logs prompt, candidate, and total token counts for an agent event.
func LogTokenUsage(event *session.Event) {
	if event == nil || event.UsageMetadata == nil {
		return
	}

	usage := event.UsageMetadata
	slog.Info(
		"[TOKENS]",
		"input", usage.PromptTokenCount,
		"output", usage.CandidatesTokenCount,
		"total", usage.TotalTokenCount,
	)
}
