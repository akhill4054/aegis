package routes

import (
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"aegis/internal/api/schemas"
	"aegis/internal/auth"
	"aegis/internal/chat"
)

// SessionHandler serves authenticated session listing and chat history endpoints.
type SessionHandler struct {
	chatService *chat.ChatService
}

// NewSessionHandler creates a SessionHandler backed by chatService.
func NewSessionHandler(chatService *chat.ChatService) *SessionHandler {
	return &SessionHandler{chatService: chatService}
}

// RegisterSessionRoutes mounts session retrieval endpoints on the provided (protected) router group.
func RegisterSessionRoutes(group *gin.RouterGroup, chatService *chat.ChatService) {
	h := NewSessionHandler(chatService)
	group.GET("/sessions", h.ListSessions)
	group.GET("/sessions/:session_id/messages", h.GetSessionMessages)
}

// ListSessions handles GET /sessions.
func (h *SessionHandler) ListSessions(c *gin.Context) {
	userID, ok := auth.CurrentUserID(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"detail": "Authentication required"})
		return
	}

	summaries, err := h.chatService.ListSessions(c.Request.Context(), userID)
	if err != nil {
		slog.Error("Failed to list user sessions", "error", err)
		c.JSON(http.StatusInternalServerError, gin.H{"detail": "Unable to retrieve sessions"})
		return
	}

	out := make([]schemas.SessionSummary, len(summaries))
	for i, s := range summaries {
		out[i] = schemas.SessionSummary{
			SessionID:      s.SessionID,
			LastUpdateTime: s.LastUpdateTime,
		}
	}

	c.JSON(http.StatusOK, schemas.SessionListResponse{
		Sessions: out,
		Count:    len(out),
	})
}

// GetSessionMessages handles GET /sessions/:session_id/messages.
func (h *SessionHandler) GetSessionMessages(c *gin.Context) {
	userID, ok := auth.CurrentUserID(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"detail": "Authentication required"})
		return
	}

	sessionID := strings.TrimSpace(c.Param("session_id"))
	if sessionID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"detail": "Invalid session_id"})
		return
	}

	limit, err := parseQueryInt(c, "limit", chat.DefaultSessionMessagesLimit, 1, chat.MaxSessionMessagesLimit)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"detail": "Invalid limit"})
		return
	}
	offset, err := parseQueryInt(c, "offset", 0, 0, 1_000_000)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"detail": "Invalid offset"})
		return
	}

	messages, err := h.chatService.GetSessionMessages(c.Request.Context(), userID, sessionID, limit, offset)
	if err != nil {
		switch {
		case errors.Is(err, chat.ErrSessionNotFound):
			c.JSON(http.StatusNotFound, gin.H{"detail": "Session not found"})
		case errors.Is(err, chat.ErrResponseProtectionError):
			c.JSON(http.StatusServiceUnavailable, gin.H{"detail": "Response protection service unavailable"})
		default:
			slog.Error("Failed to retrieve session messages", "session_id", sessionID, "error", err)
			c.JSON(http.StatusInternalServerError, gin.H{"detail": "Unable to retrieve session messages"})
		}
		return
	}

	out := make([]schemas.SessionMessage, len(messages))
	for i, m := range messages {
		out[i] = schemas.SessionMessage{
			EventID:           m.EventID,
			InteractionID:     m.InteractionID,
			Role:              m.Role,
			Content:           m.Content,
			ValidatorDecision: m.ValidatorDecision,
			Timestamp:         m.Timestamp,
		}
	}

	c.JSON(http.StatusOK, schemas.SessionMessagesResponse{
		SessionID: sessionID,
		Messages:  out,
		Count:     len(out),
	})
}

func parseQueryInt(c *gin.Context, key string, defaultVal, minVal, maxVal int) (int, error) {
	raw := strings.TrimSpace(c.Query(key))
	if raw == "" {
		return defaultVal, nil
	}
	val, err := strconv.Atoi(raw)
	if err != nil || val < minVal || val > maxVal {
		return 0, strconv.ErrRange
	}
	return val, nil
}
