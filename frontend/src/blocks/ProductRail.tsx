import { Link } from 'react-router'
import type { ProductRailData } from '../api/home'
import { ProductCard } from '../components/ProductCard'
import styles from './Section.module.css'

// A titled, horizontally scrolling row of product cards. Used for both
// best sellers and hand-picked collections; the data decides which.
export function ProductRail({ title, data }: { title: string; data: ProductRailData }) {
  if (data.items.length === 0) return null
  return (
    <section className={`container ${styles.section}`}>
      <header className={styles.header}>
        <h2 className={styles.title}>{title}</h2>
        {data.see_all_href && (
          <Link to={data.see_all_href} className={styles.seeAll}>
            See all
          </Link>
        )}
      </header>
      <ul className={styles.rail}>
        {data.items.map((item) => (
          <li key={item.id} className={styles.railItem}>
            <ProductCard item={item} />
          </li>
        ))}
      </ul>
    </section>
  )
}
