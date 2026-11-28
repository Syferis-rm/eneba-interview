import { useQuery, useQueryClient } from '@tanstack/react-query'
import { Link, useParams } from 'react-router'
import { ApiError } from '../api/client'
import { getOrder, type OrderStatus } from '../api/orders'
import { CART } from '../cart/useCart'
import { KeyCode } from '../components/KeyCode'
import { ErrorState, LoadingState } from '../components/PageState'
import { Price } from '../components/Price'
import { RowSkeleton, Skeleton } from '../components/Skeleton'
import { formatDateTime } from '../lib/format'
import styles from './OrderPage.module.css'

const HEADINGS: Record<OrderStatus, { title: string; text: string }> = {
  pending: {
    title: 'Confirming your payment…',
    text: 'This usually takes a few seconds. You can leave this page: your keys will be under My orders.',
  },
  fulfilled: { title: 'Your keys are ready', text: 'Thanks for your order. Activate each key on its platform.' },
  expired: {
    title: 'This order expired',
    text: 'The payment wasn’t completed in time, so the keys went back on sale. You haven’t been charged.',
  },
  failed: { title: 'Payment failed', text: 'The payment didn’t go through and you haven’t been charged.' },
}

/**
 * /orders/:id, also where Stripe's success redirect lands.
 *
 * Stripe redirects the shopper back at the same moment it sends us the
 * webhook, so the order is often still "pending" on arrival. The page polls
 * until the webhook has been processed, then shows the keys.
 */
export function OrderPage() {
  const { id = '' } = useParams()
  const queryClient = useQueryClient()

  const order = useQuery({
    queryKey: ['order', id],
    queryFn: async ({ signal }) => {
      const o = await getOrder(id, signal)
      // The webhook removed the bought items from the cart server-side.
      if (o.status === 'fulfilled') void queryClient.invalidateQueries({ queryKey: CART })
      return o
    },
    refetchInterval: (q) => (q.state.data?.status === 'pending' ? 2000 : false),
    retry: (count, err) => !(err instanceof ApiError && err.status === 404) && count < 2,
    // Key codes: don't keep them in memory after leaving the page.
    gcTime: 0,
  })

  if (order.isPending) {
    return (
      <div className={`container ${styles.page}`}>
        <LoadingState label="your order">
          <Skeleton className={styles.titleSkeleton} />
          <RowSkeleton />
        </LoadingState>
      </div>
    )
  }
  if (order.isError) {
    const notFound = order.error instanceof ApiError && order.error.status === 404
    return (
      <div className={`container ${styles.page}`}>
        <ErrorState
          title={notFound ? 'Order not found' : 'Couldn’t load this order'}
          onRetry={notFound ? undefined : () => order.refetch()}
        >
          <Link to="/orders" className={styles.link}>
            My orders
          </Link>
        </ErrorState>
      </div>
    )
  }


  const o = order.data
  const heading = HEADINGS[o.status]

  return (
    <div className={`container ${styles.page}`}>
      <header className={styles.header}>
        <h1 className={styles.title}>{heading.title}</h1>
        <p className={styles.muted}>{heading.text}</p>
      </header>

      <section className={styles.panel}>
        <dl className={styles.facts}>
          <dt>Order</dt>
          <dd className={styles.orderId}>{o.id}</dd>
          <dt>Placed</dt>
          <dd>{formatDateTime(o.created_at)}</dd>
          {o.paid_at && (
            <>
              <dt>Paid</dt>
              <dd>{formatDateTime(o.paid_at)}</dd>
            </>
          )}
          <dt>Total</dt>
          <dd>
            <Price cents={o.total_cents} />
          </dd>
        </dl>

        <ul className={styles.items}>
          {o.items.map((it) => (
            <li key={it.offer_id} className={styles.item}>
              <div className={styles.itemHead}>
                <Link to={`/product/${it.product_slug}`} className={styles.name}>
                  {it.product_title}
                </Link>
                <span className={styles.muted}>
                  {it.quantity} × <Price cents={it.unit_price_cents} /> · Sold by {it.seller_name}
                </span>
              </div>
              {it.keys.length > 0 && (
                <div className={styles.keys}>
                  {it.keys.map((k) => (
                    <KeyCode key={k.id} code={k.code} />
                  ))}
                </div>
              )}
            </li>
          ))}
        </ul>
      </section>

      <Link to="/orders" className={styles.link}>
        All orders
      </Link>
    </div>
  )
}
