import type { Offer } from '../api/product'
import { formatCount } from '../lib/format'
import { Price } from './Price'
import styles from './OfferRow.module.css'

type Props = {
  offer: Offer
  /** Not wired yet: the cart arrives on day 5, until then the button is disabled. */
  onAddToCart?: (offer: Offer) => void
}

// One seller's offer for this product. Price, stock and the "best price"
// flag all come from the API; the row only displays them.
export function OfferRow({ offer, onAddToCart }: Props) {
  const soldOut = offer.stock === 0
  const classes = [styles.row, offer.is_best && styles.best, soldOut && styles.soldOut].filter(Boolean).join(' ')

  return (
    <li className={classes}>
      <div className={styles.seller}>
        <span className={styles.soldBy}>Sold by</span>
        <span className={styles.name}>{offer.seller.name}</span>
        <span className={styles.stats}>
          <span aria-label={`Rated ${offer.seller.rating} out of 5`}>★ {offer.seller.rating.toFixed(1)}</span>
          <span>{formatCount(offer.seller.sales_count)} sales</span>
        </span>
      </div>

      <div className={styles.stock}>
        {offer.is_best && <span className={styles.badge}>Best price</span>}
        <span>{soldOut ? 'Out of stock' : `${offer.stock} in stock`}</span>
      </div>

      <Price cents={offer.price_cents} className={styles.price} />

      <button
        type="button"
        className={styles.button}
        disabled={soldOut || !onAddToCart}
        onClick={() => onAddToCart?.(offer)}
      >
        Add to cart
      </button>
    </li>
  )
}
