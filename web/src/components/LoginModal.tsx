import { useState } from 'react'

interface LoginModalProps {
  onSuccess: (username: string) => void
  onClose: () => void
}

export function LoginModal({ onSuccess, onClose }: LoginModalProps) {
  const [username, setUsername] = useState('admin')
  const [password, setPassword] = useState('')
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<string | null>(null)

  async function handleSubmit(e: React.FormEvent) {
    e.preventDefault()
    setBusy(true)
    setError(null)
    try {
      const res = await fetch('/api/auth/login', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ username: username.trim(), password }),
      })
      const data = (await res.json().catch(() => ({}))) as {
        username?: string
        error?: string
      }
      if (!res.ok) {
        throw new Error(data.error || `HTTP ${res.status}`)
      }
      onSuccess(data.username || username.trim() || 'admin')
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Login failed')
    } finally {
      setBusy(false)
    }
  }

  return (
    <div
      className="fixed inset-0 z-50 flex items-center justify-center bg-slate-950/80 p-4 backdrop-blur-sm"
      onClick={onClose}
    >
      <div
        className="w-full max-w-sm rounded-xl border border-slate-800 bg-slate-900 p-5 shadow-2xl"
        onClick={(e) => e.stopPropagation()}
        role="dialog"
        aria-modal="true"
        aria-label="Admin sign in"
      >
        <div className="flex items-start justify-between">
          <div>
            <h2 className="text-sm font-semibold text-slate-100">Admin Sign In</h2>
            <p className="mt-0.5 font-mono text-[10.5px] text-slate-400">
              Required for device control, config &amp; audit logs
            </p>
          </div>
          <button
            type="button"
            onClick={onClose}
            className="rounded border border-slate-800 px-2 py-0.5 font-mono text-[10px] text-slate-400 hover:bg-slate-800 hover:text-slate-200"
          >
            ESC
          </button>
        </div>

        <form onSubmit={(e) => void handleSubmit(e)} className="mt-4 space-y-3">
          {error && (
            <div className="rounded-lg border border-red-500/30 bg-red-500/10 px-3 py-2 text-xs text-red-200">
              {error}
            </div>
          )}

          <div>
            <label htmlFor="auth-user" className="block font-mono text-[10px] text-slate-400">
              USERNAME
            </label>
            <input
              id="auth-user"
              type="text"
              autoComplete="username"
              value={username}
              onChange={(e) => setUsername(e.target.value)}
              className="mt-1 w-full rounded-md border border-slate-700 bg-slate-950 px-3 py-2 font-mono text-xs text-slate-100 focus:border-sky-500 focus:outline-none"
            />
          </div>

          <div>
            <label htmlFor="auth-pass" className="block font-mono text-[10px] text-slate-400">
              PASSWORD
            </label>
            <input
              id="auth-pass"
              type="password"
              autoComplete="current-password"
              autoFocus
              value={password}
              onChange={(e) => setPassword(e.target.value)}
              className="mt-1 w-full rounded-md border border-slate-700 bg-slate-950 px-3 py-2 font-mono text-xs text-slate-100 focus:border-sky-500 focus:outline-none"
            />
          </div>

          <button
            type="submit"
            disabled={busy || password === ''}
            className="w-full rounded-md border border-sky-500/40 bg-sky-500/20 px-3 py-2 font-mono text-xs font-semibold text-sky-200 hover:bg-sky-500/30 disabled:opacity-50"
          >
            {busy ? 'SIGNING IN...' : 'SIGN IN'}
          </button>
        </form>
      </div>
    </div>
  )
}
