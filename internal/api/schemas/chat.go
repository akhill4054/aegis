package schemas

// ChatRequest is the request payload for POST /chat.
type ChatRequest struct {
	SessionID *string `json:"session_id,omitempty"`
	Message   string  `json:"message" binding:"required"`
	Stream    bool    `json:"stream"`
}

// ChatResponse is the non-streaming response payload for POST /chat.
type ChatResponse struct {
	SessionID     string `json:"session_id"`
	InteractionID string `json:"interaction_id"`
	Response      string `json:"response"`
}

// FeedbackRequest is the request payload for PUT /chat/:interaction_id/feedback.
type FeedbackRequest struct {
	Feedback   string  `json:"feedback" binding:"required,oneof=UP DOWN"`
	ReasonCode *string `json:"reason_code,omitempty" binding:"omitempty,oneof=INACCURATE INCOMPLETE IRRELEVANT UNHELPFUL UNSAFE OTHER"`
	Comment    *string `json:"comment,omitempty" binding:"omitempty,max=1000"`
}

// FeedbackResponse is the response payload for PUT /chat/:interaction_id/feedback.
type FeedbackResponse struct {
	InteractionID string  `json:"interaction_id"`
	Feedback      string  `json:"feedback"`
	ReasonCode    *string `json:"reason_code,omitempty"`
	Comment       *string `json:"comment,omitempty"`
}
