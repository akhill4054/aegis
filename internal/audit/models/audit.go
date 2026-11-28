package models

// StartParams holds fields recorded when an interaction begins.
type StartParams struct {
	InteractionID string
	SessionID     *string
	UserRef       *string
	RawPrompt     *string
}

// CompleteParams holds fields recorded when an interaction succeeds.
type CompleteParams struct {
	InteractionID     string
	SessionID         *string
	SanitizedPrompt   string
	SanitizedResponse string
	RawResponse       *string
	ValidatorDecision string
	RetryCount        int
	LatencyMS         int64
	StageLatenciesMS  map[string]int64
}

// FailParams holds fields recorded when an interaction fails.
type FailParams struct {
	InteractionID     string
	SessionID         *string
	SanitizedPrompt   *string
	SanitizedResponse *string
	RawResponse       *string
	ValidatorDecision *string
	RetryCount        int
	LatencyMS         *int64
	StageLatenciesMS  map[string]int64
	ErrorStage        *string
	ErrorCode         *string
	ErrorType         *string
	ErrorMessage      *string
}

// FeedbackParams holds fields for submitting user feedback on an interaction.
type FeedbackParams struct {
	InteractionID string
	UserRef       string
	Feedback      string
	ReasonCode    *string
	Comment       *string
}
