import { useQuery } from '@tanstack/react-query'

import { apiFetch } from '@/lib/api-client'
import type { HealthResponse } from '@/types'

export const healthQueryKey = ['health'] as const

export function useHealthCheck() {
  return useQuery({
    queryKey: healthQueryKey,
    queryFn: ({ signal }) => apiFetch<HealthResponse>('/health', { signal }),
    staleTime: 60_000,
  })
}
