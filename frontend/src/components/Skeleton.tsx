import styles from './Skeleton.module.css'

/**
 * Grey placeholder blocks shaped like the content that's loading, so the
 * page doesn't jump when it arrives. Purely visual: the wrapper that uses
 * them (LoadingState) carries the accessible "loading" label.
 */
export function Skeleton({ className }: { className?: string }) {
  return <span className={className ? `${styles.block} ${className}` : styles.block} aria-hidden="true" />
}

/** A product card: cover, two title lines, price. */
export function CardSkeleton() {
  return (
    <div className={styles.card} aria-hidden="true">
      <Skeleton className={styles.cover} />
      <div className={styles.cardBody}>
        <Skeleton className={styles.line} />
        <Skeleton className={`${styles.line} ${styles.short}`} />
        <Skeleton className={styles.price} />
      </div>
    </div>
  )
}

/** A panel row: thumbnail, two lines of text, something on the right. */
export function RowSkeleton() {
  return (
    <div className={styles.row} aria-hidden="true">
      <Skeleton className={styles.thumb} />
      <div className={styles.rowText}>
        <Skeleton className={styles.line} />
        <Skeleton className={`${styles.line} ${styles.short}`} />
      </div>
      <Skeleton className={styles.price} />
    </div>
  )
}
