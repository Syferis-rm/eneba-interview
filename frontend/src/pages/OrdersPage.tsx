import { useQuery } from '@tanstack/react-query'
import { Link } from 'react-router'
import { getOrders, type OrderStatus } from '../api/orders'
import { ErrorState, LoadingState } from '../components/PageState'
import { Price } from '../components/Price'
import { RowSkeleton } from '../components/Skeleton'
import { formatDateTime } from '../lib/format'
import styles from './OrdersPage.module.css'

const STATUS_LABEL: Record<OrderStatus, string> = {
  pending: 'Awaiting payment',
  fulfilled: 'Delivered',
  expired: 'Expired',
  failed: 'Failed',
}

/** /orders (signed in): order history, newest first. */
export function OrdersPage() {
  const orders = useQuery({ queryKey: ['orders'], queryFn: ({ signal }) => getOrders(signal), staleTime: 0 })

  return (
    <div className={`container ${styles.page}`}>
      <h1 className={styles.title}>My orders</h1>
      {orders.isPending && (
        <LoadingState label="your orders">
          <RowSkeleton />
          <RowSkeleton />
        </LoadingState>
      )}
      {orders.isError && <ErrorState title="Couldn’t load your orders" onRetry={() => orders.refetch()} />}
      {orders.data?.length === 0 && (
        <section className={styles.panel}>
          <p>No orders yet.</p>
          <Link to="/store" className={styles.link}>
            Browse the store
          </Link>
        </section>
      )}
      {orders.data && orders.data.length > 0 && (
        <ul className={styles.list}>
          {orders.data.map((o) => (
            <li key={o.id}>
              <Link to={`/orders/${o.id}`} className={styles.row}>
                <span className={styles.what}>
                  <span className={styles.titles}>{o.titles.join(', ')}</span>
                  <span className={styles.muted}>
                    {formatDateTime(o.created_at)} · {o.item_count} {o.item_count === 1 ? 'key' : 'keys'}
                  </span>
                </span>
                <span className={`${styles.status} ${styles[o.status]}`}>{STATUS_LABEL[o.status]}</span>
                <Price cents={o.total_cents} className={styles.price} />
              </Link>
            </li>
          ))}
        </ul>
      )}
    </div>
  )
}
