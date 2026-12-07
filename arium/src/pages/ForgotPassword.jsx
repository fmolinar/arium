import { useState } from 'react'
import { Link } from 'react-router-dom'
import { forgotPassword } from '../api/auth'
import Turnstile from '../components/auth/Turnstile'
import { inputClass, labelClass, linkClass, sentence, submitClass } from '../components/auth/form'
import { useSignupConfig } from '../hooks/useSignupConfig'

export default function ForgotPassword() {
  const { siteKey, loading: configLoading, error: configError } = useSignupConfig()
  const [email, setEmail] = useState('')
  const [human, setHuman] = useState(null)
  const [widget, setWidget] = useState(0)
  const [error, setError] = useState(null)
  const [submitting, setSubmitting] = useState(false)
  const [sent, setSent] = useState(false)

  async function handleSubmit(event) {
    event.preventDefault()
    setError(null)
    setSubmitting(true)
    try {
      await forgotPassword({ email, turnstileToken: human ?? '' })
      setSent(true)
    } catch (err) {
      setError(
        err.status === 400
          ? sentence(err.message)
          : err.status === 429
            ? 'Too many attempts. Wait a minute and try again.'
            : 'Couldn’t send the link. Try again later.',
      )
      setHuman(null)
      setWidget((n) => n + 1)
    } finally {
      setSubmitting(false)
    }
  }

  return (
    <section className="mx-auto max-w-sm px-6 py-14">
      <p className="mb-2 font-mono text-sm text-accent">[ PASSWORD ]</p>
      <h1 className="text-3xl">Reset your password</h1>

      {sent ? (
        <p className="mt-4 font-mono text-sm text-text">
          If <span className="text-text-h">{email.trim()}</span> has an account, we sent it a link to choose a new
          password. It expires in 1 hour. Nothing arrived? Check your spam folder, or try again in a few minutes.
        </p>
      ) : (
        <form onSubmit={handleSubmit} className="mt-8 flex flex-col gap-4">
          <p className="font-mono text-sm text-text">Enter your account&apos;s email and we&apos;ll send you a link.</p>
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

          <Turnstile key={widget} siteKey={siteKey} action="password_reset" onToken={setHuman} />

          {(error || configError) && (
            <p role="alert" className="font-mono text-sm text-red-500">
              {error ?? 'Password reset is unavailable right now. Try again later.'}
            </p>
          )}

          <button
            type="submit"
            disabled={submitting || configLoading || Boolean(configError) || (Boolean(siteKey) && !human)}
            className={submitClass}
          >
            {submitting ? 'Sending…' : 'Send reset link →'}
          </button>
        </form>
      )}

      <p className="mt-6 font-mono text-sm text-text">
        <Link to="/login" className={linkClass}>
          ← Back to sign in
        </Link>
      </p>
    </section>
  )
}
