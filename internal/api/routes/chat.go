package routes

import (
	"errors"
	"fmt"
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"aegis/internal/api"
	"aegis/internal/api/dependencies"
	"aegis/internal/api/schemas"
	"aegis/internal/chat"
	"aegis/internal/platform/audit"
)

// ChatHandler serves authenticated chat and feedback endpoints.
type ChatHandler struct {
	chatService *chat.ChatService
}

// NewChatHandler creates a ChatHandler backed by chatService.
func NewChatHandler(chatService *chat.ChatService) *ChatHandler {
	return &ChatHandler{chatService: chatService}
}

// RegisterChatRoutes mounts chat endpoints on the provided (protected) router group.
func RegisterChatRoutes(group *gin.RouterGroup, chatService *chat.ChatService) {
	h := NewChatHandler(chatService)
	group.POST("/chat", h.Chat)
	group.PUT("/chat/:interaction_id/feedback", h.SubmitFeedback)
}

// Chat handles POST /chat for both JSON and SSE streaming responses.
func (h *ChatHandler) Chat(c *gin.Context) {
	userID, ok := dependencies.CurrentUserID(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"detail": "Authentication required"})
		return
	}

	var req schemas.ChatRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"detail": "Invalid request"})
		return
	}

	sessionID := ""
	if req.SessionID != nil {
		sessionID = *req.SessionID
	}

	if req.Stream {
		h.handleStream(c, userID, sessionID, req.Message)
		return
	}

	result, err := h.chatService.Chat(c.Request.Context(), userID, sessionID, req.Message)
	if err != nil {
		writeChatError(c, err)
		return
	}

	c.JSON(http.StatusOK, schemas.ChatResponse{
		SessionID:     result.SessionID,
		InteractionID: result.InteractionID,
		Response:      result.Response,
	})
}

func (h *ChatHandler) handleStream(c *gin.Context, userID, sessionID, message string) {
	flusher, ok := c.Writer.(http.Flusher)
	if !ok {
		c.JSON(http.StatusInternalServerError, gin.H{"detail": "Streaming unsupported"})
		return
	}

	headersWritten := false
	writeFrame := func(frame string) error {
		if !headersWritten {
			api.WriteSSEHeaders(c)
			c.Status(http.StatusOK)
			headersWritten = true
		}
		if _, err := fmt.Fprint(c.Writer, frame); err != nil {
			return err
		}
		flusher.Flush()
		return nil
	}

	err := h.chatService.StreamChat(c.Request.Context(), userID, sessionID, message, func(evt chat.ChatStreamEvent) error {
		var (
			frame    string
			frameErr error
		)
		switch evt.Type {
		case "start":
			frame, frameErr = api.FormatSSEEvent("start", map[string]any{
				"event":          "start",
				"session_id":     evt.SessionID,
				"interaction_id": evt.InteractionID,
			})
		case "status":
			frame, frameErr = api.FormatStatusEvent(evt.SessionID, evt.InteractionID, evt.Stage)
		case "complete":
			frame, frameErr = api.FormatSSEEvent("complete", map[string]any{
				"event":          "complete",
				"session_id":     evt.SessionID,
				"interaction_id": evt.InteractionID,
				"response":       evt.Response,
			})
		case "error":
			frame, frameErr = api.FormatErrorEvent(evt.SessionID, evt.InteractionID, evt.ErrorCode, evt.ErrorMessage)
		default:
			return nil
		}
		if frameErr != nil {
			return frameErr
		}
		return writeFrame(frame)
	})

	if err != nil && !headersWritten {
		writeChatError(c, err)
	} else if err != nil {
		slog.Error("[Chat API] Stream processing failed", "error", err)
	}
}

// SubmitFeedback handles PUT /chat/:interaction_id/feedback.
func (h *ChatHandler) SubmitFeedback(c *gin.Context) {
	userID, ok := dependencies.CurrentUserID(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"detail": "Authentication required"})
		return
	}

	interactionID := c.Param("interaction_id")
	if _, err := uuid.Parse(interactionID); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"detail": "Invalid interaction_id"})
		return
	}

	var req schemas.FeedbackRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"detail": "Invalid request"})
		return
	}

	if err := h.chatService.SubmitFeedback(c.Request.Context(), audit.FeedbackParams{
		InteractionID: interactionID,
		UserRef:       userID,
		Feedback:      req.Feedback,
		ReasonCode:    req.ReasonCode,
		Comment:       req.Comment,
	}); err != nil {
		if errors.Is(err, audit.ErrNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"detail": "Interaction not found"})
			return
		}
		slog.Error("[Chat API] Feedback submission failed", "interaction_id", interactionID, "error", err)
		c.JSON(http.StatusInternalServerError, gin.H{"detail": "Unable to submit feedback"})
		return
	}

	c.JSON(http.StatusOK, schemas.FeedbackResponse{
		InteractionID: interactionID,
		Feedback:      req.Feedback,
		ReasonCode:    req.ReasonCode,
		Comment:       req.Comment,
	})
}

func writeChatError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, chat.ErrSessionNotFound):
		c.JSON(http.StatusNotFound, gin.H{"detail": "Session not found"})
	case errors.Is(err, chat.ErrProtectionUnavailable):
		c.JSON(http.StatusServiceUnavailable, gin.H{"detail": "Protection service unavailable"})
	case errors.Is(err, chat.ErrResponseProtectionError):
		c.JSON(http.StatusServiceUnavailable, gin.H{"detail": "Response protection service unavailable"})
	default:
		slog.Error("[Chat API] Request processing failed", "error", err)
		c.JSON(http.StatusInternalServerError, gin.H{"detail": "Unable to process request"})
	}
}
