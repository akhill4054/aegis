export interface ApiErrorPayload {
  detail?: string
}

export interface HealthResponse {
  status: string
}

export interface ChatRequest {
  session_id?: string
  message: string
  stream: boolean
}

export interface ChatResponse {
  session_id: string
  interaction_id: string
  response: string
}

export type ChatStage =
  | 'tokenizing'
  | 'generating'
  | 'searching'
  | 'validating'
  | 'revising'
  | 'detokenizing'

export interface ChatStreamStartEvent {
  event: 'start'
  session_id: string
  interaction_id: string
}

export interface ChatStreamStatusEvent {
  event: 'status'
  session_id: string
  interaction_id: string
  stage: ChatStage
  message: string
}

export interface ChatStreamCompleteEvent {
  event: 'complete'
  session_id: string
  interaction_id: string
  response: string
}

export interface ChatStreamErrorEvent {
  event: 'error'
  session_id: string
  interaction_id: string
  code: string
  message: string
}

export type ChatStreamEvent =
  | ChatStreamStartEvent
  | ChatStreamStatusEvent
  | ChatStreamCompleteEvent
  | ChatStreamErrorEvent

export type FeedbackValue = 'UP' | 'DOWN'

export type FeedbackReasonCode =
  | 'INACCURATE'
  | 'INCOMPLETE'
  | 'IRRELEVANT'
  | 'UNHELPFUL'
  | 'UNSAFE'
  | 'OTHER'

export interface FeedbackRequest {
  feedback: FeedbackValue
  reason_code?: FeedbackReasonCode
  comment?: string
}

export interface FeedbackResponse {
  interaction_id: string
  feedback: FeedbackValue
  reason_code?: FeedbackReasonCode
  comment?: string
}

export interface SessionSummary {
  session_id: string
  last_update_time: string
}

export interface SessionListResponse {
  sessions: SessionSummary[]
  count: number
}

export interface SessionMessage {
  event_id: string
  interaction_id?: string
  role: 'user' | 'assistant'
  content: string
  validator_decision?: string
  timestamp: string
}

export interface SessionMessagesResponse {
  session_id: string
  messages: SessionMessage[]
  count: number
}
