import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
import { createBrowserRouter, RouterProvider } from 'react-router'
import { AuthProvider } from './auth/AuthContext'
import { RequireAuth } from './auth/RequireAuth'
import { Layout } from './components/Layout'
import { AccountPage } from './pages/AccountPage'
import { CartPage } from './pages/CartPage'
import { CheckoutCancelPage, CheckoutSuccessPage } from './pages/CheckoutReturnPages'
import { HomePage } from './pages/HomePage'
import { LoginPage } from './pages/LoginPage'
import { NotFoundPage } from './pages/NotFoundPage'
import { OrderPage } from './pages/OrderPage'
import { OrdersPage } from './pages/OrdersPage'
import { ProductPage } from './pages/ProductPage'
import { RegisterPage } from './pages/RegisterPage'
import { StatusPage } from './pages/StatusPage'
import { StorePage } from './pages/StorePage'
// Eneba's own typeface (measured on eneba.com), bundled with the app
// instead of fetched from a font CDN. Only the weights tokens.css uses.
import '@fontsource/metropolis/400.css'
import '@fontsource/metropolis/500.css'
import '@fontsource/metropolis/600.css'
import '@fontsource/metropolis/700.css'
import '@fontsource/metropolis/800.css'
import './styles/global.css'

const queryClient = new QueryClient({
  defaultOptions: {
    // Catalog data changes rarely; 30 s avoids refetching on every navigation.
    queries: { staleTime: 30_000, refetchOnWindowFocus: false },
  },
})

const router = createBrowserRouter([
  {
    element: <Layout />,
    children: [
      { path: '/', element: <HomePage /> },
      { path: '/store', element: <StorePage /> },
      { path: '/product/:slug', element: <ProductPage /> },
      { path: '/login', element: <LoginPage /> },
      { path: '/register', element: <RegisterPage /> },
      // Everything about buying needs an account (no guest cart).
      ...[
        { path: '/account', page: <AccountPage /> },
        { path: '/cart', page: <CartPage /> },
        { path: '/orders', page: <OrdersPage /> },
        { path: '/orders/:id', page: <OrderPage /> },
        { path: '/checkout/success', page: <CheckoutSuccessPage /> },
        { path: '/checkout/cancel', page: <CheckoutCancelPage /> },
      ].map(({ path, page }) => ({ path, element: <RequireAuth>{page}</RequireAuth> })),
      // The day-1 "is everything connected" check, kept for debugging deploys.
      { path: '/status', element: <StatusPage /> },
      { path: '*', element: <NotFoundPage /> },
    ],
  },
])

createRoot(document.getElementById('root')!).render(
  <StrictMode>
    <QueryClientProvider client={queryClient}>
      <AuthProvider>
        <RouterProvider router={router} />
      </AuthProvider>
    </QueryClientProvider>
  </StrictMode>,
)
