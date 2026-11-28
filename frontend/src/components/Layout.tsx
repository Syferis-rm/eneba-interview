import { Link, Outlet, useNavigate, useSearchParams } from 'react-router'
import { useAuth } from '../auth/AuthContext'
import { useCart } from '../cart/useCart'
import styles from './Layout.module.css'
import { SearchBox } from './SearchBox'

// App shell: two-bar header like Eneba (top bar + nav bar), then the page.
// The search box lives here so it is available on every page.
export function Layout() {
  const [params] = useSearchParams()
  const q = params.get('q') ?? ''
  const { user, logout } = useAuth()
  const { cart } = useCart()
  const count = cart.data?.item_count ?? 0
  const navigate = useNavigate()

  return (
    <>
      <header className={styles.header}>
        <div className={`container ${styles.topBar}`}>
          <Link to="/" className={styles.logo} aria-label="Keymarket home">
            <span className={styles.logoMark} aria-hidden="true">K</span>
            keymarket
          </Link>

          {/* On /store?q=… the box shows what was searched. Keyed by q so
              navigating to another search (back button, "did you mean")
              resets the box instead of syncing state in an effect. */}
          <SearchBox key={q} initialQuery={q} />

          <nav className={styles.account} aria-label="Account">
            <span className={styles.locale}>English | EUR</span>
            {/* Nothing until /auth/me answers, so the header doesn't flash
                "Log in" for a user who is actually logged in. */}
            {user === undefined ? null : user ? (
              <>
                <Link to="/account">{user.display_name}</Link>
                <span aria-hidden="true">|</span>
                <Link to="/orders">Orders</Link>
                <span aria-hidden="true">|</span>
                <button
                  type="button"
                  className={styles.linkButton}
                  onClick={async () => {
                    await logout()
                    navigate('/')
                  }}
                >
                  Log out
                </button>
              </>
            ) : (
              <>
                <Link to="/login">Log in</Link>
                <span aria-hidden="true">|</span>
                <Link to="/register">Register</Link>
              </>
            )}
            {/* Logged out, the cart link leads to login (the route is guarded). */}
            <Link to="/cart" className={styles.cart} aria-label={`Cart, ${count} ${count === 1 ? 'item' : 'items'}`}>
              Cart
              {count > 0 && <span className={styles.cartCount}>{count}</span>}
            </Link>
          </nav>
        </div>
      </header>

      <nav className={styles.navBar} aria-label="Categories">
        <div className={`container ${styles.navLinks}`}>
          <Link to="/store">Store</Link>
          <Link to="/store?kind=game">Games</Link>
          <Link to="/store?kind=gift_card">Gift cards</Link>
          <Link to="/store?kind=subscription">Subscriptions</Link>
        </div>
      </nav>

      <main>
        <Outlet />
      </main>
    </>
  )
}
