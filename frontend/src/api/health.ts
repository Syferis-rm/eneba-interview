import { apiGet } from './client'

/** Mirrors backend/internal/health.Response */
export type Health = {
  status: 'ok' | 'degraded'
  database: 'ok' | 'unreachable'
}

export const getHealth = (signal?: AbortSignal) => apiGet<Health>('/healthz', signal)
