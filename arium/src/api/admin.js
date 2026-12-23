import { ApiError } from './auth'

// fetchOverview returns what the API reads from Grafana and Prometheus:
// { grafana?: { url?, dashboards: [...], error? }, prometheus?: { url?, targets: [...], error? } }.
// A tool is absent when the API isn't configured to reach it; `url` is its
// public address, behind Cloudflare Access.
export async function fetchOverview(token, { signal } = {}) {
  const res = await fetch('/api/v1/admin/overview', {
    headers: { Authorization: `Bearer ${token}` },
    signal,
  })
  const body = await res.json().catch(() => ({}))
  if (!res.ok) {
    throw new ApiError(body.error ?? `request failed: ${res.status}`, res.status)
  }
  return body
}
