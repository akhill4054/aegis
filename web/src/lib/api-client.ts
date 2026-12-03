import { env } from '@/lib/env'
import type { ApiErrorPayload } from '@/types'

export type AuthTokenProvider = (options?: {
  forceRefresh?: boolean
}) => Promise<string | null> | string | null

export type UnauthorizedHandler = () => Promise<void> | void

let authTokenProvider: AuthTokenProvider | null = null
let unauthorizedHandler: UnauthorizedHandler | null = null

/**
 * Registers a provider that supplies a Firebase ID token for authenticated
 * Go/Gin backend endpoints. Supports forced refresh on 401 retries.
 */
export function setAuthTokenProvider(provider: AuthTokenProvider | null): void {
  authTokenProvider = provider
}

/**
 * Registers a handler invoked when an authenticated request remains
 * unauthorized (401) even after attempting a token refresh.
 */
export function setUnauthorizedHandler(handler: UnauthorizedHandler | null): void {
  unauthorizedHandler = handler
}

export class ApiError extends Error {
  readonly status: number
  readonly detail: string

  constructor(status: number, detail: string) {
    super(detail)
    this.name = 'ApiError'
    this.status = status
    this.detail = detail
  }
}

export function buildApiUrl(path: string): string {
  const normalizedPath = path.startsWith('/') ? path : `/${path}`
  return `${env.apiBaseUrl}${normalizedPath}`
}

export async function buildRequestHeaders(
  init?: HeadersInit,
  options?: { requiresAuth?: boolean; forceRefresh?: boolean },
): Promise<Headers> {
  const headers = new Headers(init)

  if (options?.requiresAuth && authTokenProvider) {
    if (options.forceRefresh || !headers.has('Authorization')) {
      const token = await authTokenProvider({
        forceRefresh: options.forceRefresh,
      })
      if (token) {
        headers.set('Authorization', `Bearer ${token}`)
      }
    }
  }

  return headers
}

/**
 * Executes a fetch request against an authenticated endpoint, refreshing the
 * Firebase ID token and retrying once if the backend responds with 401.
 * Calls the registered unauthorized handler when auth cannot be recovered.
 */
export async function fetchWithAuthRetry(
  url: string,
  init: RequestInit,
  requiresAuth: boolean,
): Promise<Response> {
  const initialHeaders = await buildRequestHeaders(init.headers, {
    requiresAuth,
  })
  const response = await fetch(url, {
    ...init,
    headers: initialHeaders,
  })

  if (response.status !== 401 || !requiresAuth) {
    return response
  }

  if (authTokenProvider) {
    const refreshedToken = await authTokenProvider({ forceRefresh: true })
    if (refreshedToken) {
      const retryHeaders = new Headers(init.headers)
      retryHeaders.set('Authorization', `Bearer ${refreshedToken}`)
      const retryResponse = await fetch(url, {
        ...init,
        headers: retryHeaders,
      })
      if (retryResponse.status !== 401) {
        return retryResponse
      }
      if (unauthorizedHandler) {
        await unauthorizedHandler()
      }
      return retryResponse
    }
  }

  if (unauthorizedHandler) {
    await unauthorizedHandler()
  }
  return response
}

export async function parseApiError(response: Response): Promise<ApiError> {
  const contentType = response.headers.get('content-type') ?? ''

  if (contentType.includes('application/json')) {
    try {
      const payload = (await response.json()) as ApiErrorPayload
      if (typeof payload.detail === 'string' && payload.detail.length > 0) {
        return new ApiError(response.status, payload.detail)
      }
    } catch {
      // Fall through to status text when JSON body cannot be parsed.
    }
  }

  return new ApiError(
    response.status,
    response.statusText || `Request failed with status ${response.status}`,
  )
}

export interface ApiRequestOptions extends RequestInit {
  requiresAuth?: boolean
}

export async function apiFetch<T>(
  path: string,
  options: ApiRequestOptions = {},
): Promise<T> {
  const { requiresAuth = false, headers: initHeaders, body, ...rest } = options
  const headers = new Headers(initHeaders)

  if (body !== undefined && typeof body === 'string' && !headers.has('Content-Type')) {
    headers.set('Content-Type', 'application/json')
  }

  const response = await fetchWithAuthRetry(
    buildApiUrl(path),
    {
      ...rest,
      headers,
      body,
    },
    requiresAuth,
  )

  if (!response.ok) {
    throw await parseApiError(response)
  }

  if (response.status === 204) {
    return undefined as T
  }

  return (await response.json()) as T
}
