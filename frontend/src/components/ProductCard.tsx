import { Link } from 'react-router'
import type { ProductItem } from '../api/catalog'
import { Price } from './Price'
import styles from './ProductCard.module.css'

// Eneba-style card: portrait cover with a platform strip, then title,
// region, "From" price. All numbers (price, discount) come from the API.
export function ProductCard({ item }: { item: ProductItem }) {
  const soldOut = item.min_price_cents === null

  return (
    <Link to={`/product/${item.slug}`} className={styles.card}>
      <div className={styles.cover}>
        {item.cover_url ? (
          <img src={item.cover_url} alt="" loading="lazy" className={styles.image} />
        ) : (
          // Gift cards and subscriptions have no Steam art: show the title.
          <span className={styles.placeholder}>{item.title}</span>
        )}
        {item.discount_percent !== null && <span className={styles.discount}>-{item.discount_percent}%</span>}
        <span className={styles.platform}>{item.platform.name}</span>
      </div>

      <div className={styles.info}>
        <h3 className={styles.title}>{item.title}</h3>
        <span className={styles.region}>{item.region.name}</span>
        {soldOut ? (
          <span className={styles.soldOut}>Out of stock</span>
        ) : (
          <>
            {/* "From" only makes sense when several sellers compete. */}
            <span className={styles.from}>{item.offer_count > 1 ? 'From' : ' '}</span>
            <Price cents={item.min_price_cents!} className={styles.price} />
          </>
        )}
      </div>
    </Link>
  )
}
