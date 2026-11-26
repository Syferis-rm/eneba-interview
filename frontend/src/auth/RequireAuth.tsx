import type { ReactNode } from 'react'
import { Navigate, useLocation } from 'react-router'
import { useAuth } from './AuthContext'

/**
 * Route guard: sends logged-out visitors to /login and brings them back
 * afterwards via ?next=. The backend enforces the same rule (401) on its
 * own; this only spares the user a page that can't load.
 */
export function RequireAuth({ children }: { children: ReactNode }) {
  const { user } = useAuth()
  const location = useLocation()

  if (user === undefined) return null // still checking the session
  if (user === null) {
    const next = location.pathname + location.search
    return <Navigate to={`/login?${new URLSearchParams({ next })}`} replace />
  }
  return children
}
