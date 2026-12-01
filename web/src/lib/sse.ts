import {
  buildApiUrl,
  fetchWithAuthRetry,
  parseApiError,
} from '@/lib/api-client'

export interface RawSSEMessage {
  event: string
  data: string
}

export interface StreamSSERequestOptions {
  method?: 'GET' | 'POST'
  body?: unknown
  headers?: HeadersInit
  signal?: AbortSignal
  requiresAuth?: boolean
  onMessage: (message: RawSSEMessage) => void
}

function parseSSEBlock(block: string): RawSSEMessage | null {
  let event = 'message'
  const dataLines: string[] = []

  for (const rawLine of block.split(/\r?\n/)) {
    if (rawLine.length === 0 || rawLine.startsWith(':')) {
      continue
    }

    const separatorIndex = rawLine.indexOf(':')
    const field = separatorIndex === -1 ? rawLine : rawLine.slice(0, separatorIndex)
    let value = separatorIndex === -1 ? '' : rawLine.slice(separatorIndex + 1)
    if (value.startsWith(' ')) {
      value = value.slice(1)
    }

    if (field === 'event') {
      event = value
    } else if (field === 'data') {
      dataLines.push(value)
    }
  }

  if (dataLines.length === 0) {
    return null
  }

  return {
    event,
    data: dataLines.join('\n'),
  }
}

/**
 * Streams Server-Sent Events using native Fetch and ReadableStream.
 * Supports POST requests with Authorization headers and refreshes/retries
 * once on a 401 returned before stream headers are opened.
 */
export async function streamSSE(
  path: string,
  options: StreamSSERequestOptions,
): Promise<void> {
  const {
    method = 'POST',
    body,
    headers: initHeaders,
    signal,
    requiresAuth = false,
    onMessage,
  } = options

  const headers = new Headers(initHeaders)
  headers.set('Accept', 'text/event-stream')
  if (body !== undefined && !headers.has('Content-Type')) {
    headers.set('Content-Type', 'application/json')
  }

  const response = await fetchWithAuthRetry(
    buildApiUrl(path),
    {
      method,
      headers,
      body: body !== undefined ? JSON.stringify(body) : undefined,
      signal,
    },
    requiresAuth,
  )

  if (!response.ok) {
    throw await parseApiError(response)
  }

  const contentType = response.headers.get('content-type') ?? ''
  if (!contentType.includes('text/event-stream')) {
    throw new Error(`Expected text/event-stream response, received "${contentType}"`)
  }

  if (!response.body) {
    throw new Error('Streaming response body is unavailable')
  }

  const reader = response.body.getReader()
  const decoder = new TextDecoder()
  let buffer = ''

  try {
    while (true) {
      const { value, done } = await reader.read()
      if (done) {
        break
      }

      buffer += decoder.decode(value, { stream: true })
      const blocks = buffer.split(/\r?\n\r?\n/)
      buffer = blocks.pop() ?? ''

      for (const block of blocks) {
        const message = parseSSEBlock(block)
        if (message) {
          onMessage(message)
        }
      }
    }

    buffer += decoder.decode()
    if (buffer.trim().length > 0) {
      const trailingMessage = parseSSEBlock(buffer)
      if (trailingMessage) {
        onMessage(trailingMessage)
      }
    }
  } finally {
    reader.releaseLock()
  }
}
