import { useQuery, useQueryClient } from '@tanstack/react-query'
import { createContext, useContext, type ReactNode } from 'react'
import * as api from '../api/auth'
import type { User } from '../api/auth'

type AuthState = {
  /** undefined while the first /auth/me is loading, null when logged out. */
  user: User | null | undefined
  login: (email: string, password: string) => Promise<void>
  register: (email: string, password: string, displayName: string) => Promise<void>
  logout: () => Promise<void>
}

const AuthContext = createContext<AuthState | null>(null)

const ME = ['me']

/**
 * The session lives in an httpOnly cookie the page can't read, so "am I
 * logged in?" is answered by GET /auth/me. Its result is cached by React
 * Query; login/logout write the new user straight into that cache.
 */
export function AuthProvider({ children }: { children: ReactNode }) {
  const queryClient = useQueryClient()
  const me = useQuery({ queryKey: ME, queryFn: ({ signal }) => api.getMe(signal), staleTime: Infinity })

  const value: AuthState = {
    user: me.data,
    login: async (email, password) => {
      queryClient.setQueryData(ME, await api.login(email, password))
    },
    register: async (email, password, displayName) => {
      queryClient.setQueryData(ME, await api.register(email, password, displayName))
    },
    logout: async () => {
      await api.logout()
      queryClient.setQueryData(ME, null)
      // Anything cached for the old user (cart, orders later) must go.
      queryClient.removeQueries({ predicate: (q) => q.queryKey[0] !== 'me' })
    },
  }
  return <AuthContext.Provider value={value}>{children}</AuthContext.Provider>
}

// oxlint-disable-next-line react/only-export-components -- the hook belongs with its provider
export function useAuth(): AuthState {
  const ctx = useContext(AuthContext)
  if (!ctx) throw new Error('useAuth must be used inside <AuthProvider>')
  return ctx
}
