import { useEffect, useState } from 'react'
import { Link, Navigate, useNavigate, useParams } from 'react-router-dom'
import { errorMessage, fetchArticleDiscussion, replyToArticle } from '../api/forum'
import { useAuth } from '../auth/useAuth'
import Composer from '../components/forum/Composer'
import SignInPrompt from '../components/forum/SignInPrompt'
import ArticleCard from '../components/forum/ArticleCard'

// ForumArticle is a news article's discussion before anyone has replied. Once
// it has a thread, it forwards there.
export default function ForumArticle() {
  const { articleId } = useParams()
  const { token, user } = useAuth()
  const navigate = useNavigate()
  const [discussion, setDiscussion] = useState(null)
  const [loadError, setLoadError] = useState(null)
  const [error, setError] = useState(null)

  useEffect(() => {
    const controller = new AbortController()
    fetchArticleDiscussion(articleId, { signal: controller.signal })
      .then(setDiscussion)
      .catch((err) => {
        if (!controller.signal.aborted) setLoadError(err)
      })
    return () => controller.abort()
  }, [articleId])

  async function postReply(body) {
    setError(null)
    try {
      const { thread } = await replyToArticle(token, articleId, body)
      navigate(`/forum/t/${thread.id}`, { replace: true })
    } catch (err) {
      setError(errorMessage(err, "Couldn't post the reply. Try again later."))
      throw err
    }
  }

  if (loadError) {
    return (
      <section className="mx-auto max-w-3xl px-6 py-14 font-mono text-sm text-text">
        <p>
          {loadError.status === 404
            ? 'That article is no longer in the news feed, and nobody discussed it.'
            : "Couldn't load this discussion."}
        </p>
        <Link to="/news" className="mt-4 inline-block text-accent hover:underline">
          ← back to the news
        </Link>
      </section>
    )
  }

  if (!discussion) {
    return <p className="py-24 text-center font-mono text-xs text-text">Loading…</p>
  }

  if (discussion.thread) {
    return <Navigate to={`/forum/t/${discussion.thread.id}`} replace />
  }

  return (
    <section className="mx-auto flex max-w-3xl flex-col gap-8 px-6 py-14">
      <Link to="/news" className="font-mono text-xs text-text hover:text-accent">
        ← news
      </Link>

      <ArticleCard article={discussion.article} />

      <div className="flex flex-col gap-5">
        <h2 className="font-mono text-sm text-text">0 REPLIES</h2>
        <p className="font-mono text-sm text-text">Nobody has discussed this yet. Start the thread.</p>

        {error && (
          <p role="alert" className="font-mono text-sm text-red-500">
            {error}
          </p>
        )}

        {user?.emailVerified ? (
          <Composer submitLabel="Reply →" onSubmit={postReply} placeholder="What do you make of it?" />
        ) : (
          <SignInPrompt action="start the discussion" />
        )}
      </div>
    </section>
  )
}
