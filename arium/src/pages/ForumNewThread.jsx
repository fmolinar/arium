import { useState } from 'react'
import { Link, useNavigate, useSearchParams } from 'react-router-dom'
import { createThread, errorMessage } from '../api/forum'
import { TOPICS } from '../api/news'
import { useAuth } from '../auth/useAuth'
import Composer from '../components/forum/Composer'
import { inputClass } from '../components/forum/styles'
import SignInPrompt from '../components/forum/SignInPrompt'

export default function ForumNewThread() {
  const { token, user } = useAuth()
  const navigate = useNavigate()
  const [params] = useSearchParams()

  const initial = TOPICS.some((t) => t.slug === params.get('category')) ? params.get('category') : TOPICS[0].slug
  const [category, setCategory] = useState(initial)
  const [title, setTitle] = useState('')
  const [error, setError] = useState(null)

  async function submit(body) {
    setError(null)
    if (title.trim().length < 5) {
      setError('Give the thread a title of at least 5 characters.')
      throw new Error('title too short')
    }
    try {
      const thread = await createThread(token, { category, title, body })
      navigate(`/forum/t/${thread.id}`)
    } catch (err) {
      setError(errorMessage(err, "Couldn't post the thread. Try again later."))
      throw err
    }
  }

  return (
    <section className="mx-auto max-w-3xl px-6 py-14">
      <Link to="/forum" className="font-mono text-xs text-text hover:text-accent">
        ← forum
      </Link>
      <h1 className="mt-4 text-3xl">New thread</h1>

      {!user?.emailVerified ? (
        <div className="mt-8">
          <SignInPrompt action="start a thread" />
        </div>
      ) : (
        <div className="mt-8 flex flex-col gap-4">
          <label className="flex flex-col gap-1.5 font-mono text-xs text-text">
            CATEGORY
            <select value={category} onChange={(e) => setCategory(e.target.value)} className={inputClass}>
              {TOPICS.map((t) => (
                <option key={t.slug} value={t.slug}>
                  {t.label}
                </option>
              ))}
            </select>
          </label>
          <label className="flex flex-col gap-1.5 font-mono text-xs text-text">
            TITLE
            <input
              value={title}
              onChange={(e) => setTitle(e.target.value)}
              minLength={5}
              maxLength={120}
              required
              className={inputClass}
            />
          </label>
          <div className="flex flex-col gap-1.5 font-mono text-xs text-text">
            BODY
            <Composer submitLabel="Post thread →" rows={10} onSubmit={submit} />
          </div>
          {error && (
            <p role="alert" className="font-mono text-sm text-red-500">
              {error}
            </p>
          )}
        </div>
      )}
    </section>
  )
}
