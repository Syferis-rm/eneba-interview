import { ApiError, apiGet, apiPost } from './client'

export type OrderStatus = 'pending' | 'fulfilled' | 'expired' | 'failed'

/** Mirrors backend/internal/orders.Summary */
export type OrderSummary = {
  id: string
  status: OrderStatus
  total_cents: number
  currency: string
  created_at: string
  paid_at: string | null
  item_count: number
  titles: string[]
}

export type Order = OrderSummary & { items: OrderItem[] }

export type OrderItem = {
  offer_id: number
  product_title: string
  product_slug: string
  seller_name: string
  unit_price_cents: number
  quantity: number
  /** Empty until the order is fulfilled. */
  keys: { id: number; code: string }[]
}

/** One cart line checkout couldn't reserve (409 insufficient_stock). */
export type Shortage = {
  offer_id: number
  title: string
  requested: number
  available: number
}

export const getOrders = async (signal?: AbortSignal) =>
  (await apiGet<{ orders: OrderSummary[] }>('/orders', signal)).orders

export const getOrder = (id: string, signal?: AbortSignal) => apiGet<Order>(`/orders/${id}`, signal)

export const startCheckout = () => apiPost<{ order_id: string; checkout_url: string }>('/checkout')

export const cancelOrder = (id: string) => apiPost<null>(`/orders/${id}/cancel`)

/** The short lines from a failed checkout, or [] for any other error. */
export function shortagesOf(err: unknown): Shortage[] {
  if (!(err instanceof ApiError) || err.code !== 'insufficient_stock') return []
  return (err.detail as { items?: Shortage[] } | null)?.items ?? []
}
