import { Link, Outlet, useSearchParams } from 'react-router'
import styles from './Layout.module.css'
import { SearchBox } from './SearchBox'

// App shell: two-bar header like Eneba (top bar + nav bar), then the page.
// The search box lives here so it is available on every page.
export function Layout() {
  const [params] = useSearchParams()
  const q = params.get('q') ?? ''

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
            <Link to="/login">Log in</Link>
            <span aria-hidden="true">|</span>
            <Link to="/register">Register</Link>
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
