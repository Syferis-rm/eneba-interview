import type { DealGridData } from '../api/home'
import { ProductCard } from '../components/ProductCard'
import styles from './Section.module.css'

// Row of promoted offers (a scrolling rail like the other sections: the
// number of live deals changes as they sell out or expire, and a wrapping
// grid kept leaving one card alone on its last row). A deal is one seller's price, so the card shows
// that price (offer_count 1 hides the "From" label) and the deal's own
// discount, both computed by the backend.
export function DealGrid({ title, data }: { title: string; data: DealGridData }) {
  if (data.deals.length === 0) return null
  return (
    <section className={`container ${styles.section}`}>
      <header className={styles.header}>
        <h2 className={styles.title}>{title}</h2>
      </header>
      <ul className={styles.rail}>
        {data.deals.map((deal) => (
          <li key={deal.offer_id} className={`${styles.railItem} ${styles.deal}`}>
            {deal.badge && <span className={styles.badge}>{deal.badge}</span>}
            <ProductCard
              item={{
                ...deal.product,
                min_price_cents: deal.price_cents,
                discount_percent: deal.discount_percent,
                offer_count: 1,
              }}
            />
            <span className={styles.seller}>by {deal.seller_name}</span>
          </li>
        ))}
      </ul>
    </section>
  )
}
