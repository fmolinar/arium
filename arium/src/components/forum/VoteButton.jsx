import { useState } from 'react'
import { vote } from '../../api/forum'
import { useAuth } from '../../auth/useAuth'

// VoteButton shows a post's score and toggles the viewer's upvote. Visitors,
// users who haven't confirmed their email, and authors see the score but
// can't vote.
export default function VoteButton({ kind, post, onError }) {
  const { token, user } = useAuth()
  const [state, setState] = useState({ score: post.score, voted: post.voted })
  const [busy, setBusy] = useState(false)

  const own = user && post.author?.id === user.id
  const disabled = !user?.emailVerified || own || post.deleted || busy
  const title = !user
    ? 'Sign in to vote'
    : !user.emailVerified
      ? 'Confirm your email to vote'
      : own
        ? "You can't vote for your own post"
        : state.voted
          ? 'Remove your vote'
          : 'Upvote'

  async function toggle() {
    const up = !state.voted
    const previous = state
    setState({ score: state.score + (up ? 1 : -1), voted: up })
    setBusy(true)
    try {
      setState(await vote(token, kind, post.id, up))
    } catch (err) {
      setState(previous)
      onError?.(err)
    } finally {
      setBusy(false)
    }
  }

  return (
    <button
      type="button"
      onClick={toggle}
      disabled={disabled}
      aria-pressed={state.voted}
      title={title}
      className={[
        'flex min-w-10 flex-col items-center rounded border px-2 py-1 font-mono text-xs transition-colors',
        state.voted ? 'border-accent text-accent' : 'border-border text-text',
        disabled ? 'cursor-default' : 'hover:border-accent hover:text-accent',
      ].join(' ')}
    >
      <span aria-hidden="true">▲</span>
      <span>{state.score}</span>
    </button>
  )
}
