package chat

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"google.golang.org/adk/v2/session"
	"google.golang.org/genai"
)

const (
	DefaultSessionMessagesLimit = 100
	MaxSessionMessagesLimit     = 100
)

// SessionSummary represents lightweight session metadata for a user.
type SessionSummary struct {
	SessionID      string
	LastUpdateTime time.Time
}

// SessionMessage represents a single user-facing message from a session history.
type SessionMessage struct {
	EventID           string
	InteractionID     string
	Role              string
	Content           string
	ValidatorDecision string
	Timestamp         time.Time
}

// ListSessions returns all sessions belonging to userID ordered by most recent activity first.
func (s *ChatService) ListSessions(ctx context.Context, userID string) ([]SessionSummary, error) {
	resp, err := s.sessionService.List(ctx, &session.ListRequest{
		AppName: AppName,
		UserID:  userID,
	})
	if err != nil {
		return nil, fmt.Errorf("list sessions: %w", err)
	}
	if resp == nil || len(resp.Sessions) == 0 {
		return []SessionSummary{}, nil
	}

	// ADK returns sessions ordered by last update time ascending; reverse for newest first.
	summaries := make([]SessionSummary, len(resp.Sessions))
	for i, sess := range resp.Sessions {
		summaries[len(resp.Sessions)-1-i] = SessionSummary{
			SessionID:      sess.ID(),
			LastUpdateTime: sess.LastUpdateTime(),
		}
	}
	return summaries, nil
}

// GetSessionMessages loads a user's session from ADK session storage, filters to
// user-facing messages (user prompts and final root-agent responses), and detokenizes
// each message before returning it.
func (s *ChatService) GetSessionMessages(
	ctx context.Context,
	userID string,
	sessionID string,
	limit int,
	offset int,
) ([]SessionMessage, error) {
	sessionID = strings.TrimSpace(sessionID)
	if sessionID == "" {
		return nil, ErrSessionNotFound
	}
	if limit <= 0 {
		limit = DefaultSessionMessagesLimit
	}
	if limit > MaxSessionMessagesLimit {
		limit = MaxSessionMessagesLimit
	}
	if offset < 0 {
		offset = 0
	}

	resp, err := s.sessionService.Get(ctx, &session.GetRequest{
		AppName:   AppName,
		UserID:    userID,
		SessionID: sessionID,
	})
	if err != nil {
		if errors.Is(err, session.ErrNotFound) {
			return nil, ErrSessionNotFound
		}
		return nil, fmt.Errorf("get session: %w", err)
	}
	if resp == nil || resp.Session == nil {
		return nil, ErrSessionNotFound
	}

	rootName := s.rootAgent.Name()
	filtered := make([]SessionMessage, 0)
	for event := range resp.Session.Events().All() {
		if event == nil || event.Content == nil {
			continue
		}

		var role string
		var decision string
		switch {
		case event.Author == genai.RoleUser:
			role = "user"
		case event.Author == rootName && event.IsFinalResponse():
			role = "assistant"
			decision, _, _ = extractAuditMetadata(event)
		default:
			continue
		}

		rawText := extractEventText(event)
		if strings.TrimSpace(rawText) == "" {
			continue
		}

		var interactionID string
		if event.CustomMetadata != nil {
			interactionID, _ = event.CustomMetadata["interaction_id"].(string)
		}

		filtered = append(filtered, SessionMessage{
			EventID:           event.ID,
			InteractionID:     interactionID,
			Role:              role,
			Content:           rawText,
			ValidatorDecision: decision,
			Timestamp:         event.Timestamp,
		})
	}

	if offset >= len(filtered) {
		return []SessionMessage{}, nil
	}
	end := min(offset+limit, len(filtered))
	page := filtered[offset:end]

	// Fail-closed: never return tokenized or partial content if detokenization fails.
	for i := range page {
		detokenized, err := s.pii.Detokenize(ctx, page[i].Content, page[i].InteractionID)
		if err != nil {
			slog.Error("Failed to detokenize session message",
				"session_id", sessionID,
				"event_id", page[i].EventID,
				"interaction_id", page[i].InteractionID,
				"error", err,
			)
			return nil, fmt.Errorf("%w: %v", ErrResponseProtectionError, err)
		}
		page[i].Content = detokenized
	}

	return page, nil
}
