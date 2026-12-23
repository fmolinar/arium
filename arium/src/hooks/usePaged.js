import { useCallback, useEffect, useState } from 'react'

function firstPage(key) {
  return { key, items: [], extra: null, cursor: null, done: false, loading: true, error: null }
}

// usePaged pages through a cursor-paged list, like useNews does for news.
// fetchPage({ cursor, signal }) returns { items, nextCursor?, ...extra }; the
// first page's other fields (e.g. pinned threads) are kept as `extra`.
// Changing key starts over; fetchPage should change only when key does.
export function usePaged(key, fetchPage) {
  const [state, setState] = useState(() => firstPage(key))

  // Reset when the key changes (adjusting state during render, per
  // https://react.dev/learn/you-might-not-need-an-effect).
  if (state.key !== key) {
    setState(firstPage(key))
  }

  const { loading, cursor } = state

  useEffect(() => {
    if (!loading) return undefined

    const controller = new AbortController()
    fetchPage({ cursor, signal: controller.signal })
      .then(({ items, nextCursor, ...extra }) => {
        setState((s) => ({
          ...s,
          items: [...s.items, ...items],
          extra: s.extra ?? extra,
          cursor: nextCursor ?? null,
          done: !nextCursor,
          loading: false,
        }))
      })
      .catch((error) => {
        if (controller.signal.aborted) return
        setState((s) => ({ ...s, error, loading: false }))
      })

    return () => controller.abort()
  }, [fetchPage, cursor, loading])

  const loadMore = useCallback(() => {
    setState((s) => (s.loading || s.done || s.error ? s : { ...s, loading: true }))
  }, [])

  const retry = useCallback(() => {
    setState((s) => (s.error ? { ...s, error: null, loading: true } : s))
  }, [])

  // update changes the loaded items in place, e.g. to add a new reply.
  const update = useCallback((fn) => {
    setState((s) => ({ ...s, items: fn(s.items) }))
  }, [])

  return {
    items: state.items,
    extra: state.extra,
    loading: state.loading,
    error: state.error,
    hasMore: !state.done,
    loadMore,
    retry,
    update,
  }
}
