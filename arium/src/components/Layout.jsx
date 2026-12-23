import { useState } from 'react'
import { NavLink, Outlet, useNavigate } from 'react-router-dom'
import { resendVerification } from '../api/auth'
import { useAuth } from '../auth/useAuth'
import Logo from './Logo'
import ThemeToggle from './ThemeToggle'

const NAV_LINKS = [
  { to: '/news', label: 'NEWS' },
  { to: '/forum', label: 'FORUM' },
  { to: '/about', label: 'ABOUT' },
]

function navLinkClass({ isActive }) {
  return [
    'font-mono text-sm tracking-wide transition-colors',
    isActive ? 'text-accent' : 'text-text hover:text-text-h',
  ].join(' ')
}

const accountButton =
  'rounded border border-border px-3 py-1 font-mono text-xs tracking-wide text-text transition-colors hover:border-accent hover:text-accent'

function AccountNav() {
  const { user, isAdmin, logout } = useAuth()
  const navigate = useNavigate()

  if (!user) {
    return (
      <>
        <NavLink to="/login" className={accountButton}>
          LOGIN
        </NavLink>
        <NavLink
          to="/register"
          className="rounded border border-accent bg-accent-bg px-3 py-1 font-mono text-xs tracking-wide text-accent transition-colors hover:bg-accent hover:text-bg"
        >
          SIGN UP
        </NavLink>
      </>
    )
  }

  return (
    <>
      {isAdmin && (
        <NavLink to="/admin" className={navLinkClass}>
          [ ADMIN ]
        </NavLink>
      )}
      <button
        type="button"
        onClick={() => {
          logout()
          navigate('/')
        }}
        title={`Signed in as ${user.email}`}
        className={accountButton}
      >
        LOGOUT
      </button>
    </>
  )
}

// VerifyBanner reminds a signed-in user to confirm their email, and resends
// the link on request.
function VerifyBanner() {
  const { token, user } = useAuth()
  const [status, setStatus] = useState('idle')

  if (!user || user.emailVerified) return null

  async function resend() {
    setStatus('sending')
    try {
      await resendVerification(token)
      setStatus('sent')
    } catch (err) {
      setStatus(err.status === 429 ? 'limited' : 'failed')
    }
  }

  return (
    <div role="status" className="border-b border-accent-border bg-accent-bg">
      <p className="mx-auto max-w-6xl px-6 py-2 font-mono text-xs text-text-h">
        Confirm your email: we sent a link to {user.email}.{' '}
        {status === 'sent' ? (
          <span className="text-accent">New link sent.</span>
        ) : status === 'limited' ? (
          <span>Wait a minute before asking again.</span>
        ) : (
          <button type="button" onClick={resend} disabled={status === 'sending'} className="text-accent hover:underline">
            {status === 'failed' ? 'Couldn’t send. Try again' : status === 'sending' ? 'Sending…' : 'Resend link'}
          </button>
        )}
      </p>
    </div>
  )
}

export default function Layout() {
  return (
    <div className="flex min-h-screen flex-col bg-bg text-text">
      <header className="border-b border-border">
        <div className="mx-auto flex max-w-6xl items-center justify-between px-6 py-4">
          <NavLink to="/" className="flex items-center gap-2.5 font-mono text-lg font-bold text-text-h">
            <Logo />
            <span>
              arium<span className="text-accent">_</span>
            </span>
          </NavLink>

          <nav className="flex flex-wrap items-center justify-end gap-x-6 gap-y-2">
            {NAV_LINKS.map(({ to, label }) => (
              <NavLink key={to} to={to} className={navLinkClass}>
                [ {label} ]
              </NavLink>
            ))}
            <AccountNav />
            <ThemeToggle />
          </nav>
        </div>
      </header>
      <VerifyBanner />

      <main className="flex-1">
        <Outlet />
      </main>

      <footer className="border-t border-border">
        <div className="mx-auto flex max-w-6xl flex-col gap-1 px-6 py-6 font-mono text-xs text-text sm:flex-row sm:items-center sm:justify-between">
          <span>© {new Date().getFullYear()} arium</span>
          <nav className="flex gap-4">
            <NavLink to="/terms" className="hover:text-accent">
              Terms
            </NavLink>
            <NavLink to="/privacy" className="hover:text-accent">
              Privacy
            </NavLink>
          </nav>
          <span>DevOps · SRE · GitOps · DevSecOps · Networking</span>
        </div>
      </footer>
    </div>
  )
}
