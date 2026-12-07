import { useEffect, useState } from 'react'
import { Navigate } from 'react-router-dom'
import { fetchOverview } from '../api/admin'
import { useAuth } from '../auth/useAuth'

const REFRESH_MS = 60 * 1000

const linkButton =
  'rounded border border-border px-4 py-2 font-mono text-sm text-text transition-colors hover:border-accent hover:text-accent'

function Panel({ label, title, actions, children }) {
  return (
    <div className="rounded border border-border bg-surface p-5">
      <div className="mb-4 flex flex-wrap items-baseline justify-between gap-3">
        <div>
          <p className="font-mono text-xs text-accent">[ {label} ]</p>
          <h2 className="mt-1 text-lg text-text-h">{title}</h2>
        </div>
        {actions && <div className="flex flex-wrap gap-2">{actions}</div>}
      </div>
      {children}
    </div>
  )
}

function ExternalButton({ href, children }) {
  return (
    <a href={href} target="_blank" rel="noreferrer" className={linkButton}>
      {children} ↗
    </a>
  )
}

function Message({ error, children }) {
  return <p className={`font-mono text-sm ${error ? 'text-red-500' : 'text-text'}`}>{children}</p>
}

// Public URLs come from the API's config; join paths onto them without
// doubling the slash.
function at(base, path) {
  return `${base.replace(/\/$/, '')}${path}`
}

function Dashboards({ grafana }) {
  return (
    <Panel
      label="GRAFANA"
      title="Dashboards"
      actions={grafana.url && <ExternalButton href={grafana.url}>Open Grafana</ExternalButton>}
    >
      {grafana.error ? (
        <Message error>{grafana.error}</Message>
      ) : grafana.dashboards.length === 0 ? (
        <Message>No dashboards provisioned.</Message>
      ) : (
        <ul className="grid gap-3 sm:grid-cols-2">
          {grafana.dashboards.map((d) => {
            const body = (
              <>
                <span className="text-text-h">
                  {d.title}
                  {d.url && ' ↗'}
                </span>
                <span className="font-mono text-xs text-text">{[d.folder, ...d.tags].join(' · ')}</span>
              </>
            )
            const cardClass = 'flex h-full flex-col gap-2 rounded border border-border bg-bg p-4'
            return (
              <li key={d.uid}>
                {d.url ? (
                  <a href={d.url} target="_blank" rel="noreferrer" className={`${cardClass} transition-colors hover:border-accent`}>
                    {body}
                  </a>
                ) : (
                  <div className={cardClass}>{body}</div>
                )}
              </li>
            )
          })}
        </ul>
      )}
    </Panel>
  )
}

function Targets({ prometheus }) {
  const { url } = prometheus

  return (
    <Panel
      label="PROMETHEUS"
      title="Scrape targets"
      actions={
        url && (
          <>
            <ExternalButton href={at(url, '/query')}>Query</ExternalButton>
            <ExternalButton href={at(url, '/targets')}>Targets</ExternalButton>
            <ExternalButton href={at(url, '/alerts')}>Alerts</ExternalButton>
          </>
        )
      }
    >
      {prometheus.error ? (
        <Message error>{prometheus.error}</Message>
      ) : prometheus.targets.length === 0 ? (
        <Message>No active targets.</Message>
      ) : (
        <div className="overflow-x-auto">
          <table className="w-full font-mono text-sm">
            <thead>
              <tr className="border-b border-border text-left text-xs text-text">
                <th className="py-2 pr-4 font-normal">JOB</th>
                <th className="py-2 pr-4 font-normal">ENDPOINT</th>
                <th className="py-2 pr-4 font-normal">STATE</th>
                <th className="py-2 font-normal">LAST SCRAPE</th>
              </tr>
            </thead>
            <tbody>
              {prometheus.targets.map((t) => (
                <tr
                  key={`${t.job}/${t.instance}`}
                  className="border-b border-border last:border-0"
                  title={t.lastError || undefined}
                >
                  <td className="py-2 pr-4 text-text-h">{t.job}</td>
                  <td className="py-2 pr-4 text-text">{t.instance}</td>
                  <td className="py-2 pr-4">
                    <span className={t.health === 'up' ? 'text-green-500' : 'text-red-500'}>● {t.health}</span>
                  </td>
                  <td className="py-2 text-text">
                    {t.lastScrape && !t.lastScrape.startsWith('0001')
                      ? new Date(t.lastScrape).toLocaleTimeString()
                      : '—'}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </Panel>
  )
}

function Profile({ user }) {
  const rows = [
    ['NAME', user.name],
    ['EMAIL', user.email],
    ['ROLE', user.role],
    ['MEMBER SINCE', user.createdAt ? new Date(user.createdAt).toLocaleDateString() : '—'],
  ]

  return (
    <Panel label="PROFILE" title={user.name}>
      <dl className="grid gap-3 font-mono text-sm sm:grid-cols-4">
        {rows.map(([label, value]) => (
          <div key={label}>
            <dt className="text-xs text-text">{label}</dt>
            <dd className="mt-1 break-all text-text-h">{value}</dd>
          </div>
        ))}
      </dl>
    </Panel>
  )
}

export default function Admin() {
  const { token, user, isAdmin, logout } = useAuth()
  const [overview, setOverview] = useState({ loading: true })

  // Re-read the overview every minute so target health stays current.
  useEffect(() => {
    if (!isAdmin) return undefined
    const controller = new AbortController()

    const load = () =>
      fetchOverview(token, { signal: controller.signal })
        .then((data) => setOverview({ data }))
        .catch((err) => {
          if (err.name === 'AbortError') return
          if (err.status === 401) logout()
          else setOverview({ error: err.status === 403 ? 'This account is no longer an admin.' : err.message })
        })

    load()
    const timer = setInterval(load, REFRESH_MS)
    return () => {
      controller.abort()
      clearInterval(timer)
    }
  }, [token, isAdmin, logout])

  if (!user) return <Navigate to="/login?next=/admin" replace />

  const { grafana, prometheus } = overview.data ?? {}

  return (
    <section className="mx-auto max-w-6xl px-6 py-14">
      <p className="mb-2 font-mono text-sm text-accent">[ ADMIN ]</p>
      <h1 className="text-3xl">Ops console</h1>

      {!isAdmin ? (
        <p className="mt-6 font-mono text-sm text-text">This account doesn&apos;t have admin access.</p>
      ) : (
        <div className="mt-8 flex flex-col gap-6">
          <Profile user={user} />

          {overview.loading && <Message>Loading…</Message>}
          {overview.error && <Message error>{overview.error}</Message>}
          {overview.data && !grafana && !prometheus && (
            <Message>Grafana and Prometheus aren&apos;t configured for this API (GRAFANA_URL, PROMETHEUS_URL).</Message>
          )}
          {grafana && <Dashboards grafana={grafana} />}
          {prometheus && <Targets prometheus={prometheus} />}

          {(grafana?.url || prometheus?.url) && (
            <Message>Links open behind Cloudflare Access, which asks you to sign in once per session.</Message>
          )}
        </div>
      )}
    </section>
  )
}
