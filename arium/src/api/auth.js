// Relative URLs, proxied to the backend like the news API (see vite.config.js).
const USERS_URL = '/api/v1/users'

export class ApiError extends Error {
  constructor(message, status) {
    super(message)
    this.status = status
  }
}

async function parse(res) {
  const body = await res.json().catch(() => ({}))
  if (!res.ok) {
    throw new ApiError(body.error ?? `request failed: ${res.status}`, res.status)
  }
  return body
}

// login returns { token, user }.
export async function login({ email, password }) {
  const res = await fetch(`${USERS_URL}/login`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ email, password }),
  })
  return parse(res)
}

export async function fetchMe(token, { signal } = {}) {
  const res = await fetch(`${USERS_URL}/me`, {
    headers: { Authorization: `Bearer ${token}` },
    signal,
  })
  return parse(res)
}

// tokenExpiry returns when a JWT expires, in ms since the epoch, or 0 if it
// can't be read. It doesn't verify the token; the API does that.
export function tokenExpiry(token) {
  try {
    const payload = token.split('.')[1].replace(/-/g, '+').replace(/_/g, '/')
    const { exp } = JSON.parse(atob(payload))
    return typeof exp === 'number' ? exp * 1000 : 0
  } catch {
    return 0
  }
}
