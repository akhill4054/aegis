import { useCallback, useEffect, useRef, useState } from 'react'

import { ApiError } from '@/lib/api-client'
import type { FeedbackRequest } from '@/types'
import { streamChat, submitFeedback } from './api'
import type { ChatMessage } from './types'

function createMessageId(): string {
  if (typeof crypto !== 'undefined' && typeof crypto.randomUUID === 'function') {
    return crypto.randomUUID()
  }
  return `${Date.now()}-${Math.random().toString(36).slice(2)}`
}

export function useChat() {
  const [messages, setMessages] = useState<ChatMessage[]>([])
  const [sessionId, setSessionId] = useState<string | null>(null)
  const [isStreaming, setIsStreaming] = useState(false)
  const abortControllerRef = useRef<AbortController | null>(null)

  useEffect(() => {
    return () => {
      abortControllerRef.current?.abort()
    }
  }, [])

  const updateAssistantMessage = useCallback(
    (assistantId: string, updater: (msg: ChatMessage) => ChatMessage) => {
      setMessages((prev) =>
        prev.map((msg) => (msg.id === assistantId ? updater(msg) : msg)),
      )
    },
    [],
  )

  const sendMessage = useCallback(
    async (rawText: string) => {
      const content = rawText.trim()
      if (!content || isStreaming) {
        return
      }

      const userMessage: ChatMessage = {
        id: createMessageId(),
        role: 'user',
        content,
        status: 'complete',
      }
      const assistantId = createMessageId()
      const assistantPlaceholder: ChatMessage = {
        id: assistantId,
        role: 'assistant',
        content: '',
        status: 'streaming',
        stageMessage: 'Connecting...',
      }

      setMessages((prev) => [...prev, userMessage, assistantPlaceholder])
      setIsStreaming(true)

      const controller = new AbortController()
      abortControllerRef.current = controller
      let receivedTerminalEvent = false

      try {
        await streamChat({
          request: {
            message: content,
            ...(sessionId ? { session_id: sessionId } : {}),
          },
          signal: controller.signal,
          onEvent: (evt) => {
            switch (evt.event) {
              case 'start':
                setSessionId(evt.session_id)
                updateAssistantMessage(assistantId, (msg) => ({
                  ...msg,
                  interactionId: evt.interaction_id,
                }))
                break
              case 'status':
                updateAssistantMessage(assistantId, (msg) => ({
                  ...msg,
                  interactionId: evt.interaction_id,
                  stage: evt.stage,
                  stageMessage: evt.message || 'Working on your request...',
                }))
                break
              case 'complete':
                receivedTerminalEvent = true
                setSessionId(evt.session_id)
                updateAssistantMessage(assistantId, (msg) => ({
                  ...msg,
                  interactionId: evt.interaction_id,
                  content: evt.response,
                  status: 'complete',
                  stage: undefined,
                  stageMessage: undefined,
                  error: undefined,
                }))
                break
              case 'error':
                receivedTerminalEvent = true
                updateAssistantMessage(assistantId, (msg) => ({
                  ...msg,
                  interactionId: evt.interaction_id,
                  status: 'error',
                  stage: undefined,
                  stageMessage: undefined,
                  error: evt.message || 'Unable to process your request.',
                }))
                break
            }
          },
        })

        if (!receivedTerminalEvent && !controller.signal.aborted) {
          updateAssistantMessage(assistantId, (msg) => ({
            ...msg,
            status: 'error',
            stage: undefined,
            stageMessage: undefined,
            error: 'The response ended unexpectedly. Please try again.',
          }))
        }
      } catch (err) {
        if (controller.signal.aborted) {
          updateAssistantMessage(assistantId, (msg) => ({
            ...msg,
            status: 'stopped',
            stage: undefined,
            stageMessage: undefined,
          }))
          return
        }

        const errorMessage =
          err instanceof ApiError
            ? err.detail
            : err instanceof Error
              ? err.message
              : 'Unable to send your message. Please try again.'

        updateAssistantMessage(assistantId, (msg) => ({
          ...msg,
          status: 'error',
          stage: undefined,
          stageMessage: undefined,
          error: errorMessage,
        }))
      } finally {
        if (abortControllerRef.current === controller) {
          abortControllerRef.current = null
        }
        setIsStreaming(false)
      }
    },
    [isStreaming, sessionId, updateAssistantMessage],
  )

  const stopStreaming = useCallback(() => {
    abortControllerRef.current?.abort()
  }, [])

  const startNewChat = useCallback(() => {
    abortControllerRef.current?.abort()
    abortControllerRef.current = null
    setMessages([])
    setSessionId(null)
    setIsStreaming(false)
  }, [])

  const sendFeedback = useCallback(
    async (messageId: string, interactionId: string, request: FeedbackRequest) => {
      const response = await submitFeedback(interactionId, request)
      setMessages((prev) =>
        prev.map((msg) =>
          msg.id === messageId ? { ...msg, feedback: response.feedback } : msg,
        ),
      )
    },
    [],
  )

  return {
    messages,
    isStreaming,
    sendMessage,
    stopStreaming,
    startNewChat,
    sendFeedback,
  }
}
