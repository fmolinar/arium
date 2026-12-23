// Pieces shared by the sign-in, sign-up and password pages.

export const inputClass =
  'w-full rounded border border-border bg-surface px-3 py-2 font-mono text-sm text-text-h outline-none transition-colors focus:border-accent'

export const labelClass = 'flex flex-col gap-1.5 font-mono text-xs text-text'

export const submitClass =
  'mt-2 rounded border border-accent bg-accent-bg px-5 py-2.5 font-mono text-sm text-accent transition-colors hover:bg-accent hover:text-bg disabled:opacity-50'

export const linkClass = 'text-accent hover:underline'

// safeNext allows only same-site paths, so ?next= can't send someone to
// another site.
export function safeNext(next) {
  return next?.startsWith('/') && !next.startsWith('//') ? next : null
}

// sentence turns an API message ("email is invalid") into "Email is invalid."
export function sentence(message) {
  const text = message.charAt(0).toUpperCase() + message.slice(1)
  return /[.!?]$/.test(text) ? text : `${text}.`
}

// readToken returns the page's ?token= (from an emailed link).
export function readToken() {
  return new URLSearchParams(window.location.search).get('token')
}

// dropToken removes ?token= from the address bar once it's been read, so the
// one-time link doesn't linger in history or get shared by copying the URL.
export function dropToken() {
  const url = new URL(window.location.href)
  if (!url.searchParams.has('token')) return
  url.searchParams.delete('token')
  window.history.replaceState(window.history.state, '', url.pathname + url.search + url.hash)
}
