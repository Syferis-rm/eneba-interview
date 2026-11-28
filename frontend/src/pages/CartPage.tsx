import { useMutation } from '@tanstack/react-query'
import { Link } from 'react-router'
import { MAX_QUANTITY, type CartItem } from '../api/cart'
import { ApiError } from '../api/client'
import { shortagesOf, startCheckout } from '../api/orders'
import { useCart } from '../cart/useCart'
import { ErrorState, LoadingState } from '../components/PageState'
import { Price } from '../components/Price'
import { RowSkeleton } from '../components/Skeleton'
import styles from './CartPage.module.css'

/**
 * /cart (signed in). Every number here (prices, stock, total) is the
 * server's: the page only displays the cart the API returns, and checkout
 * re-reads everything again on the server.
 */
export function CartPage() {
  const { cart, setQuantity, remove } = useCart()

  const checkout = useMutation({
    mutationFn: startCheckout,
    // Off to Stripe's hosted page. A full navigation, not a router one:
    // it's another site.
    onSuccess: (res) => window.location.assign(res.checkout_url),
    // A 409 means stock moved since the cart was loaded; refresh it so
    // the rows show the real numbers next to the error.
    onError: () => void cart.refetch(),
  })

  if (cart.isPending) {
    return (
      <div className={`container ${styles.page}`}>
        <h1 className={styles.title}>My cart</h1>
        <LoadingState label="your cart">
          <RowSkeleton />
          <RowSkeleton />
        </LoadingState>
      </div>
    )
  }
  if (cart.isError) {
    return (
      <div className={`container ${styles.page}`}>
        <h1 className={styles.title}>My cart</h1>
        <ErrorState title="Couldn’t load your cart" onRetry={() => cart.refetch()} />
      </div>
    )
  }

  const c = cart.data
  const shortages = shortagesOf(checkout.error)
  const busy = setQuantity.isPending || remove.isPending

  if (c.items.length === 0) {
    return (
      <div className={`container ${styles.page}`}>
        <h1 className={styles.title}>My cart</h1>
        <section className={styles.empty}>
          <p>Your cart is empty.</p>
          <Link to="/store" className={styles.link}>
            Browse the store
          </Link>
        </section>
      </div>
    )
  }

  return (
    <div className={`container ${styles.page}`}>
      <h1 className={styles.title}>My cart</h1>
      <div className={styles.layout}>
        <ul className={styles.items}>
          {c.items.map((item) => (
            <CartRow
              key={item.offer_id}
              item={item}
              disabled={busy}
              onQuantity={(quantity) => setQuantity.mutate({ offerId: item.offer_id, quantity })}
              onRemove={() => remove.mutate(item.offer_id)}
            />
          ))}
        </ul>

        <aside className={styles.summary} aria-label="Order summary">
          <div className={styles.totalRow}>
            <span>Total</span>
            <Price cents={c.total_cents} className={styles.total} />
          </div>
          <button
            type="button"
            className={styles.checkout}
            disabled={!c.can_checkout || busy || checkout.isPending || checkout.isSuccess}
            onClick={() => checkout.mutate()}
          >
            {checkout.isPending || checkout.isSuccess ? 'Redirecting to payment…' : 'Proceed to checkout'}
          </button>
          {!c.can_checkout && <p className={styles.note}>Fix the highlighted items to check out.</p>}

          {checkout.isError && (
            <div className={styles.error} role="alert">
              {shortages.length > 0 ? (
                <>
                  <p>Some keys sold out while you were shopping:</p>
                  <ul>
                    {shortages.map((s) => (
                      <li key={s.offer_id}>
                        {s.title}: {s.available === 0 ? 'none left' : `only ${s.available} left`}
                      </li>
                    ))}
                  </ul>
                </>
              ) : (
                <p>
                  {checkout.error instanceof ApiError ? checkout.error.message : 'Something went wrong. Please try again.'}
                </p>
              )}
            </div>
          )}
          {(setQuantity.isError || remove.isError) && (
            <p className={styles.error} role="alert">
              {(setQuantity.error ?? remove.error)?.message}
            </p>
          )}
          <p className={styles.note}>Keys are delivered instantly to your order page after payment.</p>
        </aside>
      </div>
    </div>
  )
}

type RowProps = {
  item: CartItem
  disabled: boolean
  onQuantity: (q: number) => void
  onRemove: () => void
}

function CartRow({ item, disabled, onQuantity, onRemove }: RowProps) {
  const unavailable = !item.active || item.stock === 0
  const short = !unavailable && item.stock < item.quantity
  // Offer up to what's in stock, but always include the current quantity
  // so the select can display it even when stock dropped below it.
  const maxChoice = Math.max(Math.min(item.stock, MAX_QUANTITY), item.quantity)
  const p = item.product

  return (
    <li className={unavailable || short ? `${styles.row} ${styles.problem}` : styles.row}>
      <Link to={`/product/${p.slug}`} className={styles.thumb}>
        {p.cover_url ? <img src={p.cover_url} alt="" /> : <span aria-hidden="true">{p.title.slice(0, 1)}</span>}
      </Link>

      <div className={styles.info}>
        <Link to={`/product/${p.slug}`} className={styles.name}>
          {p.title}
        </Link>
        <span className={styles.meta}>
          {p.platform} · {p.region} · Sold by {item.seller.name} ★ {item.seller.rating.toFixed(1)}
        </span>
        {unavailable && <span className={styles.warning}>No longer available from this seller</span>}
        {short && <span className={styles.warning}>Only {item.stock} left in stock</span>}
        {item.price_changed && !unavailable && (
          <span className={styles.notice}>The price changed since you added this</span>
        )}
      </div>

      <select
        className={styles.qty}
        aria-label={`Quantity of ${p.title}`}
        value={item.quantity}
        disabled={disabled || unavailable}
        onChange={(e) => onQuantity(Number(e.target.value))}
      >
        {Array.from({ length: maxChoice }, (_, i) => i + 1).map((n) => (
          <option key={n} value={n} disabled={n > item.stock}>
            {n}
          </option>
        ))}
      </select>

      <Price cents={item.line_total_cents} className={styles.price} />

      <button type="button" className={styles.remove} disabled={disabled} onClick={onRemove}>
        Remove
      </button>
    </li>
  )
}
