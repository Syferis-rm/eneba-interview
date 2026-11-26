import { Link, useNavigate, useSearchParams } from 'react-router'
import { useAuth } from '../auth/AuthContext'
import { safeNext } from '../auth/safeNext'
import { AuthForm } from '../components/AuthForm'

export function RegisterPage() {
  const { register } = useAuth()
  const navigate = useNavigate()
  const [params] = useSearchParams()
  const next = safeNext(params.get('next'))

  return (
    <AuthForm
      title="Create an account"
      fields={[
        { name: 'display_name', label: 'Name', type: 'text', autoComplete: 'nickname' },
        { name: 'email', label: 'Email', type: 'email', autoComplete: 'email' },
        // minLength mirrors the server's rule so most users get instant
        // feedback; the server still checks it.
        { name: 'password', label: 'Password (8+ characters)', type: 'password', autoComplete: 'new-password', minLength: 8 },
      ]}
      submitLabel="Create account"
      onSubmit={async ({ email, password, display_name }) => {
        await register(email, password, display_name)
        navigate(next, { replace: true })
      }}
      footer={
        <>
          Already have an account? <Link to={`/login?${new URLSearchParams({ next })}`}>Log in</Link>
        </>
      }
    />
  )
}
