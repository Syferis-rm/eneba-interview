import { useQuery } from '@tanstack/react-query'
import { getHealth } from '../api/health'
import styles from './StatusPage.module.css'

// Day-1 placeholder for "/": proves browser → frontend → API → database is
// wired up, locally and on the deployed URL. Replaced by the backend-driven
// homepage on day 4.
export function StatusPage() {
  const health = useQuery({
    queryKey: ['health'],
    queryFn: ({ signal }) => getHealth(signal),
    retry: false,
  })

  const rows: Array<[string, 'ok' | 'down' | 'loading']> = [
    ['Frontend', 'ok'],
    ['API', health.isPending ? 'loading' : health.isError ? 'down' : 'ok'],
    ['Database', health.isPending ? 'loading' : health.data?.database === 'ok' ? 'ok' : 'down'],
  ]

  return (
    <section className={`container ${styles.page}`}>
      <h1 className={styles.title}>System status</h1>
      <div className={styles.panel}>
        {rows.map(([name, state]) => (
          <div key={name} className={styles.row}>
            <span>{name}</span>
            <span className={styles[state]}>{state === 'loading' ? 'checking…' : state}</span>
          </div>
        ))}
      </div>
    </section>
  )
}
