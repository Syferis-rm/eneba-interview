import { apiGet } from './client'

/** Mirrors backend/internal/catalog.Item */
export type ProductItem = {
  id: number
  slug: string
  title: string
  cover_url: string | null
  kind: string
  platform: Ref
  region: Ref
  /** Lowest in-stock offer, in cents. null = sold out everywhere. */
  min_price_cents: number | null
  msrp_cents: number | null
  discount_percent: number | null
  offer_count: number
}

export type Ref = { slug: string; name: string }

/** Mirrors catalog.Result */
export type ProductList = {
  items: ProductItem[]
  total: number
  page: number
  limit: number
  sort: string
  /** The query as the backend normalized it ("Éldén RING!" → "elden ring"). */
  query: string
  did_you_mean: string | null
}

/** Mirrors catalog.Facets */
export type Facets = {
  platforms: FacetValue[]
  regions: FacetValue[]
  kinds: FacetValue[]
  sorts: { value: string; label: string }[]
  price: { min_cents: number; max_cents: number } | null
}

export type FacetValue = { value: string; label: string; count: number }

export type Suggestions = { query: string; items: ProductItem[] }

/**
 * The store's URL query string IS the API query string (same keys: q,
 * platform, region, kind, min_price, max_price, sort, page), so the store
 * page passes its URLSearchParams straight through. One source of truth,
 * nothing to translate.
 */
export const getProducts = (params: URLSearchParams, signal?: AbortSignal) =>
  apiGet<ProductList>(`/products?${params}`, signal)

export const getFacets = (signal?: AbortSignal) => apiGet<Facets>('/facets', signal)

export const getSuggestions = (q: string, signal?: AbortSignal) =>
  apiGet<Suggestions>(`/search/suggest?${new URLSearchParams({ q })}`, signal)
