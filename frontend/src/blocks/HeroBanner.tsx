import { useState } from 'react'
import { Link } from 'react-router'
import type { HeroBannerData } from '../api/home'
import styles from './HeroBanner.module.css'

// Full-width carousel. Manual dots instead of auto-rotation: content that
// moves on its own is hard to read and an accessibility problem.
export function HeroBanner({ data }: { data: HeroBannerData }) {
  const [index, setIndex] = useState(0)
  if (data.banners.length === 0) return null
  const banner = data.banners[Math.min(index, data.banners.length - 1)]

  return (
    <section className={styles.hero} aria-roledescription="carousel" aria-label="Featured">
      <img className={styles.image} src={banner.image_url} alt="" />
      <div className={`container ${styles.content}`}>
        <h2 className={styles.title}>{banner.title}</h2>
        {banner.subtitle && <p className={styles.subtitle}>{banner.subtitle}</p>}
        <Link to={banner.cta_href} className={styles.cta}>
          {banner.cta_label}
        </Link>
        {data.banners.length > 1 && (
          <div className={styles.dots}>
            {data.banners.map((b, i) => (
              <button
                key={b.id}
                type="button"
                className={i === index ? `${styles.dot} ${styles.active}` : styles.dot}
                aria-label={`Show ${b.title}`}
                aria-current={i === index}
                onClick={() => setIndex(i)}
              />
            ))}
          </div>
        )}
      </div>
    </section>
  )
}
