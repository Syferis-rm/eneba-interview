import { useState } from 'react'
import styles from './KeyCode.module.css'

/**
 * One delivered key. Hidden until "Reveal", so it isn't on screen by
 * default (screen sharing, someone looking over your shoulder).
 * Copy works without revealing.
 */
export function KeyCode({ code }: { code: string }) {
  const [revealed, setRevealed] = useState(false)
  const [copied, setCopied] = useState(false)

  async function copy() {
    try {
      await navigator.clipboard.writeText(code)
      setCopied(true)
      setTimeout(() => setCopied(false), 2000)
    } catch {
      // Clipboard can be blocked (permissions, non-HTTPS): show it instead.
      setRevealed(true)
    }
  }

  return (
    <div className={styles.key}>
      <code className={styles.code} aria-label={revealed ? 'Key' : 'Hidden key'}>
        {revealed ? code : '•••••-•••••-•••••'}
      </code>
      <button type="button" className={styles.button} onClick={() => setRevealed((r) => !r)}>
        {revealed ? 'Hide' : 'Reveal'}
      </button>
      <button type="button" className={styles.button} onClick={copy}>
        {copied ? 'Copied' : 'Copy'}
      </button>
    </div>
  )
}
