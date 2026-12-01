import { apiFetch } from '@/lib/api-client'
import { streamSSE } from '@/lib/sse'
import type {
  ChatRequest,
  ChatStreamEvent,
  FeedbackRequest,
  FeedbackResponse,
  SessionListResponse,
  SessionMessagesResponse,
} from '@/types'

const CHAT_ENDPOINT = '/chat'
const SESSIONS_ENDPOINT = '/sessions'

export interface StreamChatOptions {
  request: Omit<ChatRequest, 'stream'>
  signal?: AbortSignal
  onEvent: (event: ChatStreamEvent) => void
}

export async function streamChat({
  request,
  signal,
  onEvent,
}: StreamChatOptions): Promise<void> {
  await streamSSE(CHAT_ENDPOINT, {
    method: 'POST',
    requiresAuth: true,
    signal,
    body: {
      ...request,
      stream: true,
    } satisfies ChatRequest,
    onMessage: ({ event, data }) => {
      const payload = JSON.parse(data) as ChatStreamEvent
      if (
        event === 'start' ||
        event === 'status' ||
        event === 'complete' ||
        event === 'error'
      ) {
        onEvent(payload)
      }
    },
  })
}

export async function submitFeedback(
  interactionId: string,
  request: FeedbackRequest,
  signal?: AbortSignal,
): Promise<FeedbackResponse> {
  return apiFetch<FeedbackResponse>(
    `${CHAT_ENDPOINT}/${encodeURIComponent(interactionId)}/feedback`,
    {
      method: 'PUT',
      requiresAuth: true,
      signal,
      body: JSON.stringify(request),
    },
  )
}

export async function listSessions(
  signal?: AbortSignal,
): Promise<SessionListResponse> {
  return apiFetch<SessionListResponse>(SESSIONS_ENDPOINT, {
    method: 'GET',
    requiresAuth: true,
    signal,
  })
}

export interface GetSessionMessagesOptions {
  limit?: number
  offset?: number
  signal?: AbortSignal
}

export async function getSessionMessages(
  sessionId: string,
  options: GetSessionMessagesOptions = {},
): Promise<SessionMessagesResponse> {
  const params = new URLSearchParams()
  if (options.limit !== undefined) {
    params.set('limit', String(options.limit))
  }
  if (options.offset !== undefined) {
    params.set('offset', String(options.offset))
  }
  const query = params.toString()
  const path = `${SESSIONS_ENDPOINT}/${encodeURIComponent(sessionId)}/messages${query ? `?${query}` : ''}`

  return apiFetch<SessionMessagesResponse>(path, {
    method: 'GET',
    requiresAuth: true,
    signal: options.signal,
  })
}
