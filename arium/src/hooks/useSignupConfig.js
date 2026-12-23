import { useEffect, useState } from 'react'
import { fetchSignupConfig } from '../api/auth'

let cached = null

// useSignupConfig returns { loading, siteKey, error } for the Turnstile
// widget; siteKey is empty when the API has the check turned off.
export function useSignupConfig() {
  const [state, setState] = useState(() =>
    cached ? { loading: false, siteKey: cached.turnstileSiteKey ?? '', error: null } : { loading: true, siteKey: '', error: null },
  )

  useEffect(() => {
    if (cached) return undefined
    const controller = new AbortController()
    fetchSignupConfig({ signal: controller.signal })
      .then((config) => {
        cached = config
        setState({ loading: false, siteKey: config.turnstileSiteKey ?? '', error: null })
      })
      .catch((error) => {
        if (!controller.signal.aborted) setState({ loading: false, siteKey: '', error })
      })
    return () => controller.abort()
  }, [])

  return state
}
