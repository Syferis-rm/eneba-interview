import { useQuery } from '@tanstack/react-query'
import { Link, Navigate, useSearchParams } from 'react-router'
import { ApiError } from '../api/client'
import { cancelOrder } from '../api/orders'
import styles from './OrderPage.module.css'

/**
 * Stripe's success_url: hand over to the order page, which waits for the
 * webhook and shows the keys. `replace` so Back doesn't land here again.
 */
export function CheckoutSuccessPage() {
  const [params] = useSearchParams()
  const id = params.get('order')
  return <Navigate to={id ? `/orders/${id}` : '/orders'} replace />
}

/**
 * Stripe's cancel_url ("← Back" on the payment page). Cancelling closes
 * the Stripe session and puts the reserved keys back on sale right away
 * instead of holding them until the reservation runs out. The cart itself
 * is untouched.
 *
 * A query, not an effect + mutation: the request is idempotent on the
 * server, and React Query runs it once per order id.
 */
export function CheckoutCancelPage() {
  const [params] = useSearchParams()
  const id = params.get('order') ?? ''
  const cancel = useQuery({
    queryKey: ['cancel-order', id],
    queryFn: () => cancelOrder(id),
    enabled: id !== '',
    retry: false,
    staleTime: Infinity,
  })

  // 409 already_paid: they paid in another tab, so the keys are theirs.
  const paid = cancel.error instanceof ApiError && cancel.error.code === 'already_paid'

  return (
    <div className={`container ${styles.page}`}>
      <header className={styles.header}>
        <h1 className={styles.title}>{paid ? 'This order is already paid' : 'Payment cancelled'}</h1>
        <p className={styles.muted}>
          {paid ? 'Your keys are on the order page.' : 'You haven’t been charged. Your cart is still here.'}
        </p>
      </header>
      {paid ? (
        <Link to={`/orders/${id}`} className={styles.link}>
          View order
        </Link>
      ) : (
        <Link to="/cart" className={styles.link}>
          Back to cart
        </Link>
      )}
    </div>
  )
}
