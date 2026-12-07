import { useCallback, useEffect, useState } from 'react'
import { Link, useNavigate, useParams } from 'react-router-dom'
import {
  createReply,
  deleteReply,
  deleteThread,
  EDIT_WINDOW_MS,
  errorMessage,
  fetchReplies,
  fetchThread,
  moderateThread,
  updateReply,
  updateThread,
} from '../api/forum'
import { TOPICS } from '../api/news'
import { useAuth } from '../auth/useAuth'
import Composer from '../components/forum/Composer'
import { inputClass, quietButtonClass } from '../components/forum/styles'
import ArticleCard from '../components/forum/ArticleCard'
import PostBody from '../components/forum/PostBody'
import PostMeta from '../components/forum/PostMeta'
import SignInPrompt from '../components/forum/SignInPrompt'
import VoteButton from '../components/forum/VoteButton'
import { usePaged } from '../hooks/usePaged'

const PAGE_SIZE = 50
const LABELS = Object.fromEntries(TOPICS.map((t) => [t.slug, t.label]))

function editable(post, user) {
  return (
    user &&
    !post.deleted &&
    post.author?.id === user.id &&
    Date.now() - new Date(post.createdAt).getTime() < EDIT_WINDOW_MS
  )
}

function ErrorLine({ error }) {
  if (!error) return null
  return (
    <p role="alert" className="font-mono text-sm text-red-500">
      {error}
    </p>
  )
}

function ThreadPost({ thread, onChange, onError }) {
  const { token, user, isAdmin } = useAuth()
  const navigate = useNavigate()
  const [editing, setEditing] = useState(false)
  const [title, setTitle] = useState(thread.title)

  const own = user && thread.author?.id === user.id

  async function save(body) {
    try {
      onChange(await updateThread(token, thread.id, { title, body }))
      setEditing(false)
    } catch (err) {
      onError(errorMessage(err))
      throw err
    }
  }

  async function remove() {
    if (!window.confirm('Delete this thread? Replies stay visible under a placeholder.')) return
    try {
      await deleteThread(token, thread.id)
      navigate('/forum')
    } catch (err) {
      onError(errorMessage(err))
    }
  }

  async function moderate(flags) {
    try {
      onChange(await moderateThread(token, thread.id, flags))
    } catch (err) {
      onError(errorMessage(err))
    }
  }

  return (
    <article className="flex flex-col gap-4">
      <div className="flex flex-wrap items-center gap-2 font-mono text-xs">
        <Link
          to={`/forum?category=${thread.category}`}
          className="rounded-full border border-accent-border bg-accent-bg px-2 py-0.5 text-accent"
        >
          #{LABELS[thread.category] ?? thread.category}
        </Link>
        {thread.pinned && <span className="text-accent">📌 pinned</span>}
        {thread.locked && <span className="text-text">🔒 locked</span>}
      </div>

      {thread.article ? (
        <ArticleCard article={thread.article} />
      ) : editing ? (
        <input value={title} onChange={(e) => setTitle(e.target.value)} maxLength={120} className={`${inputClass} text-lg`} />
      ) : (
        <h1 className="text-3xl leading-tight">{thread.title}</h1>
      )}

      <div className="flex gap-4">
        <VoteButton key={`${thread.id}|${thread.score}|${thread.voted}`} kind="thread" post={thread} onError={(err) => onError(errorMessage(err))} />
        <div className="flex min-w-0 flex-1 flex-col gap-3">
          <PostMeta author={thread.author} createdAt={thread.createdAt} editedAt={thread.editedAt} deleted={thread.deleted} />
          {editing ? (
            <Composer initial={thread.body} submitLabel="Save" rows={10} onSubmit={save} onCancel={() => setEditing(false)} />
          ) : thread.deleted ? (
            <p className="font-mono text-sm text-text">This thread was deleted.</p>
          ) : (
            thread.body && <PostBody>{thread.body}</PostBody>
          )}

          {!editing && (
            <div className="flex flex-wrap gap-4">
              {!thread.article && editable(thread, user) && (
                <button type="button" onClick={() => setEditing(true)} className={quietButtonClass}>
                  edit
                </button>
              )}
              {!thread.deleted && (own || isAdmin) && (
                <button type="button" onClick={remove} className={quietButtonClass}>
                  delete
                </button>
              )}
              {isAdmin && !thread.deleted && (
                <>
                  <button type="button" onClick={() => moderate({ pinned: !thread.pinned })} className={quietButtonClass}>
                    {thread.pinned ? 'unpin' : 'pin'}
                  </button>
                  <button type="button" onClick={() => moderate({ locked: !thread.locked })} className={quietButtonClass}>
                    {thread.locked ? 'unlock' : 'lock'}
                  </button>
                </>
              )}
            </div>
          )}
        </div>
      </div>
    </article>
  )
}

