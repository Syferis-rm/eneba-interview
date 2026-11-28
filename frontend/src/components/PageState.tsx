import { useEffect, useState, type ReactNode } from 'react'
import styles from './PageState.module.css'

// The API runs on Render's free tier, which sleeps after ~15 idle minutes;
// the first request after that takes 30–60 s. Past this delay we say so,
// instead of leaving a silent placeholder that looks broken.
const SLOW_AFTER_MS = 3000

/**
 * Wraps a page's skeleton while its data loads. Screen readers hear one
 * "Loading …" instead of a pile of empty shapes.
 */
export function LoadingState({ label, children }: { label: string; children: ReactNode }) {
  const [slow, setSlow] = useState(false)
  useEffect(() => {
    const t = setTimeout(() => setSlow(true), SLOW_AFTER_MS)
    return () => clearTimeout(t)
  }, [])

  return (
    <div className={styles.loading} aria-busy="true">
      <span className={styles.srOnly} role="status">
        Loading {label}…
      </span>
      {slow && (
        <p className={styles.slow} role="status">
          Waking up the server. The free hosting sleeps when idle, so the first visit can take up to a minute.
        </p>
      )}
      {children}
    </div>
  )
}

type ErrorProps = {
  title: string
  /** Shown as a "Try again" button; omit when retrying can't help. */
  onRetry?: () => void
  children?: ReactNode
}

/** One error look for every page: what failed, and what to do next. */
export function ErrorState({ title, onRetry, children }: ErrorProps) {
  return (
    <div className={styles.error} role="alert">
      <h2 className={styles.title}>{title}</h2>
      {children && <div className={styles.text}>{children}</div>}
      {onRetry && (
        <button type="button" className={styles.retry} onClick={onRetry}>
          Try again
        </button>
      )}
    </div>
  )
}
