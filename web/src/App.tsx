import { useMemo, useState } from 'react'
import { TopologyMap } from './components/TopologyMap'
import type { Selection } from './components/DeviceRack'
import { useLiveMap } from './hooks/useLiveMap'
import { formatBps } from './types'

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
  const selectedPortState =
    selection?.portName ? selectedDeviceState?.ports?.[selection.portName] : undefined

  const badge = statusBadge(status)
  const lastUpdated = snapshot?.updated_at
    ? new Date(snapshot.updated_at).toLocaleTimeString()
    : '—'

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
              Read-Only Live Schematic
            </p>
          </div>
        </div>

        <div className="flex items-center gap-4 text-xs">
          <div className="hidden items-center gap-4 font-mono text-[11px] text-slate-400 sm:flex">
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
            onSelect={setSelection}
          />
        )}

        {/* Lightweight bottom selection bar (ControlDrawer comes in Phase 3) */}
        {selectedDevice && (
          <div className="pointer-events-auto absolute right-4 bottom-4 left-4 mx-auto flex max-w-2xl items-center justify-between gap-4 rounded-xl border border-slate-700/80 bg-slate-900/95 px-4 py-3 shadow-2xl backdrop-blur">
            <div className="min-w-0">
              <p className="truncate text-xs font-semibold text-slate-100">
                {selectedDevice.name}
                {selection?.portName ? ` · ${selection.portName}` : ''}
              </p>
              <p className="font-mono text-[11px] text-slate-400">
                {selection?.portName && selectedPortState
                  ? `ADMIN ${selectedPortState.admin_up ? 'UP' : 'DOWN'} · OPER ${selectedPortState.oper_up ? 'UP' : 'DOWN'} · IN ${formatBps(selectedPortState.in_bps)} · OUT ${formatBps(selectedPortState.out_bps)}${selectedPortState.vlan_id ? ` · VLAN ${selectedPortState.vlan_id}` : ''}`
                  : `${selectedDevice.host} · ${selectedDeviceState?.up ? `${selectedDeviceState.latency_ms.toFixed(1)} ms` : 'OFFLINE'}${selectedDevice.driver ? ` · driver: ${selectedDevice.driver}` : ''}`}
              </p>
            </div>
            <button
              type="button"
              onClick={() => setSelection(null)}
              className="shrink-0 rounded-md border border-slate-700 px-2 py-1 font-mono text-[10px] text-slate-300 hover:bg-slate-800"
            >
              CLOSE
            </button>
          </div>
        )}
      </main>
    </div>
  )
}
