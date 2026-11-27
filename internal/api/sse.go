package api

import (
	"encoding/json"
	"fmt"

	"github.com/gin-gonic/gin"
	"google.golang.org/adk/v2/session"
)

// SSEHeaders are the standard HTTP response headers for Server-Sent Events.
var SSEHeaders = map[string]string{
	"Cache-Control":     "no-cache",
	"Connection":        "keep-alive",
	"X-Accel-Buffering": "no",
}

// StageMessages maps internal workflow stage identifiers to user-facing status messages.
var StageMessages = map[string]string{
	"tokenizing":   "Protecting sensitive information...",
	"generating":   "Drafting response...",
	"searching":    "Searching banking policies...",
	"validating":   "Validating response against banking policies...",
	"revising":     "Refining response...",
	"detokenizing": "Preparing final response...",
}

// WriteSSEHeaders sets the content type and standard streaming headers on a Gin response.
func WriteSSEHeaders(c *gin.Context) {
	c.Header("Content-Type", "text/event-stream")
	for key, value := range SSEHeaders {
		c.Header(key, value)
	}
}

// FormatSSEEvent encodes payload as JSON and formats a Server-Sent Event frame.
func FormatSSEEvent(eventName string, payload any) (string, error) {
	data, err := json.Marshal(payload)
	if err != nil {
		return "", fmt.Errorf("marshal SSE payload for %q: %w", eventName, err)
	}
	return fmt.Sprintf("event: %s\ndata: %s\n\n", eventName, data), nil
}

// FormatStatusEvent formats a workflow status SSE event.
func FormatStatusEvent(sessionID, interactionID, stage string) (string, error) {
	return FormatSSEEvent("status", map[string]any{
		"event":          "status",
		"session_id":     sessionID,
		"interaction_id": interactionID,
		"stage":          stage,
		"message":        StageMessages[stage],
	})
}

// FormatErrorEvent formats an error SSE event.
func FormatErrorEvent(sessionID, interactionID, code, message string) (string, error) {
	return FormatSSEEvent("error", map[string]any{
		"event":          "error",
		"session_id":     sessionID,
		"interaction_id": interactionID,
		"code":           code,
		"message":        message,
	})
}

// ExtractStatusStage returns a recognized workflow stage from an ADK event's custom metadata.
func ExtractStatusStage(event *session.Event) string {
	if event == nil || event.CustomMetadata == nil {
		return ""
	}
	stage, ok := event.CustomMetadata["aegis_status"].(string)
	if !ok {
		return ""
	}
	if _, known := StageMessages[stage]; !known {
		return ""
	}
	return stage
}
