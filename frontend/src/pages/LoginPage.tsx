import { Link, useNavigate, useSearchParams } from 'react-router'
import { useAuth } from '../auth/AuthContext'
import { safeNext } from '../auth/safeNext'
import { AuthForm } from '../components/AuthForm'

export function LoginPage() {
  const { login } = useAuth()
  const navigate = useNavigate()
  const [params] = useSearchParams()
  const next = safeNext(params.get('next'))

  return (
    <AuthForm
      title="Log in"
      fields={[
        { name: 'email', label: 'Email', type: 'email', autoComplete: 'email' },
        { name: 'password', label: 'Password', type: 'password', autoComplete: 'current-password' },
      ]}
      submitLabel="Log in"
      onSubmit={async ({ email, password }) => {
        await login(email, password)
        navigate(next, { replace: true })
      }}
      footer={
        <>
          New here? <Link to={`/register?${new URLSearchParams({ next })}`}>Create an account</Link>
        </>
      }
    />
  )
}
