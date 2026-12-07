import { useEffect, useRef, useState } from 'react'
import { Link } from 'react-router-dom'
import { verifyEmail } from '../api/auth'
import { useAuth } from '../auth/useAuth'
import { dropToken, linkClass, readToken } from '../components/auth/form'

// VerifyEmail redeems the link from the sign-up email.
export default function VerifyEmail() {
  const { user, updateUser } = useAuth()
  const [token] = useState(readToken)
  const [state, setState] = useState(() => ({ status: token ? 'working' : 'invalid' }))
  const started = useRef(false)

  useEffect(() => {
    dropToken()
    // Tokens work once, so redeem it once even if the effect runs twice.
    if (!token || started.current) return
    started.current = true

    verifyEmail(token)
      .then((verified) => {
        updateUser(verified)
        setState({ status: 'done' })
      })
      .catch((err) => setState({ status: err.status === 400 ? 'invalid' : 'failed' }))
  }, [token, updateUser])

  return (
    <section className="mx-auto max-w-sm px-6 py-14">
      <p className="mb-2 font-mono text-sm text-accent">[ VERIFY ]</p>
      {state.status === 'working' && <h1 className="text-3xl">Confirming…</h1>}
      {state.status === 'done' && (
        <>
          <h1 className="text-3xl">Email confirmed</h1>
          <p className="mt-4 font-mono text-sm text-text">Thanks. Your account is all set.</p>
          <Link to={user ? '/' : '/login'} className={`mt-6 inline-block font-mono text-sm ${linkClass}`}>
            {user ? 'Continue →' : 'Sign in →'}
          </Link>
        </>
      )}
      {state.status === 'invalid' && (
        <>
          <h1 className="text-3xl">Link expired</h1>
          <p className="mt-4 font-mono text-sm text-text">
            This link was already used, replaced by a newer one, or is more than 24 hours old.
            {user && !user.emailVerified
              ? ' Use “Resend link” at the top of the page to get a new one.'
              : user
                ? ' Your email is already confirmed.'
                : ' Sign in to get a new one.'}
          </p>
          {!user && (
            <Link to="/login" className={`mt-6 inline-block font-mono text-sm ${linkClass}`}>
              Sign in →
            </Link>
          )}
        </>
      )}
      {state.status === 'failed' && (
        <>
          <h1 className="text-3xl">Something went wrong</h1>
          <p className="mt-4 font-mono text-sm text-text">
            We couldn&apos;t confirm your email just now. Open the link from your email again in a minute.
          </p>
        </>
      )}
    </section>
  )
}
