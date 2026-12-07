import { Link, useLocation } from 'react-router-dom'

// SignInPrompt asks a visitor to sign in, coming back here afterwards.
export default function SignInPrompt({ action = 'post' }) {
  const { pathname, search } = useLocation()
  const next = encodeURIComponent(pathname + search)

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
