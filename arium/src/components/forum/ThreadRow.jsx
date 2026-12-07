import { Link } from 'react-router-dom'
import { TOPICS } from '../../api/news'
import PostMeta from './PostMeta'
import { timeAgo } from './time'

const LABELS = Object.fromEntries(TOPICS.map((t) => [t.slug, t.label]))

export default function ThreadRow({ thread }) {
  return (
    <li className="flex gap-4 rounded-lg border border-border bg-surface p-4">
      <div className="flex min-w-12 flex-col items-center font-mono text-xs text-text" title="Upvotes">
        <span aria-hidden="true">▲</span>
        <span className={thread.voted ? 'text-accent' : ''}>{thread.score}</span>
      </div>

      <div className="flex min-w-0 flex-1 flex-col gap-1.5">
        <div className="flex flex-wrap items-center gap-2 font-mono text-xs">
          {thread.pinned && <span className="text-accent">📌 pinned</span>}
          {thread.locked && <span className="text-text">🔒 locked</span>}
          <span className="rounded-full border border-accent-border bg-accent-bg px-2 py-0.5 text-accent">
            #{LABELS[thread.category] ?? thread.category}
          </span>
          {thread.article && (
            <span className="rounded-full border border-border px-2 py-0.5 text-text">news · {thread.article.source}</span>
          )}
        </div>

        <h3 className="text-base leading-snug">
          <Link to={`/forum/t/${thread.id}`} className="hover:text-accent">
            {thread.title}
          </Link>
        </h3>

        <div className="flex flex-wrap items-center justify-between gap-2">
          <PostMeta author={thread.author} createdAt={thread.createdAt} deleted={thread.deleted} />
          <span className="font-mono text-xs text-text">
            {thread.replyCount} {thread.replyCount === 1 ? 'reply' : 'replies'} · active {timeAgo(thread.lastActivityAt)}
          </span>
        </div>
      </div>
    </li>
  )
}
