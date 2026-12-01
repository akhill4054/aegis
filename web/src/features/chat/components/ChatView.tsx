import {
  AlertCircle,
  Loader2,
  Send,
  ShieldCheck,
  Square,
} from 'lucide-react'
import {
  useEffect,
  useRef,
  useState,
  type FormEvent,
  type KeyboardEvent,
} from 'react'

import { Button } from '@/components/ui/button'
import { FeedbackControls } from './FeedbackControls'
import { SessionSidebar } from './SessionSidebar'
import { useChat } from '../useChat'

const SUGGESTED_PROMPTS = [
  'What documents are required for KYC verification?',
  'When is periodic KYC re-verification required?',
  'Calculate EMI for a ₹10,00,000 loan at 8.5% for 5 years.',
] as const

export function ChatView() {
  const {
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
  } = useChat()
  const [draft, setDraft] = useState('')
  const messagesEndRef = useRef<HTMLDivElement | null>(null)
  const textareaRef = useRef<HTMLTextAreaElement | null>(null)

  useEffect(() => {
    messagesEndRef.current?.scrollIntoView({ behavior: 'smooth' })
  }, [messages])

  const resizeTextarea = (element: HTMLTextAreaElement) => {
    element.style.height = 'auto'
    element.style.height = `${Math.min(element.scrollHeight, 160)}px`
  }

  const handleSubmit = async (event?: FormEvent<HTMLFormElement>) => {
    event?.preventDefault()
    if (!draft.trim() || isStreaming || isLoadingMessages) {
      return
    }
    const text = draft
    setDraft('')
    if (textareaRef.current) {
      textareaRef.current.style.height = 'auto'
    }
    await sendMessage(text)
    textareaRef.current?.focus()
  }

  const handleKeyDown = (event: KeyboardEvent<HTMLTextAreaElement>) => {
    if (event.key === 'Enter' && !event.shiftKey) {
      event.preventDefault()
      void handleSubmit()
    }
  }

  return (
    <div className="flex min-h-0 flex-1">
      <SessionSidebar
        sessions={sessions}
        activeSessionId={sessionId}
        isLoading={isLoadingSessions}
        error={sessionsError}
        onNewSession={startNewChat}
        onSelectSession={(id) => {
          void selectSession(id)
        }}
        onRetry={() => {
          void refreshSessions()
        }}
      />

      <div className="flex min-h-0 min-w-0 flex-1 flex-col">
        <div className="flex-1 overflow-y-auto px-6 py-6">
          <div className="mx-auto flex w-full max-w-3xl flex-col gap-6">
            {isLoadingMessages ? (
              <div
                role="status"
                className="text-muted-foreground flex items-center justify-center gap-2 py-20 text-sm"
              >
                <Loader2 className="size-4 animate-spin" aria-hidden="true" />
                <span>Loading messages...</span>
              </div>
            ) : historyError ? (
              <div
                role="alert"
                className="border-destructive/30 bg-destructive/10 text-destructive flex items-start gap-2 rounded-lg border px-4 py-3 text-sm"
              >
                <AlertCircle
                  className="mt-0.5 size-4 shrink-0"
                  aria-hidden="true"
                />
                <span>{historyError}</span>
              </div>
            ) : messages.length === 0 ? (
              <div className="flex flex-col items-center justify-center gap-6 py-16 text-center">
                <div className="bg-muted flex size-12 items-center justify-center rounded-full">
                  <ShieldCheck className="text-primary size-6" aria-hidden="true" />
                </div>
                <div className="space-y-1.5">
                  <h2 className="text-lg font-semibold tracking-tight">
                    How can I help you today?
                  </h2>
                  <p className="text-muted-foreground max-w-md text-sm">
                    Ask about banking policies, compliance requirements, or loan
                    calculations.
                  </p>
                </div>
                <div className="flex flex-wrap justify-center gap-2">
                  {SUGGESTED_PROMPTS.map((prompt) => (
                    <Button
                      key={prompt}
                      type="button"
                      variant="outline"
                      size="sm"
                      className="h-auto py-2 text-left text-xs font-normal"
                      onClick={() => {
                        void sendMessage(prompt)
                      }}
                    >
                      {prompt}
                    </Button>
                  ))}
                </div>
              </div>
            ) : (
              messages.map((message) => {
                if (message.role === 'user') {
                  return (
                    <div key={message.id} className="flex justify-end">
                      <div className="bg-primary text-primary-foreground max-w-[85%] rounded-2xl rounded-br-sm px-4 py-2.5 text-sm leading-relaxed whitespace-pre-wrap">
                        {message.content}
                      </div>
                    </div>
                  )
                }

                return (
                  <div key={message.id} className="flex items-start gap-3">
                    <div className="bg-muted border-border mt-0.5 flex size-8 shrink-0 items-center justify-center rounded-full border">
                      <ShieldCheck
                        className="text-primary size-4"
                        aria-hidden="true"
                      />
                    </div>

                    <div className="min-w-0 flex-1 space-y-1">
                      {message.status === 'streaming' && (
                        <div
                          role="status"
                          className="text-muted-foreground inline-flex items-center gap-2 py-1.5 text-sm"
                        >
                          <Loader2
                            className="size-4 animate-spin"
                            aria-hidden="true"
                          />
                          <span>{message.stageMessage || 'Working...'}</span>
                        </div>
                      )}

                      {message.status === 'complete' && (
                        <>
                          <div className="text-foreground text-sm leading-relaxed whitespace-pre-wrap">
                            {message.content}
                          </div>
                          {message.interactionId && (
                            <FeedbackControls
                              currentFeedback={message.feedback}
                              onSubmit={(request) =>
                                sendFeedback(
                                  message.id,
                                  message.interactionId!,
                                  request,
                                )
                              }
                            />
                          )}
                        </>
                      )}

                      {message.status === 'error' && (
                        <div
                          role="alert"
                          className="border-destructive/30 bg-destructive/10 text-destructive flex items-start gap-2 rounded-lg border px-3.5 py-2.5 text-sm"
                        >
                          <AlertCircle
                            className="mt-0.5 size-4 shrink-0"
                            aria-hidden="true"
                          />
                          <span>
                            {message.error || 'Unable to process your request.'}
                          </span>
                        </div>
                      )}

                      {message.status === 'stopped' && (
                        <p className="text-muted-foreground py-1 text-sm italic">
                          Response stopped.
                        </p>
                      )}
                    </div>
                  </div>
                )
              })
            )}
            <div ref={messagesEndRef} />
          </div>
        </div>

        <div className="border-border bg-background border-t px-6 py-4">
          <form
            onSubmit={(event) => {
              void handleSubmit(event)
            }}
            className="mx-auto flex w-full max-w-3xl items-end gap-2"
          >
            <textarea
              ref={textareaRef}
              rows={1}
              placeholder="Ask a question..."
              aria-label="Message"
              value={draft}
              onChange={(event) => {
                setDraft(event.target.value)
                resizeTextarea(event.target)
              }}
              onKeyDown={handleKeyDown}
              disabled={isStreaming || isLoadingMessages}
              className="border-input placeholder:text-muted-foreground focus-visible:border-ring focus-visible:ring-ring/50 max-h-40 min-h-10 flex-1 resize-none rounded-lg border bg-transparent px-3.5 py-2.5 text-sm shadow-xs outline-none focus-visible:ring-[3px] disabled:cursor-not-allowed disabled:opacity-50"
            />

            {isStreaming ? (
              <Button
                type="button"
                variant="outline"
                size="icon"
                className="size-10 shrink-0"
                aria-label="Stop response"
                onClick={stopStreaming}
              >
                <Square className="size-4 fill-current" aria-hidden="true" />
              </Button>
            ) : (
              <Button
                type="submit"
                size="icon"
                className="size-10 shrink-0"
                aria-label="Send message"
                disabled={!draft.trim() || isLoadingMessages}
              >
                <Send className="size-4" aria-hidden="true" />
              </Button>
            )}
          </form>
        </div>
      </div>
    </div>
  )
}
