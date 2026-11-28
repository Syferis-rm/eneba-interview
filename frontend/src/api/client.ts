// Thin typed wrapper around fetch. Every request goes to the same origin
// (/api/v1/...): Vite's proxy in dev, Vercel's rewrite in production.

const BASE = '/api/v1'

/** Matches the backend's httpx.ErrorBody: {"error": {"code", "message"}} */
export class ApiError extends Error {
  readonly status: number
  readonly code: string
  /** The whole error object, for errors that carry more than a message (409 shortages). */
  readonly detail: unknown

  constructor(status: number, code: string, message: string, detail?: unknown) {
    super(message)
    this.status = status
    this.code = code
    this.detail = detail
  }
}

export async function apiGet<T>(path: string, signal?: AbortSignal): Promise<T> {
  const res = await fetch(BASE + path, {
    signal,
    // Send the session cookie; same-origin, so it never goes anywhere else.
    credentials: 'same-origin',
    headers: { Accept: 'application/json' },
  })
  return parse<T>(res)
}

/**
 * A state-changing request with a JSON body. The backend only accepts
 * application/json on these endpoints (part of its CSRF protection), so a
 * body is always sent, even an empty one.
 */
async function send<T>(method: 'POST' | 'PUT' | 'DELETE', path: string, body?: unknown): Promise<T> {
  const res = await fetch(BASE + path, {
    method,
    credentials: 'same-origin',
    headers: { Accept: 'application/json', 'Content-Type': 'application/json' },
    body: JSON.stringify(body ?? {}),
  })
  return parse<T>(res)
}

export const apiPost = <T>(path: string, body?: unknown) => send<T>('POST', path, body)
export const apiPut = <T>(path: string, body?: unknown) => send<T>('PUT', path, body)
export const apiDelete = <T>(path: string) => send<T>('DELETE', path)

async function parse<T>(res: Response): Promise<T> {
  // 204 No Content (logout) has no body; .json() would throw, so it's null.
  const body: unknown = await res.json().catch(() => null)
  if (!res.ok) {
    const err = (body as { error?: { code?: string; message?: string } } | null)?.error
    throw new ApiError(res.status, err?.code ?? 'unknown', err?.message ?? res.statusText, err)
  }
  return body as T
}
