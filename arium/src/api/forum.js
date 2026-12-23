import { ApiError } from './auth'
import { TOPICS } from './news'

// Relative URLs, proxied to the backend like the news API (see vite.config.js).
const FORUM_URL = '/api/v1/forum'

// CATEGORIES are General, for threads that don't fit one topic, then the news
// topics (forum.Categories in the API).
export const CATEGORIES = [{ slug: 'general', label: 'General' }, ...TOPICS]

export const CATEGORY_LABELS = Object.fromEntries(CATEGORIES.map((c) => [c.slug, c.label]))

export const SORTS = [
  { slug: 'active', label: 'Active' },
  { slug: 'new', label: 'New' },
  { slug: 'top', label: 'Top' },
]

// Authors can edit a post for this long after creating it (forum.EditWindow).
export const EDIT_WINDOW_MS = 15 * 60 * 1000

async function call(path, { token, method = 'GET', body, signal } = {}) {
  const headers = {}
  if (token) headers.Authorization = `Bearer ${token}`
  if (body !== undefined) headers['Content-Type'] = 'application/json'

  const res = await fetch(`${FORUM_URL}${path}`, {
    method,
    headers,
    body: body === undefined ? undefined : JSON.stringify(body),
    signal,
  })
  if (res.status === 204) return null

  const data = await res.json().catch(() => ({}))
  if (!res.ok) {
    throw new ApiError(data.error ?? `request failed: ${res.status}`, res.status)
  }
  return data
}

function query(params) {
  const search = new URLSearchParams()
  for (const [key, value] of Object.entries(params)) {
    if (value) search.set(key, String(value))
  }
  const s = search.toString()
  return s ? `?${s}` : ''
}

// fetchCategories returns [{ slug, threadCount, lastActivityAt? }].
export async function fetchCategories({ signal } = {}) {
  const { items } = await call('/categories', { signal })
  return items
}

// fetchThreads returns { pinned?: [...], items: [...], nextCursor? }. Pinned
// threads come only with the first page.
export function fetchThreads({ category, sort, cursor, limit, token, signal } = {}) {
  return call(`/threads${query({ category, sort, cursor, limit })}`, { token, signal })
}

export function fetchThread(id, { token, signal } = {}) {
  return call(`/threads/${encodeURIComponent(id)}`, { token, signal })
}

// fetchReplies returns { items: [...], nextCursor? }, oldest first.
export function fetchReplies(threadId, { cursor, limit, token, signal } = {}) {
  return call(`/threads/${encodeURIComponent(threadId)}/replies${query({ cursor, limit })}`, { token, signal })
}

// fetchArticleDiscussion returns { article, thread }; thread is null until
// someone replies.
export function fetchArticleDiscussion(articleId, { token, signal } = {}) {
  return call(`/articles/${encodeURIComponent(articleId)}`, { token, signal })
}

export function createThread(token, { category, title, body }) {
  return call('/threads', { token, method: 'POST', body: { category, title, body } })
}

export function updateThread(token, id, { title, body }) {
  return call(`/threads/${encodeURIComponent(id)}`, { token, method: 'PATCH', body: { title, body } })
}

export function deleteThread(token, id) {
  return call(`/threads/${encodeURIComponent(id)}`, { token, method: 'DELETE' })
}

// moderateThread sets { pinned?, locked? }. Admins only.
export function moderateThread(token, id, flags) {
  return call(`/threads/${encodeURIComponent(id)}/moderation`, { token, method: 'PATCH', body: flags })
}

export function createReply(token, threadId, body) {
  return call(`/threads/${encodeURIComponent(threadId)}/replies`, { token, method: 'POST', body: { body } })
}

// replyToArticle returns { thread, reply }, starting the thread on the first reply.
export function replyToArticle(token, articleId, body) {
  return call(`/articles/${encodeURIComponent(articleId)}/replies`, { token, method: 'POST', body: { body } })
}

export function updateReply(token, id, body) {
  return call(`/replies/${encodeURIComponent(id)}`, { token, method: 'PATCH', body: { body } })
}

export function deleteReply(token, id) {
  return call(`/replies/${encodeURIComponent(id)}`, { token, method: 'DELETE' })
}

// vote adds (up) or withdraws a vote on a thread or reply; returns { score, voted }.
export function vote(token, kind, id, up) {
  return call(`/${kind === 'reply' ? 'replies' : 'threads'}/${encodeURIComponent(id)}/vote`, {
    token,
    method: up ? 'PUT' : 'DELETE',
  })
}

// errorMessage turns an API error into a sentence for the page.
export function errorMessage(err, fallback = 'Something went wrong. Try again later.') {
  switch (err?.status) {
    case 400:
    case 409:
      return err.message.charAt(0).toUpperCase() + err.message.slice(1) + '.'
    case 401:
      return 'Your session expired. Sign in again.'
    case 403:
      return "You can't do that."
    case 404:
      return 'Not found. It may have been deleted.'
    case 413:
      return 'That post is too long.'
    case 429:
      return "You're posting too fast. Wait a minute and try again."
    default:
      return fallback
  }
}
