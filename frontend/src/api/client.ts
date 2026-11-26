// Thin typed wrapper around fetch. Every request goes to the same origin
// (/api/v1/...): Vite's proxy in dev, Vercel's rewrite in production.

const BASE = '/api/v1'

/** Matches the backend's httpx.ErrorBody: {"error": {"code", "message"}} */
export class ApiError extends Error {
  readonly status: number
  readonly code: string

  constructor(status: number, code: string, message: string) {
    super(message)
    this.status = status
    this.code = code
  }
}

export async function apiGet<T>(path: string, signal?: AbortSignal): Promise<T> {
  const res = await fetch(BASE + path, {
    signal,
    // Send the session cookie (used from day 4); same-origin so this is safe.
    credentials: 'same-origin',
    headers: { Accept: 'application/json' },
  })
  return parse<T>(res)
}

async function parse<T>(res: Response): Promise<T> {
  const body: unknown = await res.json().catch(() => null)
  if (!res.ok) {
    const err = (body as { error?: { code?: string; message?: string } } | null)?.error
    throw new ApiError(res.status, err?.code ?? 'unknown', err?.message ?? res.statusText)
  }
  return body as T
}
