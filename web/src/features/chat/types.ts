import type { ChatStage, FeedbackValue } from '@/types'

export type ChatMessageRole = 'user' | 'assistant'
export type ChatMessageStatus = 'streaming' | 'complete' | 'error' | 'stopped'

export interface ChatMessage {
  id: string
  role: ChatMessageRole
  content: string
  interactionId?: string
  status: ChatMessageStatus
  stage?: ChatStage
  stageMessage?: string
  error?: string
  feedback?: FeedbackValue
}
