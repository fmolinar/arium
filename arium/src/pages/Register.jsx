import { useState } from 'react'
import { Link, Navigate, useLocation, useNavigate } from 'react-router-dom'
import { useAuth } from '../auth/useAuth'
import Turnstile from '../components/auth/Turnstile'
import { inputClass, labelClass, linkClass, safeNext, sentence, submitClass } from '../components/auth/form'
import { useSignupConfig } from '../hooks/useSignupConfig'

export default function Register() {
  const { user, register } = useAuth()
  const navigate = useNavigate()
  const next = safeNext(new URLSearchParams(useLocation().search).get('next'))
  const { siteKey, loading: configLoading, error: configError } = useSignupConfig()

  const [name, setName] = useState('')
  const [email, setEmail] = useState('')
  const [password, setPassword] = useState('')
  const [human, setHuman] = useState(null)
  const [widget, setWidget] = useState(0) // bump to get a fresh Turnstile answer
  const [error, setError] = useState(null)
  const [submitting, setSubmitting] = useState(false)
  const [registered, setRegistered] = useState(null)

  if (registered) {
    return (
      <section className="mx-auto max-w-sm px-6 py-14">
        <p className="mb-2 font-mono text-sm text-accent">[ REGISTER ]</p>
        <h1 className="text-3xl">Check your inbox</h1>
        <p className="mt-4 font-mono text-sm text-text">
          We sent a link to <span className="text-text-h">{registered.email}</span>. Open it to confirm your
          email address. The link expires in 24 hours.
        </p>
        <button type="button" onClick={() => navigate(next ?? '/', { replace: true })} className={submitClass}>
          Continue →
        </button>
      </section>
    )
  }

  // Signing up also signs in; don't redirect away from the form mid-submit.
  if (user && !submitting) {
    return <Navigate to={next ?? '/'} replace />
  }

  const needsHuman = Boolean(siteKey)

  async function handleSubmit(event) {
    event.preventDefault()
    setError(null)
    setSubmitting(true)
    try {
      const created = await register({ name, email, password, turnstileToken: human ?? '' })
      setRegistered(created)
    } catch (err) {
      setError(
        err.status === 409
          ? 'That email already has an account. Sign in, or reset your password.'
          : err.status === 400
            ? sentence(err.message)
            : err.status === 429
              ? 'Too many attempts. Wait a minute and try again.'
              : err.status === 503
                ? 'We couldn’t check that you’re human just now. Try again in a minute.'
                : 'Sign-up failed. Try again later.',
      )
      setSubmitting(false)
      setHuman(null)
      setWidget((n) => n + 1)
    }
  }

  return (
    <section className="mx-auto max-w-sm px-6 py-14">
      <p className="mb-2 font-mono text-sm text-accent">[ REGISTER ]</p>
      <h1 className="text-3xl">Create an account</h1>
      <p className="mt-3 font-mono text-sm text-text">Your name is shown on what you post. Your email isn&apos;t.</p>

      <form onSubmit={handleSubmit} className="mt-8 flex flex-col gap-4">
        <label className={labelClass}>
          NAME
          <input
            autoComplete="nickname"
            required
            maxLength={100}
            value={name}
            onChange={(e) => setName(e.target.value)}
            className={inputClass}
          />
        </label>
        <label className={labelClass}>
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
        <label className={labelClass}>
          PASSWORD (8–72 CHARACTERS)
          <input
            type="password"
            autoComplete="new-password"
            required
            minLength={8}
            maxLength={72}
            value={password}
            onChange={(e) => setPassword(e.target.value)}
            className={inputClass}
          />
        </label>

        <Turnstile
          key={widget}
          siteKey={siteKey}
          action="signup"
          onToken={setHuman}
          onError={() => setError('The human check didn’t load. Disable content blockers for this site, or reload.')}
        />

        <p className="font-mono text-xs text-text">
          By creating an account you agree to the{' '}
          <Link to="/terms" className={linkClass}>
            Terms
          </Link>{' '}
          and{' '}
          <Link to="/privacy" className={linkClass}>
            Privacy Policy
          </Link>
          .
        </p>

        {(error || configError) && (
          <p role="alert" className="font-mono text-sm text-red-500">
            {error ?? 'Sign-up is unavailable right now. Try again later.'}
          </p>
        )}

        <button
          type="submit"
          disabled={submitting || configLoading || Boolean(configError) || (needsHuman && !human)}
          className={submitClass}
        >
          {submitting ? 'Creating account…' : 'Create account →'}
        </button>
      </form>

      <p className="mt-6 font-mono text-sm text-text">
        Have an account?{' '}
        <Link to={next ? `/login?next=${encodeURIComponent(next)}` : '/login'} className={linkClass}>
          Sign in →
        </Link>
      </p>
    </section>
  )
}
