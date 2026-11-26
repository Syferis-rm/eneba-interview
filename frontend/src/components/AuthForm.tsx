import { useState, type FormEvent, type ReactNode } from 'react'
import { ApiError } from '../api/client'
import styles from './AuthForm.module.css'

export type Field = {
  name: string
  label: string
  type: 'email' | 'password' | 'text'
  autoComplete: string
  minLength?: number
}

type Props = {
  title: string
  fields: Field[]
  submitLabel: string
  /** Throws on failure; the error's message (from the API) is shown. */
  onSubmit: (values: Record<string, string>) => Promise<void>
  footer: ReactNode
}

// Shared by /login and /register: a panel with labelled inputs, one error
// line and a primary button. Validation rules live on the server; the
// browser attributes (type, minLength) are only a convenience.
export function AuthForm({ title, fields, submitLabel, onSubmit, footer }: Props) {
  const [error, setError] = useState<string | null>(null)
  const [pending, setPending] = useState(false)

  async function handleSubmit(e: FormEvent<HTMLFormElement>) {
    e.preventDefault()
    const data = new FormData(e.currentTarget)
    const values = Object.fromEntries(fields.map((f) => [f.name, String(data.get(f.name) ?? '')]))
    setError(null)
    setPending(true)
    try {
      await onSubmit(values)
    } catch (err) {
      // API messages are written to be shown to users; anything else isn't.
      setError(err instanceof ApiError ? err.message : 'Something went wrong. Please try again.')
    } finally {
      setPending(false)
    }
  }

  return (
    <div className={`container ${styles.page}`}>
      <form className={styles.panel} onSubmit={handleSubmit}>
        <h1 className={styles.title}>{title}</h1>
        {fields.map((f) => (
          <label key={f.name} className={styles.field}>
            <span className={styles.label}>{f.label}</span>
            <input
              className={styles.input}
              name={f.name}
              type={f.type}
              autoComplete={f.autoComplete}
              minLength={f.minLength}
              required
            />
          </label>
        ))}
        {error && (
          <p className={styles.error} role="alert">
            {error}
          </p>
        )}
        <button type="submit" className={styles.submit} disabled={pending}>
          {pending ? 'Please wait…' : submitLabel}
        </button>
        <p className={styles.footer}>{footer}</p>
      </form>
    </div>
  )
}
