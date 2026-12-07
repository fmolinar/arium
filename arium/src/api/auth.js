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

async function post(path, body, token) {
  const headers = { 'Content-Type': 'application/json' }
  if (token) headers.Authorization = `Bearer ${token}`
  const res = await fetch(`${USERS_URL}${path}`, {
    method: 'POST',
    headers,
    body: body === undefined ? undefined : JSON.stringify(body),
  })
  if (res.status === 202) return null
  return parse(res)
}

// fetchSignupConfig returns { turnstileSiteKey? }; no key means no bot check.
export async function fetchSignupConfig({ signal } = {}) {
  return parse(await fetch(`${USERS_URL}/config`, { signal }))
}

// register creates a plain user account and returns { token, user }. The API
// emails a verification link.
export function register({ name, email, password, turnstileToken }) {
  return post('/register', { name, email, password, turnstileToken })
}

// verifyEmail redeems a link's token and returns the updated user.
export function verifyEmail(token) {
  return post('/verify-email', { token })
}

// resendVerification emails the signed-in user a new link.
export function resendVerification(token) {
  return post('/me/verification', undefined, token)
}

// forgotPassword asks for a reset link. It succeeds whether or not the
// address has an account.
export function forgotPassword({ email, turnstileToken }) {
  return post('/forgot-password', { email, turnstileToken })
}

// resetPassword sets a new password from a link's token and returns
// { token, user }, signed in.
export function resetPassword({ token, password }) {
  return post('/reset-password', { token, password })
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
