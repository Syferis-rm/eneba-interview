import { apiDelete, apiGet, apiPut } from './client'

/** Mirrors backend/internal/cart.Cart */
export type Cart = {
  items: CartItem[]
  total_cents: number
  item_count: number
  can_checkout: boolean
}

export type CartItem = {
  offer_id: number
  quantity: number
  unit_price_cents: number
  line_total_cents: number
  price_changed: boolean
  stock: number
  active: boolean
  product: {
    id: number
    slug: string
    title: string
    cover_url: string | null
    platform: string
    region: string
  }
  seller: { name: string; rating: number }
}

/** Same limit as the backend (and the cart_items CHECK constraint). */
export const MAX_QUANTITY = 10

export const getCart = (signal?: AbortSignal) => apiGet<Cart>('/cart', signal)

/** Sets (not adds to) the quantity; every cart endpoint returns the new cart. */
export const setCartItem = (offerId: number, quantity: number) =>
  apiPut<Cart>(`/cart/items/${offerId}`, { quantity })

export const removeCartItem = (offerId: number) => apiDelete<Cart>(`/cart/items/${offerId}`)
