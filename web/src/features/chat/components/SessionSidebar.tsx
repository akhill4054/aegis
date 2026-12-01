import {
  AlertCircle,
  Loader2,
  MessageSquare,
  RefreshCw,
  SquarePen,
} from 'lucide-react'

import { Button } from '@/components/ui/button'
import { cn } from '@/lib/utils'
import type { SessionSummary } from '@/types'

export interface SessionSidebarProps {
  sessions: SessionSummary[]
  activeSessionId: string | null
  isLoading: boolean
  error: string | null
  onNewSession: () => void
  onSelectSession: (sessionId: string) => void
  onRetry: () => void
}

function formatSessionLabel(sessionId: string): string {
  return sessionId.length > 12 ? `Session ${sessionId.slice(0, 8)}` : sessionId
}

function formatTimestamp(iso: string): string {
  const date = new Date(iso)
  if (Number.isNaN(date.getTime())) {
    return ''
  }
  return date.toLocaleString(undefined, {
    month: 'short',
    day: 'numeric',
    hour: '2-digit',
    minute: '2-digit',
  })
}

export function SessionSidebar({
  sessions,
  activeSessionId,
  isLoading,
  error,
  onNewSession,
  onSelectSession,
  onRetry,
}: SessionSidebarProps) {
  return (
    <aside
      aria-label="Chat sessions"
      className="border-border bg-muted/20 flex w-60 shrink-0 flex-col border-r"
    >
      <div className="border-border border-b p-3">
        <Button
          type="button"
          variant="outline"
          size="sm"
          className="w-full justify-start gap-2"
          onClick={onNewSession}
        >
          <SquarePen className="size-4" aria-hidden="true" />
          <span>New session</span>
        </Button>
      </div>

      <div className="flex-1 overflow-y-auto p-2">
        {isLoading && sessions.length === 0 && (
          <div
            role="status"
            className="text-muted-foreground flex items-center justify-center gap-2 py-8 text-xs"
          >
            <Loader2 className="size-3.5 animate-spin" aria-hidden="true" />
            <span>Loading sessions...</span>
          </div>
        )}

        {error && (
          <div className="border-destructive/30 bg-destructive/10 text-destructive m-1 space-y-2 rounded-lg border p-3 text-xs">
            <div className="flex items-start gap-2">
              <AlertCircle className="mt-0.5 size-3.5 shrink-0" aria-hidden="true" />
              <span>{error}</span>
            </div>
            <Button
              type="button"
              variant="outline"
              size="sm"
              className="h-7 w-full text-xs"
              onClick={onRetry}
            >
              <RefreshCw className="size-3" aria-hidden="true" />
              <span>Retry</span>
            </Button>
          </div>
        )}

        {!isLoading && !error && sessions.length === 0 && (
          <p className="text-muted-foreground px-3 py-8 text-center text-xs">
            No previous sessions yet.
          </p>
        )}

        <ul className="space-y-1">
          {sessions.map((session) => {
            const isActive = session.session_id === activeSessionId
            const timestamp = formatTimestamp(session.last_update_time)
            return (
              <li key={session.session_id}>
                <button
                  type="button"
                  onClick={() => onSelectSession(session.session_id)}
                  aria-current={isActive ? 'true' : undefined}
                  className={cn(
                    'hover:bg-muted flex w-full items-start gap-2.5 rounded-lg px-2.5 py-2 text-left transition-colors',
                    isActive && 'bg-muted text-foreground font-medium',
                    !isActive && 'text-muted-foreground',
                  )}
                >
                  <MessageSquare
                    className="mt-0.5 size-3.5 shrink-0"
                    aria-hidden="true"
                  />
                  <span className="min-w-0 flex-1">
                    <span className="block truncate text-xs">
                      {formatSessionLabel(session.session_id)}
                    </span>
                    {timestamp && (
                      <span className="text-muted-foreground block truncate text-[11px] font-normal">
                        {timestamp}
                      </span>
                    )}
                  </span>
                </button>
              </li>
            )
          })}
        </ul>
      </div>
    </aside>
  )
}
