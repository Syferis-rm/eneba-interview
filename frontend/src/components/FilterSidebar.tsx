import { useState } from 'react'
import type { FacetValue, Facets } from '../api/catalog'
import styles from './FilterSidebar.module.css'

type Props = {
  facets: Facets
  params: URLSearchParams
  onToggle: (key: string, value: string) => void
  onPrice: (min: number | null, max: number | null) => void
}

// Every option and count comes from GET /facets; nothing is hardcoded.
export function FilterSidebar({ facets, params, onToggle, onPrice }: Props) {
  return (
    <aside className={styles.sidebar} aria-label="Filters">
      {/* key: when the URL's prices change elsewhere ("Clear all", back
          button), remount so the inputs start from the new values. */}
      <PriceGroup
        key={`${params.get('min_price')}-${params.get('max_price')}`}
        params={params}
        facets={facets}
        onPrice={onPrice}
      />
      <CheckboxGroup title="Platform" name="platform" values={facets.platforms} params={params} onToggle={onToggle} />
      <CheckboxGroup title="Type" name="kind" values={facets.kinds} params={params} onToggle={onToggle} />
      <CheckboxGroup title="Region" name="region" values={facets.regions} params={params} onToggle={onToggle} />
    </aside>
  )
}

function CheckboxGroup({
  title,
  name,
  values,
  params,
  onToggle,
}: {
  title: string
  name: string
  values: FacetValue[]
  params: URLSearchParams
  onToggle: (key: string, value: string) => void
}) {
  const selected = params.getAll(name)
  // Hide empty options (e.g. a region with no products) unless they're
  // selected, so a shared link can still be un-ticked.
  const visible = values.filter((v) => v.count > 0 || selected.includes(v.value))

  return (
    <fieldset className={styles.group}>
      <legend className={styles.title}>{title}</legend>
      {visible.map((v) => (
        <label key={v.value} className={styles.option}>
          <input
            type="checkbox"
            className={styles.checkbox}
            checked={selected.includes(v.value)}
            onChange={() => onToggle(name, v.value)}
          />
          <span className={styles.label}>{v.label}</span>
          <span className={styles.count}>{v.count}</span>
        </label>
      ))}
    </fieldset>
  )
}

/**
 * Price inputs are in euros for people; the URL and API use cents.
 * Applied on submit (Enter or the button), not per keystroke, so typing
 * "25" doesn't first search for "2".
 */
function PriceGroup({
  params,
  facets,
  onPrice,
}: {
  params: URLSearchParams
  facets: Facets
  onPrice: (min: number | null, max: number | null) => void
}) {
  const fromUrl = (key: string) => {
    const cents = params.get(key)
    return cents ? String(Number(cents) / 100) : ''
  }
  const [min, setMin] = useState(fromUrl('min_price'))
  const [max, setMax] = useState(fromUrl('max_price'))

  const toCents = (euros: string) => {
    const n = Number.parseFloat(euros.replace(',', '.'))
    return Number.isFinite(n) && n >= 0 ? Math.round(n * 100) : null
  }

  return (
    <form
      className={styles.group}
      onSubmit={(e) => {
        e.preventDefault()
        onPrice(toCents(min), toCents(max))
      }}
    >
      <span className={styles.title}>Price, €</span>
      <div className={styles.priceRow}>
        <input
          className={styles.priceInput}
          inputMode="decimal"
          aria-label="Minimum price in euros"
          placeholder={facets.price ? String(Math.floor(facets.price.min_cents / 100)) : 'From'}
          value={min}
          onChange={(e) => setMin(e.target.value)}
        />
        <span aria-hidden="true">–</span>
        <input
          className={styles.priceInput}
          inputMode="decimal"
          aria-label="Maximum price in euros"
          placeholder={facets.price ? String(Math.ceil(facets.price.max_cents / 100)) : 'To'}
          value={max}
          onChange={(e) => setMax(e.target.value)}
        />
      </div>
      <button type="submit" className={styles.apply}>
        Apply
      </button>
    </form>
  )
}
