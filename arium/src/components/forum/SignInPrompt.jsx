import { Link, useLocation } from 'react-router-dom'
import { useAuth } from '../../auth/useAuth'

// SignInPrompt stands in for a posting form: it asks a visitor to sign in
// (coming back here afterwards), or a signed-in user to confirm their email,
// which the API requires before posting or voting.
export default function SignInPrompt({ action = 'post' }) {
  const { user } = useAuth()
  const { pathname, search } = useLocation()
  const next = encodeURIComponent(pathname + search)

  if (user) {
    return (
      <p className="rounded border border-border bg-surface p-4 font-mono text-sm text-text">
        Confirm your email address to {action}: open the link we sent to {user.email}. Didn&apos;t get it? Use
        “Resend link” at the top of the page.
      </p>
    )
  }

  return (
    <p className="rounded border border-border bg-surface p-4 font-mono text-sm text-text">
      <Link to={`/login?next=${next}`} className="text-accent hover:underline">
        Sign in
      </Link>{' '}
      or{' '}
      <Link to={`/register?next=${next}`} className="text-accent hover:underline">
        create an account
      </Link>{' '}
      to {action}.
    </p>
  )
}
