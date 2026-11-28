import { keepPreviousData, useQuery } from '@tanstack/react-query'
import { useState } from 'react'
import { Link, useSearchParams } from 'react-router'
import { getFacets, getProducts, type Facets } from '../api/catalog'
import { FilterSidebar } from '../components/FilterSidebar'
import { ErrorState, LoadingState } from '../components/PageState'
import { CardSkeleton } from '../components/Skeleton'
import { ProductCard } from '../components/ProductCard'
import { formatPrice } from '../lib/format'
import styles from './StorePage.module.css'

/**
 * /store: product grid with filters, sort and paging.
 *
 * All state lives in the URL query string, which is passed to the API
 * unchanged. Results are therefore shareable, survive a refresh, and the
 * back button undoes a filter change.
 */
export function StorePage() {
  const [params, setParams] = useSearchParams()
  // Phones only (the button is hidden on desktop, where filters always show).
  const [filtersOpen, setFiltersOpen] = useState(false)
  const activeFilters = ['platform', 'region', 'kind', 'min_price', 'max_price'].reduce(
    (n, key) => n + params.getAll(key).length,
    0,
  )

  const facets = useQuery({ queryKey: ['facets'], queryFn: ({ signal }) => getFacets(signal) })
  const products = useQuery({
    queryKey: ['products', params.toString()],
    queryFn: ({ signal }) => getProducts(params, signal),
    // Keep the old grid visible (dimmed) while the next page/filter loads.
    placeholderData: keepPreviousData,
  })

  /** Applies a change and goes back to page 1, since the old page may not exist anymore. */
  function update(change: (next: URLSearchParams) => void) {
    const next = new URLSearchParams(params)
    change(next)
    next.delete('page')
    setParams(next)
  }

  function toggle(key: string, value: string) {
    update((next) => {
      const values = next.getAll(key)
      next.delete(key)
      const kept = values.includes(value) ? values.filter((v) => v !== value) : [...values, value]
      kept.forEach((v) => next.append(key, v))
    })
  }

  function setPrice(min: number | null, max: number | null) {
    update((next) => {
      next.delete('min_price')
      next.delete('max_price')
      // Swap if typed the wrong way round instead of showing an API error.
      const [lo, hi] = min !== null && max !== null && min > max ? [max, min] : [min, max]
      if (lo !== null) next.set('min_price', String(lo))
      if (hi !== null) next.set('max_price', String(hi))
    })
  }

  function goToPage(page: number) {
    const next = new URLSearchParams(params)
    if (page <= 1) next.delete('page')
    else next.set('page', String(page))
    setParams(next)
    window.scrollTo({ top: 0 })
  }

  const data = products.data
  const q = params.get('q') ?? ''
  const pages = data ? Math.max(1, Math.ceil(data.total / data.limit)) : 1

  return (
    <div className={`container ${styles.page}`}>
      <h1 className={styles.heading}>{q ? `Results for “${q}”` : 'Store'}</h1>

      <div className={styles.layout}>
        <button
          type="button"
          className={styles.filtersToggle}
          aria-expanded={filtersOpen}
          onClick={() => setFiltersOpen((o) => !o)}
        >
          {filtersOpen ? 'Hide filters' : `Filters${activeFilters ? ` (${activeFilters})` : ''}`}
        </button>
        <div className={filtersOpen ? undefined : styles.filtersClosed}>
          {facets.data && <FilterSidebar facets={facets.data} params={params} onToggle={toggle} onPrice={setPrice} />}
        </div>

        <section className={styles.results} aria-live="polite" aria-busy={products.isFetching}>
          <div className={styles.toolbar}>
            <ActiveFilters params={params} facets={facets.data} onRemove={update} />
            <span className={styles.count}>{data && `Results: ${data.total}`}</span>
            {facets.data && data && (
              <label className={styles.sort}>
                <span className={styles.sortLabel}>Sort by</span>
                <select
                  className={styles.select}
                  value={data.sort}
                  onChange={(e) => update((next) => next.set('sort', e.target.value))}
                >
                  {facets.data.sorts
                    // "Relevance" only means something when there's a query.
                    .filter((s) => q || s.value !== 'relevance')
                    .map((s) => (
                      <option key={s.value} value={s.value}>
                        {s.label}
                      </option>
                    ))}
                </select>
              </label>
            )}
          </div>

          {products.isError && <ErrorState title="Couldn’t load products" onRetry={() => products.refetch()} />}

          {/* First load only; later filter changes keep the old grid, dimmed. */}
          {products.isPending && (
            <LoadingState label="products">
              <div className={styles.grid}>
                {Array.from({ length: 8 }, (_, i) => (
                  <CardSkeleton key={i} />
                ))}
              </div>
            </LoadingState>
          )}

          {data && data.total === 0 && (
            <div className={styles.message}>
              <p>Nothing found{q && ` for “${q}”`}.</p>
              {data.did_you_mean && (
                <p>
                  Did you mean{' '}
                  <Link to={`/store?${new URLSearchParams({ q: data.did_you_mean })}`} className={styles.link}>
                    {data.did_you_mean}
                  </Link>
                  ?
                </p>
              )}
            </div>
          )}

          {data && data.items.length > 0 && (
            <ul className={products.isPlaceholderData ? `${styles.grid} ${styles.stale}` : styles.grid}>
              {data.items.map((item) => (
                <li key={item.id}>
                  <ProductCard item={item} />
                </li>
              ))}
            </ul>
          )}

          {data && pages > 1 && (
            <nav className={styles.pager} aria-label="Pages">
              <button className={styles.pageButton} disabled={data.page <= 1} onClick={() => goToPage(data.page - 1)}>
                Previous
              </button>
              <span>
                Page {data.page} of {pages}
              </span>
              <button
                className={styles.pageButton}
                disabled={data.page >= pages}
                onClick={() => goToPage(data.page + 1)}
              >
                Next
              </button>
            </nav>
          )}
        </section>
      </div>
    </div>
  )
}

