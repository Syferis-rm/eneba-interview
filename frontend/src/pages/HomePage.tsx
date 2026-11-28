import { useQuery } from '@tanstack/react-query'
import { getHome } from '../api/home'
import { BlockRenderer } from '../blocks/BlockRenderer'
import { ErrorState, LoadingState } from '../components/PageState'
import { CardSkeleton, Skeleton } from '../components/Skeleton'
import styles from './HomePage.module.css'

// The whole homepage is GET /home rendered in order. Changing what appears
// here means changing home_blocks rows, not this file.
export function HomePage() {
  const home = useQuery({ queryKey: ['home'], queryFn: ({ signal }) => getHome(signal) })

  if (home.isPending) {
    // Shaped like the usual layout: a banner, then a row of cards.
    return (
      <div className={`container ${styles.message}`}>
        <LoadingState label="the homepage">
          <Skeleton className={styles.heroSkeleton} />
          <div className={styles.railSkeleton}>
            {Array.from({ length: 5 }, (_, i) => (
              <CardSkeleton key={i} />
            ))}
          </div>
        </LoadingState>
      </div>
    )
  }
  if (home.isError) {
    return (
      <div className={`container ${styles.message}`}>
        <ErrorState title="Couldn’t load the homepage" onRetry={() => home.refetch()} />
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
