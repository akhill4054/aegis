package schemas

import "time"

// SessionSummary represents a single entry returned by GET /sessions.
type SessionSummary struct {
	SessionID      string    `json:"session_id"`
	LastUpdateTime time.Time `json:"last_update_time"`
}

// SessionListResponse is the response payload for GET /sessions.
type SessionListResponse struct {
	Sessions []SessionSummary `json:"sessions"`
	Count    int              `json:"count"`
}

// SessionMessage represents a single user-facing message returned by GET /sessions/:session_id/messages.
type SessionMessage struct {
	EventID           string    `json:"event_id"`
	InteractionID     string    `json:"interaction_id,omitempty"`
	Role              string    `json:"role"`
	Content           string    `json:"content"`
	ValidatorDecision string    `json:"validator_decision,omitempty"`
	Timestamp         time.Time `json:"timestamp"`
}

// SessionMessagesResponse is the response payload for GET /sessions/:session_id/messages.
type SessionMessagesResponse struct {
	SessionID string           `json:"session_id"`
	Messages  []SessionMessage `json:"messages"`
	Count     int              `json:"count"`
}
