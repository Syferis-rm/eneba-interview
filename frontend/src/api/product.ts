import { apiGet } from './client'
import type { Ref } from './catalog'

/** Mirrors backend/internal/product.Detail */
export type ProductDetail = {
  id: number
  slug: string
  title: string
  description: string
  cover_url: string | null
  kind: string
  platform: Ref
  region: Ref & { activation_note: string }
  msrp_cents: number | null
  release_date: string | null
  /** Cheapest in-stock offer. null = sold out everywhere. */
  min_price_cents: number | null
  discount_percent: number | null
  offer_count: number
  editions: Edition[]
}

export type Edition = {
  slug: string
  platform: Ref
  region: Ref
  min_price_cents: number | null
  current: boolean
}

/** Mirrors product.Offer */
export type Offer = {
  id: number
  seller: {
    id: number
    name: string
    rating: number
    sales_count: number
    joined_at: string
  }
  price_cents: number
  /** Available keys right now. 0 = sold out (listed last, not buyable). */
  stock: number
  /** The cheapest in-stock offer; at most one per product. */
  is_best: boolean
}

export type OffersResponse = {
  sort: string
  sorts: { value: string; label: string }[]
  offers: Offer[]
}

export type PriceHistory = {
  days: number
  points: { day: string; min_price_cents: number }[]
}

const base = (slug: string) => `/products/${encodeURIComponent(slug)}`

export const getProduct = (slug: string, signal?: AbortSignal) => apiGet<ProductDetail>(base(slug), signal)

/** `params` holds the page's own sort / in_stock URL params, passed through. */
export const getOffers = (slug: string, params: URLSearchParams, signal?: AbortSignal) =>
  apiGet<OffersResponse>(`${base(slug)}/offers?${params}`, signal)

export const getPriceHistory = (slug: string, signal?: AbortSignal) =>
  apiGet<PriceHistory>(`${base(slug)}/price-history`, signal)