/** Chips for every active filter ("Text: gta ×", "Xbox ×") plus "Clear all". */
function ActiveFilters({
  params,
  facets,
  onRemove,
}: {
  params: URLSearchParams
  facets: Facets | undefined
  onRemove: (change: (next: URLSearchParams) => void) => void
}) {
  const label = (group: keyof Pick<Facets, 'platforms' | 'regions' | 'kinds'>, value: string) =>
    facets?.[group].find((v) => v.value === value)?.label ?? value

  const chips: { key: string; text: string; remove: (next: URLSearchParams) => void }[] = []
  const q = params.get('q')
  if (q) chips.push({ key: 'q', text: `Text: ${q}`, remove: (n) => n.delete('q') })
  for (const [param, group] of [
    ['platform', 'platforms'],
    ['kind', 'kinds'],
    ['region', 'regions'],
  ] as const) {
    for (const value of params.getAll(param)) {
      chips.push({ key: `${param}=${value}`, text: label(group, value), remove: (n) => n.delete(param, value) })
    }
  }
  const min = params.get('min_price')
  const max = params.get('max_price')
  if (min || max) {
    const text = `${min ? formatPrice(Number(min)) : '0'} – ${max ? formatPrice(Number(max)) : '∞'}`
    chips.push({
      key: 'price',
      text,
      remove: (n) => {
        n.delete('min_price')
        n.delete('max_price')
      },
    })
  }

  if (chips.length === 0) return null
  return (
    <div className={styles.chips}>
      {chips.map((c) => (
        <button key={c.key} className={styles.chip} onClick={() => onRemove(c.remove)} aria-label={`Remove ${c.text}`}>
          {c.text} <span aria-hidden="true">×</span>
        </button>
      ))}
      <button
        className={styles.clear}
        onClick={() =>
          onRemove((n) => {
            for (const key of [...n.keys()]) if (key !== 'sort') n.delete(key)
          })
        }
      >
        Clear all
      </button>
    </div>
  )
}
