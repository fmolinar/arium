import { useEffect, useState } from 'react'
import { Link, useNavigate } from 'react-router-dom'
import { resetPassword } from '../api/auth'
import { useAuth } from '../auth/useAuth'
import { dropToken, inputClass, labelClass, linkClass, readToken, sentence, submitClass } from '../components/auth/form'

export default function ResetPassword() {
  const { signIn } = useAuth()
  const navigate = useNavigate()
  const [token] = useState(readToken)
  const [password, setPassword] = useState('')
  const [confirm, setConfirm] = useState('')
  const [error, setError] = useState(null)
  const [expired, setExpired] = useState(!token)
  const [submitting, setSubmitting] = useState(false)

  useEffect(dropToken, [])

  async function handleSubmit(event) {
    event.preventDefault()
    setError(null)
    if (password !== confirm) {
      setError('The passwords don’t match.')
      return
    }

    setSubmitting(true)
    try {
      signIn(await resetPassword({ token, password }))
      navigate('/', { replace: true })
    } catch (err) {
      if (err.status === 400 && /link/.test(err.message)) {
        setExpired(true)
      } else {
        setError(
          err.status === 400
            ? sentence(err.message)
            : err.status === 429
              ? 'Too many attempts. Wait a minute and try again.'
              : 'Couldn’t reset your password. Try again later.',
        )
      }
      setSubmitting(false)
    }
  }

  return (
    <section className="mx-auto max-w-sm px-6 py-14">
      <p className="mb-2 font-mono text-sm text-accent">[ PASSWORD ]</p>
      <h1 className="text-3xl">Choose a new password</h1>

      {expired ? (
        <>
          <p className="mt-4 font-mono text-sm text-text">
            This link was already used, replaced by a newer one, or is more than an hour old.
          </p>
          <Link to="/forgot-password" className={`mt-6 inline-block font-mono text-sm ${linkClass}`}>
            Send a new link →
          </Link>
        </>
      ) : (
        <form onSubmit={handleSubmit} className="mt-8 flex flex-col gap-4">
          <label className={labelClass}>
            NEW PASSWORD (8–72 CHARACTERS)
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
          <label className={labelClass}>
            CONFIRM PASSWORD
            <input
              type="password"
              autoComplete="new-password"
              required
              value={confirm}
              onChange={(e) => setConfirm(e.target.value)}
              className={inputClass}
            />
          </label>

          {error && (
            <p role="alert" className="font-mono text-sm text-red-500">
              {error}
            </p>
          )}

          <button type="submit" disabled={submitting} className={submitClass}>
            {submitting ? 'Saving…' : 'Set password and sign in →'}
          </button>
        </form>
      )}
    </section>
  )
}
