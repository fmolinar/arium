import { lazy, Suspense } from 'react'

// The Markdown renderer is most of the forum's code, so it loads with the
// first post rather than with the site.
const Markdown = lazy(() => import('./Markdown'))

export default function PostBody({ children }) {
  return (
    <Suspense fallback={<p className="whitespace-pre-wrap break-words text-sm text-text-h">{children}</p>}>
      <Markdown>{children}</Markdown>
    </Suspense>
  )
}
