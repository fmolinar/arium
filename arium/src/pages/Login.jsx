import { useState } from 'react'
import { Link, Navigate, useLocation, useNavigate } from 'react-router-dom'
import { useAuth } from '../auth/useAuth'

const inputClass =
  'w-full rounded border border-border bg-surface px-3 py-2 font-mono text-sm text-text-h outline-none transition-colors focus:border-accent'

// Only same-site paths, so ?next= can't send someone to another site.
function safeNext(next) {
  return next?.startsWith('/') && !next.startsWith('//') ? next : null
}

export default function Login() {
  const { user, isAdmin, login } = useAuth()
  const navigate = useNavigate()
  const next = safeNext(new URLSearchParams(useLocation().search).get('next'))

  const [email, setEmail] = useState('')
  const [password, setPassword] = useState('')
  const [error, setError] = useState(null)
  const [submitting, setSubmitting] = useState(false)

  if (user) {
    return <Navigate to={next ?? (isAdmin ? '/admin' : '/')} replace />
  }

  async function handleSubmit(event) {
    event.preventDefault()
    setError(null)
    setSubmitting(true)
    try {
      const signedIn = await login({ email, password })
      navigate(next ?? (signedIn.role === 'admin' ? '/admin' : '/'), { replace: true })
    } catch (err) {
      setError(
        err.status === 401
          ? 'Invalid email or password.'
          : err.status === 429
            ? 'Too many attempts. Wait a minute and try again.'
            : 'Sign-in failed. Try again later.',
      )
      setSubmitting(false)
    }
  }

  return (
    <section className="mx-auto max-w-sm px-6 py-14">
      <p className="mb-2 font-mono text-sm text-accent">[ LOGIN ]</p>
      <h1 className="text-3xl">Sign in</h1>
      <p className="mt-3 font-mono text-sm text-text">Welcome back.</p>

      <form onSubmit={handleSubmit} className="mt-8 flex flex-col gap-4">
        <label className="flex flex-col gap-1.5 font-mono text-xs text-text">
          EMAIL
          <input
            type="email"
            autoComplete="email"
            required
            value={email}
            onChange={(e) => setEmail(e.target.value)}
            className={inputClass}
          />
        </label>
        <label className="flex flex-col gap-1.5 font-mono text-xs text-text">
          <span className="flex justify-between">
            PASSWORD
            <Link to="/forgot-password" className="text-accent hover:underline">
              Forgot?
            </Link>
          </span>
          <input
            type="password"
            autoComplete="current-password"
            required
            value={password}
            onChange={(e) => setPassword(e.target.value)}
            className={inputClass}
          />
        </label>

        {error && (
          <p role="alert" className="font-mono text-sm text-red-500">
            {error}
          </p>
        )}

        <button
          type="submit"
          disabled={submitting}
          className="mt-2 rounded border border-accent bg-accent-bg px-5 py-2.5 font-mono text-sm text-accent transition-colors hover:bg-accent hover:text-bg disabled:opacity-50"
        >
          {submitting ? 'Signing in…' : 'Sign in →'}
        </button>
      </form>

      <p className="mt-6 font-mono text-sm text-text">
        No account?{' '}
        <Link to={next ? `/register?next=${encodeURIComponent(next)}` : '/register'} className="text-accent hover:underline">
          Create one →
        </Link>
      </p>
    </section>
  )
}
