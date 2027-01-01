import { useEffect, useMemo, useState } from 'react'
import { AuditLogDrawer } from './components/AuditLogDrawer'
import { ControlDrawer } from './components/ControlDrawer'
import type { Selection } from './components/DeviceRack'
import { LoginModal } from './components/LoginModal'
import { TopologyMap } from './components/TopologyMap'
import { useLiveMap } from './hooks/useLiveMap'
import { formatBps } from './types'

interface AuthState {
  auth_enabled: boolean
  authenticated: boolean
  username?: string
}

function statusBadge(status: ReturnType<typeof useLiveMap>['status']) {
  switch (status) {
    case 'live':
      return { label: 'LIVE SSE', dot: 'bg-emerald-400', text: 'text-emerald-300', ring: 'border-emerald-500/40 bg-emerald-500/10' }
    case 'reconnecting':
      return { label: 'RECONNECTING', dot: 'bg-amber-400 animate-pulse', text: 'text-amber-300', ring: 'border-amber-500/40 bg-amber-500/10' }
    case 'error':
      return { label: 'DISCONNECTED', dot: 'bg-red-400', text: 'text-red-300', ring: 'border-red-500/40 bg-red-500/10' }
    default:
      return { label: 'CONNECTING', dot: 'bg-sky-400 animate-pulse', text: 'text-sky-300', ring: 'border-sky-500/40 bg-sky-500/10' }
  }
}

