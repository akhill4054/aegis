import { Check, Loader2, ThumbsDown, ThumbsUp } from 'lucide-react'
import { useState, type FormEvent } from 'react'

import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { cn } from '@/lib/utils'
import type { FeedbackReasonCode, FeedbackRequest, FeedbackValue } from '@/types'

const REASON_OPTIONS: readonly { value: FeedbackReasonCode; label: string }[] = [
  { value: 'INACCURATE', label: 'Inaccurate' },
  { value: 'INCOMPLETE', label: 'Incomplete' },
  { value: 'IRRELEVANT', label: 'Irrelevant' },
  { value: 'UNHELPFUL', label: 'Unhelpful' },
  { value: 'UNSAFE', label: 'Unsafe' },
  { value: 'OTHER', label: 'Other' },
]

export interface FeedbackControlsProps {
  currentFeedback?: FeedbackValue
  onSubmit: (request: FeedbackRequest) => Promise<void>
}

export function FeedbackControls({
  currentFeedback,
  onSubmit,
}: FeedbackControlsProps) {
  const [showDetails, setShowDetails] = useState(false)
  const [reasonCode, setReasonCode] = useState<FeedbackReasonCode | undefined>()
  const [comment, setComment] = useState('')
  const [submitting, setSubmitting] = useState(false)
  const [error, setError] = useState<string | null>(null)

  const handleThumbUp = async () => {
    if (submitting) {
      return
    }
    setError(null)
    setShowDetails(false)
    setSubmitting(true)
    try {
      await onSubmit({ feedback: 'UP' })
    } catch {
      setError('Could not save feedback.')
    } finally {
      setSubmitting(false)
    }
  }

  const handleDownSubmit = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault()
    if (submitting) {
      return
    }
    setError(null)
    setSubmitting(true)
    try {
      const trimmedComment = comment.trim()
      await onSubmit({
        feedback: 'DOWN',
        ...(reasonCode ? { reason_code: reasonCode } : {}),
        ...(trimmedComment ? { comment: trimmedComment } : {}),
      })
      setShowDetails(false)
      setComment('')
      setReasonCode(undefined)
    } catch {
      setError('Could not save feedback.')
    } finally {
      setSubmitting(false)
    }
  }

  return (
    <div className="mt-2 space-y-2">
      <div className="flex items-center gap-1">
        <Button
          type="button"
          variant="ghost"
          size="icon"
          className={cn(
            'size-7',
            currentFeedback === 'UP' && 'bg-accent text-foreground',
          )}
          aria-label="Helpful response"
          aria-pressed={currentFeedback === 'UP'}
          disabled={submitting}
          onClick={() => {
            void handleThumbUp()
          }}
        >
          <ThumbsUp className="size-3.5" aria-hidden="true" />
        </Button>

        <Button
          type="button"
          variant="ghost"
          size="icon"
          className={cn(
            'size-7',
            (currentFeedback === 'DOWN' || showDetails) &&
              'bg-accent text-foreground',
          )}
          aria-label="Unhelpful response"
          aria-pressed={currentFeedback === 'DOWN'}
          disabled={submitting}
          onClick={() => {
            setError(null)
            setShowDetails((prev) => !prev)
          }}
        >
          <ThumbsDown className="size-3.5" aria-hidden="true" />
        </Button>

        {submitting && (
          <Loader2
            className="text-muted-foreground ml-1 size-3.5 animate-spin"
            aria-hidden="true"
          />
        )}

        {!submitting && currentFeedback && !showDetails && (
          <span className="text-muted-foreground ml-1 inline-flex items-center gap-1 text-xs">
            <Check className="size-3" aria-hidden="true" />
            Feedback saved
          </span>
        )}
      </div>

      {error && <p className="text-destructive text-xs">{error}</p>}

      {showDetails && (
        <form
          onSubmit={(event) => {
            void handleDownSubmit(event)
          }}
          className="border-border bg-muted/40 max-w-md space-y-2.5 rounded-lg border p-3"
        >
          <p className="text-foreground text-xs font-medium">
            What could be improved?
          </p>

          <div className="flex flex-wrap gap-1.5">
            {REASON_OPTIONS.map((option) => (
              <Button
                key={option.value}
                type="button"
                variant={reasonCode === option.value ? 'default' : 'outline'}
                size="sm"
                className="h-7 px-2.5 text-xs"
                onClick={() =>
                  setReasonCode((prev) =>
                    prev === option.value ? undefined : option.value,
                  )
                }
              >
                {option.label}
              </Button>
            ))}
          </div>

          <Input
            type="text"
            maxLength={1000}
            placeholder="Optional details..."
            value={comment}
            onChange={(e) => setComment(e.target.value)}
            className="bg-background h-8 text-xs"
          />

          <div className="flex items-center justify-end gap-2">
            <Button
              type="button"
              variant="ghost"
              size="sm"
              className="h-7 text-xs"
              disabled={submitting}
              onClick={() => {
                setShowDetails(false)
                setError(null)
              }}
            >
              Cancel
            </Button>
            <Button
              type="submit"
              size="sm"
              className="h-7 text-xs"
              disabled={submitting}
            >
              Submit
            </Button>
          </div>
        </form>
      )}
    </div>
  )
}
