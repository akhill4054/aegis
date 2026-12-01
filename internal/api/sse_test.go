package api

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"google.golang.org/adk/v2/model"
	"google.golang.org/adk/v2/session"
)

func TestWriteSSEHeaders(t *testing.T) {
	gin.SetMode(gin.TestMode)
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)

	WriteSSEHeaders(c)

	if got := rec.Header().Get("Content-Type"); got != "text/event-stream" {
		t.Fatalf("Content-Type = %q, want text/event-stream", got)
	}
	for k, v := range SSEHeaders {
		if got := rec.Header().Get(k); got != v {
			t.Fatalf("header %q = %q, want %q", k, got, v)
		}
	}
}

func TestFormatSSEEvent(t *testing.T) {
	frame, err := FormatSSEEvent("message", map[string]string{"text": "hi"})
	if err != nil {
		t.Fatalf("FormatSSEEvent: %v", err)
	}
	want := "event: message\ndata: {\"text\":\"hi\"}\n\n"
	if frame != want {
		t.Fatalf("frame = %q, want %q", frame, want)
	}

	if _, err := FormatSSEEvent("bad", make(chan int)); err == nil {
		t.Fatal("expected marshal error for unsupported type")
	}
}

func TestFormatStatusAndErrorEvents(t *testing.T) {
	statusFrame, err := FormatStatusEvent("s1", "i1", "searching")
	if err != nil {
		t.Fatalf("FormatStatusEvent: %v", err)
	}
	if !strings.HasPrefix(statusFrame, "event: status\ndata: ") {
		t.Fatalf("unexpected status frame: %q", statusFrame)
	}
	var payload map[string]any
	rawJSON := strings.TrimSuffix(strings.TrimPrefix(statusFrame, "event: status\ndata: "), "\n\n")
	if err := json.Unmarshal([]byte(rawJSON), &payload); err != nil {
		t.Fatalf("unmarshal status JSON: %v", err)
	}
	if payload["message"] != StageMessages["searching"] {
		t.Fatalf("message = %v, want %q", payload["message"], StageMessages["searching"])
	}

	errFrame, err := FormatErrorEvent("s1", "i1", "bad_request", "invalid")
	if err != nil {
		t.Fatalf("FormatErrorEvent: %v", err)
	}
	if !strings.HasPrefix(errFrame, "event: error\ndata: ") || !strings.Contains(errFrame, `"code":"bad_request"`) {
		t.Fatalf("unexpected error frame: %q", errFrame)
	}
}

func TestExtractStatusStage(t *testing.T) {
	if got := ExtractStatusStage(nil); got != "" {
		t.Fatalf("nil event = %q, want empty", got)
	}
	if got := ExtractStatusStage(&session.Event{LLMResponse: model.LLMResponse{CustomMetadata: map[string]any{"aegis_status": "unknown"}}}); got != "" {
		t.Fatalf("unknown stage = %q, want empty", got)
	}
	if got := ExtractStatusStage(&session.Event{LLMResponse: model.LLMResponse{CustomMetadata: map[string]any{"aegis_status": 123}}}); got != "" {
		t.Fatalf("non-string stage = %q, want empty", got)
	}
	if got := ExtractStatusStage(&session.Event{LLMResponse: model.LLMResponse{CustomMetadata: map[string]any{"aegis_status": "validating"}}}); got != "validating" {
		t.Fatalf("valid stage = %q, want validating", got)
	}
}
