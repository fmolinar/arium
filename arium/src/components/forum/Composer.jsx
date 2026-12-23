import { useState } from 'react'
import { buttonClass, inputClass, quietButtonClass } from './styles'

const MAX_LENGTH = 10000

// Composer is a Markdown text box with a submit button. onSubmit receives the
// text and should throw to keep it; the box clears when it resolves.
export default function Composer({ initial = '', submitLabel, onSubmit, onCancel, rows = 5, placeholder }) {
  const [body, setBody] = useState(initial)
  const [busy, setBusy] = useState(false)

  async function handleSubmit(event) {
    event.preventDefault()
    if (!body.trim()) return
    setBusy(true)
    try {
      await onSubmit(body)
      setBody('')
    } catch {
      // the caller shows the error; keep the text so it isn't lost
    } finally {
      setBusy(false)
    }
  }

  return (
    <form onSubmit={handleSubmit} className="flex flex-col gap-2">
      <textarea
        value={body}
        onChange={(e) => setBody(e.target.value)}
        rows={rows}
        maxLength={MAX_LENGTH}
        required
        placeholder={placeholder}
        className={`${inputClass} resize-y`}
      />
      <div className="flex items-center justify-between gap-3">
        <span className="font-mono text-xs text-text">Markdown supported · {MAX_LENGTH - body.length} left</span>
        <div className="flex items-center gap-3">
          {onCancel && (
            <button type="button" onClick={onCancel} className={quietButtonClass}>
              cancel
            </button>
          )}
          <button type="submit" disabled={busy || !body.trim()} className={buttonClass}>
            {busy ? 'Posting…' : submitLabel}
          </button>
        </div>
      </div>
    </form>
  )
}
