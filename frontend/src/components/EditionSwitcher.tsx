import { Link } from 'react-router'
import type { Edition } from '../api/product'
import { Price } from './Price'
import styles from './EditionSwitcher.module.css'

/**
 * "Other editions": the same game on another platform or region. Each is
 * its own product (SKU) with its own page and offers, as on Eneba, so
 * switching is just a link.
 */
export function EditionSwitcher({ editions }: { editions: Edition[] }) {
  if (editions.length < 2) return null

  return (
    <nav className={styles.editions} aria-label="Editions">
      <span className={styles.label}>Platform & region</span>
      <ul className={styles.list}>
        {editions.map((e) => (
          <li key={e.slug}>
            <Link
              to={`/product/${e.slug}`}
              className={e.current ? `${styles.edition} ${styles.current}` : styles.edition}
              aria-current={e.current ? 'page' : undefined}
              // Replace instead of push: flipping through editions shouldn't
              // fill the back button with every one of them.
              replace
            >
              <span className={styles.name}>
                {e.platform.name} · {e.region.name}
              </span>
              <span className={styles.price}>
                {e.min_price_cents !== null ? <Price cents={e.min_price_cents} /> : 'Sold out'}
              </span>
            </Link>
          </li>
        ))}
      </ul>
    </nav>
  )
}
