import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import * as api from '../api/cart'
import { useAuth } from '../auth/AuthContext'

export const CART = ['cart']

/**
 * The signed-in user's cart, shared by the header badge, the product page
 * and the cart page through one React Query cache entry. Every cart
 * endpoint answers with the whole new cart, so mutations write that
 * straight into the cache instead of refetching.
 *
 * Logged out there is no cart (the backend has no guest cart), so the
 * query doesn't run and `cart` stays undefined.
 */
export function useCart() {
  const { user } = useAuth()
  const queryClient = useQueryClient()

  const cart = useQuery({
    queryKey: CART,
    queryFn: ({ signal }) => api.getCart(signal),
    enabled: !!user,
    // Prices and stock move; don't trust a cart older than a few seconds.
    staleTime: 5_000,
  })

  const save = (c: api.Cart) => queryClient.setQueryData(CART, c)

  const setQuantity = useMutation({
    mutationFn: ({ offerId, quantity }: { offerId: number; quantity: number }) =>
      api.setCartItem(offerId, quantity),
    onSuccess: save,
  })
  const remove = useMutation({
    mutationFn: (offerId: number) => api.removeCartItem(offerId),
    onSuccess: save,
  })

  /** Adds one more of an offer (the backend takes absolute quantities). */
  const add = (offerId: number) => {
    const current = cart.data?.items.find((i) => i.offer_id === offerId)?.quantity ?? 0
    return setQuantity.mutateAsync({ offerId, quantity: Math.min(current + 1, api.MAX_QUANTITY) })
  }

  return { cart, add, setQuantity, remove }
}
