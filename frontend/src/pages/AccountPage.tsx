import { Link } from 'react-router'
import { useAuth } from '../auth/AuthContext'
import styles from './AccountPage.module.css'

// Behind <RequireAuth>, so a user is always present.
export function AccountPage() {
  const { user } = useAuth()
  if (!user) return null

  return (
    <div className={`container ${styles.page}`}>
      <section className={styles.panel}>
        <h1 className={styles.title}>My account</h1>
        <dl className={styles.details}>
          <dt>Name</dt>
          <dd>{user.display_name}</dd>
          <dt>Email</dt>
          <dd>{user.email}</dd>
          <dt>Member since</dt>
          <dd>{new Date(user.created_at).toLocaleDateString('en-GB', { dateStyle: 'long' })}</dd>
        </dl>
        <Link to="/orders" className={styles.link}>
          My orders and keys
        </Link>
      </section>
    </div>
  )
}