export default function App() {
  const { topology, snapshot, status, error } = useLiveMap()
  const [selection, setSelection] = useState<Selection | null>(null)
  const [logsOpen, setLogsOpen] = useState(false)
  const [loginOpen, setLoginOpen] = useState(false)
  const [auth, setAuth] = useState<AuthState>({
    auth_enabled: false,
    authenticated: true,
  })

  useEffect(() => {
    fetch('/api/auth/me', { cache: 'no-store' })
      .then((res) => (res.ok ? res.json() : null))
      .then((data: AuthState | null) => {
        if (data) setAuth(data)
      })
      .catch(() => {
        // ignore network error; SSE status reflects backend health
      })
  }, [])

  const stats = useMemo(() => {
    const total = topology?.devices.length ?? 0
    let online = 0
    let totalBps = 0
    if (snapshot) {
      for (const dev of Object.values(snapshot.devices)) {
        if (dev.up) online++
        if (dev.ports) {
          for (const p of Object.values(dev.ports)) {
            totalBps += p.in_bps + p.out_bps
          }
        }
      }
    }
    return { total, online, totalBps }
  }, [topology, snapshot])

  const selectedDevice = selection
    ? topology?.devices.find((d) => d.id === selection.deviceId)
    : undefined
  const selectedDeviceState = selection ? snapshot?.devices[selection.deviceId] : undefined

  const badge = statusBadge(status)
  const lastUpdated = snapshot?.updated_at
    ? new Date(snapshot.updated_at).toLocaleTimeString()
    : '—'

  function handleSelect(next: Selection | null) {
    setSelection(next)
    if (next) {
      setLogsOpen(false)
    }
  }

  function handleToggleLogs() {
    setLogsOpen((prev) => {
      const next = !prev
      if (next) setSelection(null)
      return next
    })
  }

  function handleAuthRequired() {
    setAuth((prev) => ({ ...prev, auth_enabled: true, authenticated: false }))
    setLoginOpen(true)
  }

  async function handleLogout() {
    await fetch('/api/auth/logout', { method: 'POST' }).catch(() => undefined)
    setAuth((prev) => ({ ...prev, authenticated: false, username: undefined }))
  }

  return (
    <div className="flex h-screen w-screen flex-col overflow-hidden bg-slate-950 text-slate-100">
      {/* Top Status Bar */}
      <header className="flex h-14 shrink-0 items-center justify-between border-b border-slate-800/90 bg-slate-950/95 px-5 backdrop-blur">
        <div className="flex items-center gap-3">
          <div className="flex h-8 w-8 items-center justify-center rounded-lg border border-sky-500/30 bg-sky-500/10 font-mono text-xs font-bold text-sky-300">
            NM
          </div>
          <div>
            <h1 className="text-sm font-semibold tracking-tight text-slate-100">
              Homelab NetMap
            </h1>
            <p className="font-mono text-[10px] text-slate-400">
              Live Topology &amp; Control
            </p>
          </div>
        </div>

        <div className="flex items-center gap-2.5 text-xs">
          <div className="hidden items-center gap-4 font-mono text-[11px] text-slate-400 md:flex">
            <span>
              NODES{' '}
              <strong className="text-slate-100">
                {stats.online}/{stats.total}
              </strong>
            </span>
            <span>
              TRAFFIC{' '}
              <strong className="text-sky-300">{formatBps(stats.totalBps)}</strong>
            </span>
            <span>
              UPDATED <strong className="text-slate-200">{lastUpdated}</strong>
            </span>
          </div>

          <button
            type="button"
            onClick={handleToggleLogs}
            className={`rounded-md border px-2.5 py-1 font-mono text-[10px] font-semibold transition ${
              logsOpen
                ? 'border-sky-500/50 bg-sky-500/15 text-sky-300'
                : 'border-slate-700 bg-slate-900 text-slate-300 hover:bg-slate-800'
            }`}
          >
            LOGS
          </button>

          {auth.auth_enabled && (
            auth.authenticated ? (
              <button
                type="button"
                onClick={() => void handleLogout()}
                className="rounded-md border border-slate-700 bg-slate-900 px-2.5 py-1 font-mono text-[10px] font-semibold text-slate-300 hover:bg-slate-800"
                title={`Signed in as ${auth.username || 'admin'}`}
              >
                LOGOUT
              </button>
            ) : (
              <button
                type="button"
                onClick={() => setLoginOpen(true)}
                className="rounded-md border border-sky-500/40 bg-sky-500/15 px-2.5 py-1 font-mono text-[10px] font-semibold text-sky-300 hover:bg-sky-500/25"
              >
                SIGN IN
              </button>
            )
          )}

          <span
            className={`inline-flex items-center gap-1.5 rounded-full border px-2.5 py-1 font-mono text-[10px] font-semibold ${badge.ring} ${badge.text}`}
          >
            <span className={`h-1.5 w-1.5 rounded-full ${badge.dot}`} />
            {badge.label}
          </span>
        </div>
      </header>

      {/* Main SVG Canvas */}
      <main className="relative flex-1 overflow-hidden">
        {error && !topology ? (
          <div className="flex h-full items-center justify-center p-6">
            <div className="max-w-md rounded-xl border border-red-500/30 bg-red-500/10 p-5 text-center">
              <p className="text-sm font-medium text-red-200">
                Cannot connect to backend API
              </p>
              <p className="mt-1 font-mono text-xs text-red-300/80">{error}</p>
            </div>
          </div>
        ) : !topology ? (
          <div className="flex h-full items-center justify-center font-mono text-xs text-slate-400">
            Loading topology...
          </div>
        ) : (
          <TopologyMap
            topology={topology}
            snapshot={snapshot}
            selection={selection}
            onSelect={handleSelect}
          />
        )}

        {/* Interactive Control Drawer */}
        {selectedDevice && selection && (
          <ControlDrawer
            device={selectedDevice}
            state={selectedDeviceState}
            selection={selection}
            onSelect={handleSelect}
            onAuthRequired={handleAuthRequired}
            onClose={() => setSelection(null)}
          />
        )}

        {/* Audit Logs Drawer */}
        {logsOpen && (
          <AuditLogDrawer
            onAuthRequired={handleAuthRequired}
            onClose={() => setLogsOpen(false)}
          />
        )}

        {/* Admin Login Modal */}
        {loginOpen && (
          <LoginModal
            onSuccess={(username) => {
              setAuth({ auth_enabled: true, authenticated: true, username })
              setLoginOpen(false)
            }}
            onClose={() => setLoginOpen(false)}
          />
        )}
      </main>
    </div>
  )
}
