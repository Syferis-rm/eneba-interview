import type { PriceHistory } from '../api/product'
import { formatDay, formatPrice } from '../lib/format'
import styles from './PriceChart.module.css'

// The SVG is drawn in its own coordinate space (viewBox) and scales to the
// container's width, so these are not screen pixels.
const W = 300
const H = 80
const PAD = 4 // keeps the line's stroke from being clipped at the edges

/**
 * Lowest price per day as a small line chart. A plain SVG polyline: one
 * series with a few dozen points doesn't need a chart library.
 */
export function PriceChart({ history }: { history: PriceHistory }) {
  const points = history.points
  if (points.length < 2) return null

  const prices = points.map((p) => p.min_price_cents)
  const lo = Math.min(...prices)
  const hi = Math.max(...prices)
  const span = hi - lo || 1 // a flat line still needs a non-zero range

  const t0 = Date.parse(points[0].day)
  const tSpan = Date.parse(points[points.length - 1].day) - t0 || 1
  const xy = points.map((p) => {
    const x = PAD + ((Date.parse(p.day) - t0) / tSpan) * (W - 2 * PAD)
    // SVG y grows downwards, so the highest price is at the top (small y).
    const y = PAD + (1 - (p.min_price_cents - lo) / span) * (H - 2 * PAD)
    return `${x.toFixed(1)},${y.toFixed(1)}`
  })

  const first = points[0]
  const last = points[points.length - 1]
  const change = last.min_price_cents - first.min_price_cents

  return (
    <figure className={styles.chart}>
      <figcaption className={styles.caption}>
        <span>Lowest price, last {history.days} days</span>
        {change !== 0 && (
          <span className={change < 0 ? styles.down : styles.up}>
            {change < 0 ? '▼' : '▲'} {formatPrice(Math.abs(change))}
          </span>
        )}
      </figcaption>
      <svg
        className={styles.svg}
        viewBox={`0 0 ${W} ${H}`}
        preserveAspectRatio="none"
        role="img"
        aria-label={`Lowest price went from ${formatPrice(first.min_price_cents)} on ${formatDay(first.day)} to ${formatPrice(last.min_price_cents)} on ${formatDay(last.day)}`}
      >
        <polyline className={styles.line} points={xy.join(' ')} />
      </svg>
      <div className={styles.axis}>
        <span>{formatDay(first.day)}</span>
        <span>
          {formatPrice(lo)} – {formatPrice(hi)}
        </span>
        <span>{formatDay(last.day)}</span>
      </div>
    </figure>
  )
}
