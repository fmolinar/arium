import { useCallback, useEffect, useState } from 'react'
import { fetchMe, login as loginRequest, register as registerRequest, tokenExpiry } from '../api/auth'
import { AuthContext } from './context'

const STORAGE_KEY = 'arium-auth'

// The session is { token, user }. It's dropped once the token expires.
function readStoredSession() {
  try {
    const session = JSON.parse(localStorage.getItem(STORAGE_KEY) ?? 'null')
    if (session?.token && session.user && tokenExpiry(session.token) > Date.now()) {
      return session
    }
  } catch {
    // unreadable or unavailable storage: signed out
  }
  return null
}

function storeSession(session) {
  try {
    if (session) {
      localStorage.setItem(STORAGE_KEY, JSON.stringify(session))
    } else {
      localStorage.removeItem(STORAGE_KEY)
    }
  } catch {
    // localStorage unavailable - the session lasts until the page reloads
  }
}

export function AuthProvider({ children }) {
  const [session, setSession] = useState(() => readStoredSession())

  useEffect(() => storeSession(session), [session])

  const logout = useCallback(() => setSession(null), [])

  // Sign out when the token expires while the page is open.
  useEffect(() => {
    if (!session) return undefined
    const timer = setTimeout(logout, Math.max(0, tokenExpiry(session.token) - Date.now()))
    return () => clearTimeout(timer)
  }, [session, logout])

  // Refresh the stored profile once per load, so a role change shows up and
  // a token the API no longer accepts signs the user out.
  const token = session?.token
  useEffect(() => {
    if (!token) return undefined
    const controller = new AbortController()
    fetchMe(token, { signal: controller.signal })
      .then((user) => setSession((current) => (current?.token === token ? { token, user } : current)))
      .catch((err) => {
        if (err.status === 401) logout()
      })
    return () => controller.abort()
  }, [token, logout])

  const login = useCallback(async (credentials) => {
    const result = await loginRequest(credentials)
    setSession({ token: result.token, user: result.user })
    return result.user
  }, [])

  const register = useCallback(async (details) => {
    const result = await registerRequest(details)
    setSession({ token: result.token, user: result.user })
    return result.user
  }, [])

  // signIn stores a { token, user } the API returned elsewhere, e.g. after a
  // password reset.
  const signIn = useCallback((result) => setSession({ token: result.token, user: result.user }), [])

  // updateUser replaces the stored profile, e.g. once the email is verified.
  const updateUser = useCallback(
    (user) => setSession((current) => (current && current.user.id === user.id ? { ...current, user } : current)),
    [],
  )

  const value = {
    token: session?.token ?? null,
    user: session?.user ?? null,
    isAdmin: session?.user?.role === 'admin',
    login,
    register,
    signIn,
    updateUser,
    logout,
  }

  return <AuthContext.Provider value={value}>{children}</AuthContext.Provider>
}
