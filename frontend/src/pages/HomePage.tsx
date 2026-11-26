import { useQuery } from '@tanstack/react-query'
import { getHome } from '../api/home'
import { BlockRenderer } from '../blocks/BlockRenderer'
import styles from './HomePage.module.css'

// The whole homepage is GET /home rendered in order. Changing what appears
// here means changing home_blocks rows, not this file.
export function HomePage() {
  const home = useQuery({ queryKey: ['home'], queryFn: ({ signal }) => getHome(signal) })

  if (home.isPending) return <div className={`container ${styles.message}`}>Loading…</div>
  if (home.isError) {
    return (
      <div className={`container ${styles.message}`}>
        Couldn’t load the homepage.{' '}
        <button className={styles.retry} onClick={() => home.refetch()}>
          Try again
        </button>
      </div>
    )
  }
  return (
    <div className={styles.page}>
      {home.data.blocks.map((block) => (
        <BlockRenderer key={block.id} block={block} />
      ))}
    </div>
  )
}
