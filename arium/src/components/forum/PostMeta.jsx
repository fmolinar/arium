import { timeAgo } from './time'

export default function PostMeta({ author, createdAt, editedAt, deleted }) {
  return (
    <p className="font-mono text-xs text-text">
      {deleted ? '[deleted]' : (author?.name ?? 'arium news')}
      {' · '}
      <time dateTime={createdAt} title={new Date(createdAt).toLocaleString()}>
        {timeAgo(createdAt)}
      </time>
      {editedAt && !deleted && <span title={new Date(editedAt).toLocaleString()}> · edited</span>}
    </p>
  )
}
