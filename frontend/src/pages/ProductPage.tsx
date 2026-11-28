import { keepPreviousData, useQuery } from '@tanstack/react-query'
import { useState } from 'react'
import { Link, useLocation, useNavigate, useParams, useSearchParams } from 'react-router'
import { ApiError } from '../api/client'
import { getOffers, getPriceHistory, getProduct } from '../api/product'
import { useAuth } from '../auth/AuthContext'
import { useCart } from '../cart/useCart'
import { EditionSwitcher } from '../components/EditionSwitcher'
import { OfferRow } from '../components/OfferRow'
import { ErrorState, LoadingState } from '../components/PageState'
import { Price } from '../components/Price'
import { PriceChart } from '../components/PriceChart'
import { RowSkeleton, Skeleton } from '../components/Skeleton'
import styles from './ProductPage.module.css'

/**
 * /product/:slug: one SKU and every seller offering it.
 *
 * Three independent requests (product, offers, price history), so the
 * offers table can be re-sorted without reloading the rest, and a slow or
 * failing chart never blocks buying. Offer sort and the in-stock toggle
 * live in the URL like the store's filters.
 */
export function ProductPage() {
  const { slug = '' } = useParams()
  const [params, setParams] = useSearchParams()

  // Only the offer-table params go to the offers endpoint.
  const offerParams = new URLSearchParams()
  for (const key of ['sort', 'in_stock']) {
    const v = params.get(key)
    if (v) offerParams.set(key, v)
  }

  const product = useQuery({
    queryKey: ['product', slug],
    queryFn: ({ signal }) => getProduct(slug, signal),
    // A 404 won't fix itself on retry.
    retry: (count, err) => !(err instanceof ApiError && err.status === 404) && count < 2,
  })
  const offers = useQuery({
    queryKey: ['offers', slug, offerParams.toString()],
    queryFn: ({ signal }) => getOffers(slug, offerParams, signal),
    placeholderData: keepPreviousData,
    enabled: product.isSuccess,
  })
  const history = useQuery({
    queryKey: ['price-history', slug],
    queryFn: ({ signal }) => getPriceHistory(slug, signal),
    enabled: product.isSuccess,
  })

  const { user } = useAuth()
  const { add } = useCart()
  const navigate = useNavigate()
  const location = useLocation()
  // The failed add, shown next to the button that was clicked.
  const [addError, setAddError] = useState<{ offerId: number; message: string } | null>(null)
  const [adding, setAdding] = useState<number | null>(null)

  async function addToCart(offerId: number) {
    if (!user) {
      // No guest cart: sign in first, then come back to this page.
      navigate(`/login?${new URLSearchParams({ next: location.pathname + location.search })}`)
      return
    }
    setAddError(null)
    setAdding(offerId)
    try {
      await add(offerId)
      navigate('/cart')
    } catch (err) {
      setAddError({ offerId, message: err instanceof ApiError ? err.message : 'Could not add to cart.' })
      // Most likely the stock changed under us; show the real numbers.
      void offers.refetch()
    } finally {
      setAdding(null)
    }
  }

  function setParam(key: string, value: string | null) {
    const next = new URLSearchParams(params)
    if (value) next.set(key, value)
    else next.delete(key)
    // replace: re-sorting a table shouldn't add history entries.
    setParams(next, { replace: true })
  }

  if (product.isPending) {
    return (
      <div className={`container ${styles.page}`}>
        <LoadingState label="the product">
          <div className={styles.hero}>
            <Skeleton className={styles.coverSkeleton} />
            <div className={styles.info}>
              <Skeleton className={styles.titleSkeleton} />
              <Skeleton className={styles.chartSkeleton} />
            </div>
            <Skeleton className={styles.buyBoxSkeleton} />
          </div>
          <RowSkeleton />
          <RowSkeleton />
        </LoadingState>
      </div>
    )
  }

  if (product.isError) {
    const notFound = product.error instanceof ApiError && product.error.status === 404
    return (
      <div className={`container ${styles.page}`}>
        {notFound ? (
          <ErrorState title="Product not found">
            <Link to="/store" className={styles.link}>
              Browse the store
            </Link>
          </ErrorState>
        ) : (
          <ErrorState title="Couldn’t load this product" onRetry={() => product.refetch()} />
        )}
      </div>
    )
  }


  const p = product.data
  const best = offers.data?.offers.find((o) => o.is_best)
  const totalOffers = offers.data?.offers.length ?? 0

  return (
    <div className={`container ${styles.page}`}>
      <section className={styles.hero}>
        <div className={styles.cover}>
          {p.cover_url ? <img src={p.cover_url} alt="" className={styles.image} /> : <span>{p.title}</span>}
        </div>

        <div className={styles.info}>
          <h1 className={styles.title}>{p.title}</h1>
          <div className={styles.badges}>
            <span className={styles.badge}>{p.platform.name}</span>
            <span className={`${styles.badge} ${styles.region}`}>{p.region.name}</span>
          </div>
          <p className={styles.activation}>{p.region.activation_note}</p>

          <EditionSwitcher editions={p.editions} />
          {history.data && <PriceChart history={history.data} />}
        </div>

        <aside className={styles.buyBox} aria-label="Price">
          {p.min_price_cents !== null ? (
            <>
              {p.offer_count > 1 && <span className={styles.from}>From</span>}
              <Price cents={p.min_price_cents} className={styles.bigPrice} />
              {p.discount_percent !== null && p.msrp_cents !== null && (
                <span className={styles.saving}>
                  <s className={styles.msrp}>
                    <Price cents={p.msrp_cents} />
                  </s>{' '}
                  You save {p.discount_percent}%
                </span>
              )}
              {/* The best offer is the main call to action. */}
              <button
                type="button"
                className={styles.cta}
                disabled={!best || adding !== null}
                onClick={() => best && addToCart(best.id)}
              >
                {best && adding === best.id ? 'Adding…' : 'Add to cart'}
              </button>
              {best && addError?.offerId === best.id && (
                <span className={styles.addError} role="alert">
                  {addError.message}
                </span>
              )}
              {best && <span className={styles.seller}>Sold by {best.seller.name}</span>}
              <a href="#offers" className={styles.link}>
                Compare {p.offer_count} {p.offer_count === 1 ? 'offer' : 'offers'}
              </a>
            </>
          ) : (
            <span className={styles.soldOutAll}>Out of stock from every seller</span>
          )}
        </aside>
      </section>

      <section id="offers" className={styles.panel} aria-labelledby="offers-title">
        <div className={styles.panelHeader}>
          <h2 id="offers-title" className={styles.panelTitle}>
            Offers {offers.data && <span className={styles.muted}>({totalOffers})</span>}
          </h2>
          {offers.data && (
            <div className={styles.controls}>
              <label className={styles.toggle}>
                <input
                  type="checkbox"
                  checked={params.get('in_stock') === '1'}
                  onChange={(e) => setParam('in_stock', e.target.checked ? '1' : null)}
                />
                In stock only
              </label>
              <select
                className={styles.select}
                aria-label="Sort offers"
                value={offers.data.sort}
                onChange={(e) => setParam('sort', e.target.value === 'price' ? null : e.target.value)}
              >
                {offers.data.sorts.map((s) => (
                  <option key={s.value} value={s.value}>
                    {s.label}
                  </option>
                ))}
              </select>
            </div>
          )}
        </div>

        {offers.isError && <ErrorState title="Couldn’t load offers" onRetry={() => offers.refetch()} />}
        {offers.isPending && (
          <LoadingState label="offers">
            <RowSkeleton />
            <RowSkeleton />
          </LoadingState>
        )}
        {offers.data && totalOffers === 0 && <p className={styles.muted}>No offers in stock right now.</p>}
        {offers.data && totalOffers > 0 && (
          <ul className={offers.isPlaceholderData ? `${styles.offers} ${styles.stale}` : styles.offers}>
            {offers.data.offers.map((o) => (
              <OfferRow
                key={o.id}
                offer={o}
                onAddToCart={(offer) => addToCart(offer.id)}
                adding={adding === o.id}
                error={addError?.offerId === o.id ? addError.message : undefined}
              />
            ))}
          </ul>
        )}
      </section>

      <section className={styles.panel} aria-labelledby="about-title">
        <h2 id="about-title" className={styles.panelTitle}>
          About this product
        </h2>
        <p className={styles.description}>{p.description}</p>
      </section>
    </div>
  )
}
