import { NavLink, Outlet, useNavigate } from 'react-router-dom'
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

  // Sign-in is switched off in the nav for now: Grafana and Prometheus are
  // reached at their own hostnames behind Cloudflare Access. /login still works
  // when typed in directly.
  if (!user) {
    return (
      <span
        aria-disabled="true"
        title="Sign-in isn't available yet"
        className="cursor-not-allowed rounded border border-border px-3 py-1 font-mono text-xs tracking-wide text-text opacity-40 select-none"
      >
        LOGIN
      </span>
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
