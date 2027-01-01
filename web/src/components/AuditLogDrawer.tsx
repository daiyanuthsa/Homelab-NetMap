import { useCallback, useEffect, useState } from 'react'
import type { AuditEntry } from '../types'

interface AuditLogDrawerProps {
  onAuthRequired: () => void
  onClose: () => void
}

export function AuditLogDrawer({ onAuthRequired, onClose }: AuditLogDrawerProps) {
  const [logs, setLogs] = useState<AuditEntry[]>([])
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState<string | null>(null)

  const loadLogs = useCallback(async () => {
    setLoading(true)
    setError(null)
    try {
      const res = await fetch('/api/logs', { cache: 'no-store' })
      if (!res.ok) {
        if (res.status === 401) onAuthRequired()
        throw new Error(`HTTP ${res.status} loading /api/logs`)
      }
      const data = (await res.json()) as { logs?: AuditEntry[] }
      setLogs(data.logs ?? [])
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to load audit logs')
    } finally {
      setLoading(false)
    }
  }, [])

  useEffect(() => {
    void loadLogs()
  }, [loadLogs])

  useEffect(() => {
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === 'Escape') onClose()
    }
    window.addEventListener('keydown', onKeyDown)
    return () => window.removeEventListener('keydown', onKeyDown)
  }, [onClose])

  return (
    <aside
      className="fixed inset-y-0 right-0 z-30 flex w-full max-w-lg flex-col border-l border-slate-800 bg-slate-950/98 shadow-2xl backdrop-blur"
      onClick={(e) => e.stopPropagation()}
      aria-label="Audit logs drawer"
    >
      <div className="flex items-center justify-between border-b border-slate-800 px-5 py-4">
        <div>
          <h2 className="text-sm font-semibold text-slate-100">Audit Logs</h2>
          <p className="font-mono text-[10px] text-slate-400">
            Latest 50 control actions (SQLite)
          </p>
        </div>
        <div className="flex items-center gap-2">
          <button
            type="button"
            disabled={loading}
            onClick={() => void loadLogs()}
            className="rounded-md border border-slate-800 px-2.5 py-1 font-mono text-[10px] text-slate-300 hover:bg-slate-900 disabled:opacity-50"
          >
            {loading ? 'LOADING...' : 'REFRESH'}
          </button>
          <button
            type="button"
            onClick={onClose}
            className="rounded-md border border-slate-800 px-2 py-1 font-mono text-[10px] text-slate-400 hover:bg-slate-900 hover:text-slate-200"
          >
            ESC
          </button>
        </div>
      </div>

      <div className="flex-1 overflow-y-auto px-5 py-4">
        {error ? (
          <div className="rounded-lg border border-red-500/30 bg-red-500/10 p-3 text-xs text-red-200">
            {error}
          </div>
        ) : !loading && logs.length === 0 ? (
          <div className="rounded-lg border border-slate-800 bg-slate-900/40 p-6 text-center font-mono text-xs text-slate-500">
            No control actions recorded yet.
          </div>
        ) : (
          <div className="space-y-2">
            {logs.map((entry) => {
              const ok = entry.status === 'ok'
              const timeStr = new Date(entry.timestamp).toLocaleString()
              return (
                <div
                  key={entry.id}
                  className="rounded-lg border border-slate-800/90 bg-slate-900/50 p-3"
                >
                  <div className="flex items-center justify-between gap-2">
                    <div className="flex items-center gap-2">
                      <span
                        className={`rounded px-1.5 py-0.5 font-mono text-[9.5px] font-semibold uppercase ${
                          ok
                            ? 'bg-emerald-500/15 text-emerald-300'
                            : 'bg-red-500/15 text-red-300'
                        }`}
                      >
                        {entry.status}
                      </span>
                      <span className="font-mono text-xs font-medium text-slate-200">
                        {entry.action}
                      </span>
                    </div>
                    <span className="font-mono text-[10px] text-slate-500">{timeStr}</span>
                  </div>

                  <p className="mt-1.5 font-mono text-[11px] text-slate-400">
                    device: <span className="text-slate-200">{entry.device_id}</span>
                    {entry.target && entry.target !== entry.device_id ? (
                      <>
                        {' · '}target: <span className="text-slate-200">{entry.target}</span>
                      </>
                    ) : null}
                    {entry.payload ? (
                      <>
                        {' · '}
                        <span className="text-sky-300">{entry.payload}</span>
                      </>
                    ) : null}
                  </p>

                  {entry.error_message && (
                    <p className="mt-1.5 rounded border border-red-500/20 bg-red-500/10 px-2 py-1 font-mono text-[10px] text-red-300">
                      {entry.error_message}
                    </p>
                  )}
                </div>
              )
            })}
          </div>
        )}
      </div>
    </aside>
  )
}