function ReplyItem({ reply, onChange, onError }) {
  const { token, user, isAdmin } = useAuth()
  const [editing, setEditing] = useState(false)
  const own = user && reply.author?.id === user.id

  async function save(body) {
    try {
      onChange(await updateReply(token, reply.id, body))
      setEditing(false)
    } catch (err) {
      onError(errorMessage(err))
      throw err
    }
  }

  async function remove() {
    if (!window.confirm('Delete this reply?')) return
    try {
      await deleteReply(token, reply.id)
      onChange({ ...reply, deleted: true, body: '', author: null })
    } catch (err) {
      onError(errorMessage(err))
    }
  }

  return (
    <li id={`reply-${reply.id}`} className="flex gap-4 border-t border-border pt-5">
      <VoteButton key={`${reply.id}|${reply.score}|${reply.voted}`} kind="reply" post={reply} onError={(err) => onError(errorMessage(err))} />
      <div className="flex min-w-0 flex-1 flex-col gap-2">
        <PostMeta author={reply.author} createdAt={reply.createdAt} editedAt={reply.editedAt} deleted={reply.deleted} />
        {editing ? (
          <Composer initial={reply.body} submitLabel="Save" onSubmit={save} onCancel={() => setEditing(false)} />
        ) : reply.deleted ? (
          <p className="font-mono text-sm text-text">This reply was deleted.</p>
        ) : (
          <PostBody>{reply.body}</PostBody>
        )}
        {!editing && !reply.deleted && (own || isAdmin) && (
          <div className="flex gap-4">
            {editable(reply, user) && (
              <button type="button" onClick={() => setEditing(true)} className={quietButtonClass}>
                edit
              </button>
            )}
            <button type="button" onClick={remove} className={quietButtonClass}>
              delete
            </button>
          </div>
        )}
      </div>
    </li>
  )
}

export default function ForumThread() {
  const { id } = useParams()
  const { token, user } = useAuth()
  const [thread, setThread] = useState(null)
  const [loadError, setLoadError] = useState(null)
  const [error, setError] = useState(null)
  const [notice, setNotice] = useState(null)

  useEffect(() => {
    const controller = new AbortController()
    fetchThread(id, { token, signal: controller.signal })
      .then((t) => {
        setThread(t)
        setLoadError(null)
      })
      .catch((err) => {
        if (!controller.signal.aborted) setLoadError(err)
      })
    return () => controller.abort()
  }, [id, token])

  const fetchPage = useCallback(
    ({ cursor, signal }) => fetchReplies(id, { cursor, limit: PAGE_SIZE, token, signal }),
    [id, token],
  )
  const replies = usePaged(`${id}|${token}`, fetchPage)
  const { update } = replies

  const replaceReply = useCallback((next) => update((items) => items.map((r) => (r.id === next.id ? next : r))), [update])

  async function postReply(body) {
    setError(null)
    setNotice(null)
    try {
      const reply = await createReply(token, id, body)
      setThread((t) => ({ ...t, replyCount: t.replyCount + 1 }))
      if (replies.hasMore) {
        setNotice('Reply posted. Load the remaining replies to see it.')
      } else {
        update((items) => [...items, reply])
      }
    } catch (err) {
      setError(errorMessage(err, "Couldn't post the reply. Try again later."))
      throw err
    }
  }

  if (loadError) {
    return (
      <section className="mx-auto max-w-3xl px-6 py-14 font-mono text-sm text-text">
        <p>{errorMessage(loadError, "Couldn't load this thread.")}</p>
        <Link to="/forum" className="mt-4 inline-block text-accent hover:underline">
          ← back to the forum
        </Link>
      </section>
    )
  }

  if (!thread) {
    return <p className="py-24 text-center font-mono text-xs text-text">Loading…</p>
  }

  return (
    <section className="mx-auto flex max-w-3xl flex-col gap-8 px-6 py-14">
      <Link to="/forum" className="font-mono text-xs text-text hover:text-accent">
        ← forum
      </Link>

      <ThreadPost key={thread.id} thread={thread} onChange={setThread} onError={setError} />

      <div className="flex flex-col gap-5">
        <h2 className="font-mono text-sm text-text">
          {thread.replyCount} {thread.replyCount === 1 ? 'REPLY' : 'REPLIES'}
        </h2>

        <ul className="flex flex-col gap-5">
          {replies.items.map((r) => (
            <ReplyItem key={r.id} reply={r} onChange={replaceReply} onError={setError} />
          ))}
        </ul>

        <div className="text-center font-mono text-xs text-text">
          {replies.error ? (
            <>
              Couldn&apos;t load replies.{' '}
              <button type="button" onClick={replies.retry} className="text-accent hover:underline">
                Retry
              </button>
            </>
          ) : replies.loading ? (
            'Loading…'
          ) : replies.hasMore ? (
            <button type="button" onClick={replies.loadMore} className="text-accent hover:underline">
              Load more replies
            </button>
          ) : null}
        </div>

        <ErrorLine error={error} />
        {notice && <p className="font-mono text-sm text-text">{notice}</p>}

        {thread.deleted ? null : thread.locked ? (
          <p className="font-mono text-sm text-text">🔒 This thread is locked. No new replies.</p>
        ) : user?.emailVerified ? (
          <Composer submitLabel="Reply →" onSubmit={postReply} placeholder="Add to the discussion" />
        ) : (
          <SignInPrompt action="reply" />
        )}
      </div>
    </section>
  )
}
