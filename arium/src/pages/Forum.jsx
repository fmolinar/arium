import { useCallback, useEffect, useState } from 'react'
import { Link, useSearchParams } from 'react-router-dom'
import { fetchCategories, fetchThreads, SORTS } from '../api/forum'
import { TOPICS } from '../api/news'
import { useAuth } from '../auth/useAuth'
import ThreadRow from '../components/forum/ThreadRow'
import { buttonClass } from '../components/forum/styles'
import { usePaged } from '../hooks/usePaged'

const PAGE_SIZE = 20
const VALID_CATEGORIES = new Set(TOPICS.map((t) => t.slug))
const VALID_SORTS = new Set(SORTS.map((s) => s.slug))

function pillClass(active) {
  return `rounded-full border px-3 py-1 font-mono text-xs transition-colors ${
    active ? 'border-accent bg-accent-bg text-accent' : 'border-border text-text hover:border-accent hover:text-accent'
  }`
}

export default function Forum() {
  const { token } = useAuth()
  const [params, setParams] = useSearchParams()
  const category = VALID_CATEGORIES.has(params.get('category')) ? params.get('category') : ''
  const sort = VALID_SORTS.has(params.get('sort')) ? params.get('sort') : 'active'

  const [counts, setCounts] = useState({})
  useEffect(() => {
    const controller = new AbortController()
    fetchCategories({ signal: controller.signal })
      .then((items) => setCounts(Object.fromEntries(items.map((c) => [c.slug, c.threadCount]))))
      .catch(() => {}) // counts are decoration; the list reports errors
    return () => controller.abort()
  }, [])

  const fetchPage = useCallback(
    ({ cursor, signal }) => fetchThreads({ category, sort, cursor, limit: PAGE_SIZE, token, signal }),
    [category, sort, token],
  )
  const { items, extra, loading, error, hasMore, loadMore, retry } = usePaged(`${category}|${sort}|${token}`, fetchPage)
  const pinned = extra?.pinned ?? []

  function select(next) {
    const merged = { category, sort, ...next }
    const search = {}
    if (merged.category) search.category = merged.category
    if (merged.sort !== 'active') search.sort = merged.sort
    setParams(search)
  }

  const total = Object.values(counts).reduce((a, b) => a + b, 0)
  const empty = !loading && !error && items.length === 0 && pinned.length === 0

  return (
    <section className="mx-auto max-w-4xl px-6 py-14">
      <div className="flex flex-wrap items-end justify-between gap-4">
        <div>
          <p className="mb-2 font-mono text-sm text-accent">[ FORUM ]</p>
          <h1 className="text-3xl">Forum</h1>
          <p className="mt-2 font-mono text-sm text-text">Questions, war stories and the news, discussed.</p>
        </div>
        <Link to={category ? `/forum/new?category=${category}` : '/forum/new'} className={buttonClass}>
          + New thread
        </Link>
      </div>

      <div className="mt-8 flex flex-wrap gap-2">
        <button type="button" onClick={() => select({ category: '' })} className={pillClass(!category)}>
          All{total ? ` · ${total}` : ''}
        </button>
        {TOPICS.map((t) => (
          <button key={t.slug} type="button" onClick={() => select({ category: t.slug })} className={pillClass(category === t.slug)}>
            {t.label}
            {counts[t.slug] ? ` · ${counts[t.slug]}` : ''}
          </button>
        ))}
      </div>

      <div className="mt-4 flex gap-4 font-mono text-xs" role="tablist" aria-label="Sort threads">
        {SORTS.map((s) => (
          <button
            key={s.slug}
            type="button"
            role="tab"
            aria-selected={sort === s.slug}
            onClick={() => select({ sort: s.slug })}
            className={sort === s.slug ? 'text-accent' : 'text-text hover:text-text-h'}
          >
            [ {s.label} ]
          </button>
        ))}
      </div>

      <ul className="mt-6 flex flex-col gap-3">
        {pinned.map((t) => (
          <ThreadRow key={t.id} thread={t} />
        ))}
        {items.map((t) => (
          <ThreadRow key={t.id} thread={t} />
        ))}
      </ul>

      {empty && (
        <p className="py-12 text-center font-mono text-sm text-text">
          No threads yet.{' '}
          <Link to={category ? `/forum/new?category=${category}` : '/forum/new'} className="text-accent hover:underline">
            Start one →
          </Link>
        </p>
      )}

      <div className="py-8 text-center font-mono text-xs text-text">
        {error ? (
          <>
            Couldn&apos;t load threads.{' '}
            <button type="button" onClick={retry} className="text-accent hover:underline">
              Retry
            </button>
          </>
        ) : loading ? (
          'Loading…'
        ) : hasMore ? (
          <button type="button" onClick={loadMore} className="text-accent hover:underline">
            Load more
          </button>
        ) : null}
      </div>
    </section>
  )
}
