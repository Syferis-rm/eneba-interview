import { Link } from 'react-router'

export function NotFoundPage() {
  return (
    <section className="container" style={{ paddingBlock: 'var(--space-10)' }}>
      <h1 style={{ fontSize: 'var(--text-display)', marginBottom: 'var(--space-4)' }}>Page not found</h1>
      <Link to="/" style={{ color: 'var(--color-yellow)' }}>
        Back to the homepage
      </Link>
    </section>
  )
}
