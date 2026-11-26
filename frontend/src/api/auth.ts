import { ApiError, apiGet, apiPost } from './client'

/** Mirrors backend/internal/auth.User */
export type User = {
  id: string
  email: string
  display_name: string
  created_at: string
}

type UserResponse = { user: User }

/** The logged-in user, or null when there's no valid session (401). */
export async function getMe(signal?: AbortSignal): Promise<User | null> {
  try {
    return (await apiGet<UserResponse>('/auth/me', signal)).user
  } catch (err) {
    if (err instanceof ApiError && err.status === 401) return null
    throw err
  }
}

export const login = async (email: string, password: string) =>
  (await apiPost<UserResponse>('/auth/login', { email, password })).user

export const register = async (email: string, password: string, display_name: string) =>
  (await apiPost<UserResponse>('/auth/register', { email, password, display_name })).user

export const logout = () => apiPost<null>('/auth/logout')
