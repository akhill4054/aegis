import { apiFetch } from '@/lib/api-client'
import { streamSSE } from '@/lib/sse'
import type {
  ChatRequest,
  ChatStreamEvent,
  FeedbackRequest,
  FeedbackResponse,
} from '@/types'

const CHAT_ENDPOINT = '/chat'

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
