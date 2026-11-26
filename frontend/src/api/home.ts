import type { ProductItem } from './catalog'
import { apiGet } from './client'

/**
 * Mirrors backend/internal/home.Block. `component` says which React
 * component renders `data`; its shape depends on the component.
 */
export type Block =
  | BlockBase<'hero_banner', HeroBannerData>
  | BlockBase<'product_rail', ProductRailData>
  | BlockBase<'deal_grid', DealGridData>

type BlockBase<C extends string, D> = {
  id: number
  component: C
  source: string
  title: string
} & ({ status: 'ok'; data: D } | { status: 'error'; data: null })

export type HeroBannerData = {
  banners: { id: number; title: string; subtitle: string; image_url: string; cta_label: string; cta_href: string }[]
}

export type ProductRailData = {
  items: ProductItem[]
  /** Empty when the rail has no store page to link to. */
  see_all_href: string
}

export type DealGridData = {
  deals: {
    product: ProductItem
    offer_id: number
    seller_name: string
    /** This seller's deal price, not the product's lowest price. */
    price_cents: number
    discount_percent: number | null
    badge: string
    ends_at: string | null
  }[]
}

export const getHome = (signal?: AbortSignal) => apiGet<{ blocks: Block[] }>('/home', signal)
