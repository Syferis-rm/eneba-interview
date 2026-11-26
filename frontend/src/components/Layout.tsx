import { Link, Outlet } from 'react-router'
import styles from './Layout.module.css'

// App shell: two-bar header like Eneba (top bar + nav bar), then the page.
// The search box is a placeholder until day 2 wires it to /search/suggest.
export function Layout() {
  return (
    <>
      <header className={styles.header}>
        <div className={`container ${styles.topBar}`}>
          <Link to="/" className={styles.logo} aria-label="Keymarket home">
            <span className={styles.logoMark} aria-hidden="true">K</span>
            keymarket
          </Link>

          <form className={styles.search} role="search" onSubmit={(e) => e.preventDefault()}>
            <svg className={styles.searchIcon} viewBox="0 0 24 24" aria-hidden="true">
              <circle cx="11" cy="11" r="7" fill="none" stroke="currentColor" strokeWidth="2" />
              <path d="m20 20-4-4" stroke="currentColor" strokeWidth="2" strokeLinecap="round" />
            </svg>
            <input
              className={styles.searchInput}
              type="search"
              placeholder="Search for games, gift cards and more"
              aria-label="Search"
            />
          </form>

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
