import { useCallback, useEffect, useRef, useState } from 'react'

import { ApiError } from '@/lib/api-client'
import type { FeedbackRequest, SessionSummary } from '@/types'
import { getSessionMessages, listSessions, streamChat, submitFeedback } from './api'
import type { ChatMessage } from './types'

function createMessageId(): string {
  if (typeof crypto !== 'undefined' && typeof crypto.randomUUID === 'function') {
    return crypto.randomUUID()
  }
  return `${Date.now()}-${Math.random().toString(36).slice(2)}`
}

function getErrorMessage(err: unknown, fallback: string): string {
  if (err instanceof ApiError) {
    return err.detail
  }
  if (err instanceof Error) {
    return err.message
  }
  return fallback
}

export function useChat() {
  const [sessions, setSessions] = useState<SessionSummary[]>([])
  const [messages, setMessages] = useState<ChatMessage[]>([])
  const [sessionId, setSessionId] = useState<string | null>(null)
  const [isStreaming, setIsStreaming] = useState(false)
  const [isLoadingSessions, setIsLoadingSessions] = useState(false)
  const [isLoadingMessages, setIsLoadingMessages] = useState(false)
  const [sessionsError, setSessionsError] = useState<string | null>(null)
  const [historyError, setHistoryError] = useState<string | null>(null)

  const streamAbortRef = useRef<AbortController | null>(null)
  const historyAbortRef = useRef<AbortController | null>(null)
  const sessionsAbortRef = useRef<AbortController | null>(null)

  const refreshSessions = useCallback(async () => {
    sessionsAbortRef.current?.abort()
    const controller = new AbortController()
    sessionsAbortRef.current = controller

    setIsLoadingSessions(true)
    setSessionsError(null)
    try {
      const response = await listSessions(controller.signal)
      if (!controller.signal.aborted) {
        setSessions(response.sessions)
      }
    } catch (err) {
      if (controller.signal.aborted) {
        return
      }
      setSessionsError(getErrorMessage(err, 'Unable to load sessions.'))
    } finally {
      if (sessionsAbortRef.current === controller) {
        sessionsAbortRef.current = null
        setIsLoadingSessions(false)
      }
    }
  }, [])

  useEffect(() => {
    void refreshSessions()
    return () => {
      streamAbortRef.current?.abort()
      historyAbortRef.current?.abort()
      sessionsAbortRef.current?.abort()
    }
  }, [refreshSessions])

  const selectSession = useCallback(
    async (targetSessionId: string) => {
      if (targetSessionId === sessionId && !historyError) {
        return
      }

      streamAbortRef.current?.abort()
      streamAbortRef.current = null
      historyAbortRef.current?.abort()

      const controller = new AbortController()
      historyAbortRef.current = controller

      setIsStreaming(false)
      setSessionId(targetSessionId)
      setMessages([])
      setHistoryError(null)
      setIsLoadingMessages(true)

      try {
        const response = await getSessionMessages(targetSessionId, {
          signal: controller.signal,
        })
        if (controller.signal.aborted) {
          return
        }
        setMessages(
          response.messages.map((msg) => ({
            id: msg.event_id || createMessageId(),
            role: msg.role,
            content: msg.content,
            interactionId: msg.interaction_id,
            status: 'complete',
          })),
        )
      } catch (err) {
        if (controller.signal.aborted) {
          return
        }
        setHistoryError(
          getErrorMessage(err, 'Unable to load session messages.'),
        )
      } finally {
        if (historyAbortRef.current === controller) {
          historyAbortRef.current = null
          setIsLoadingMessages(false)
        }
      }
    },
    [historyError, sessionId],
  )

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
      if (!content || isStreaming || isLoadingMessages) {
        return
      }

      setHistoryError(null)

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
      streamAbortRef.current = controller
      let receivedTerminalEvent = false
      let activeSessionId = sessionId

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
                activeSessionId = evt.session_id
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
                activeSessionId = evt.session_id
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

        if (activeSessionId && !controller.signal.aborted) {
          void refreshSessions()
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

        updateAssistantMessage(assistantId, (msg) => ({
          ...msg,
          status: 'error',
          stage: undefined,
          stageMessage: undefined,
          error: getErrorMessage(
            err,
            'Unable to send your message. Please try again.',
          ),
        }))
      } finally {
        if (streamAbortRef.current === controller) {
          streamAbortRef.current = null
        }
        setIsStreaming(false)
      }
    },
    [isLoadingMessages, isStreaming, refreshSessions, sessionId, updateAssistantMessage],
  )

  const stopStreaming = useCallback(() => {
    streamAbortRef.current?.abort()
  }, [])

  const startNewChat = useCallback(() => {
    streamAbortRef.current?.abort()
    streamAbortRef.current = null
    historyAbortRef.current?.abort()
    historyAbortRef.current = null
    setMessages([])
    setSessionId(null)
    setHistoryError(null)
    setIsLoadingMessages(false)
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
    sessions,
    sessionId,
    messages,
    isStreaming,
    isLoadingSessions,
    isLoadingMessages,
    sessionsError,
    historyError,
    refreshSessions,
    selectSession,
    sendMessage,
    stopStreaming,
    startNewChat,
    sendFeedback,
  }
}
