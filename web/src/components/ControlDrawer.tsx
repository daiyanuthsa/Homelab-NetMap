import { useEffect, useState } from 'react'
import type { DeviceConfig, DeviceState } from '../types'
import { formatBps } from '../types'
import type { Selection } from './DeviceRack'

interface ControlDrawerProps {
  device: DeviceConfig
  state?: DeviceState
  selection: Selection
  onSelect: (sel: Selection | null) => void
  onAuthRequired: () => void
  onClose: () => void
}

type ActionFeedback = { kind: 'ok' | 'error'; message: string } | null

async function readErrorMessage(res: Response): Promise<string> {
  try {
    const data = (await res.json()) as { error?: string }
    if (data.error) return data.error
  } catch {
    // ignore non-json error body
  }
  return `HTTP ${res.status} ${res.statusText}`
}

export function ControlDrawer({
  device,
  state,
  selection,
  onSelect,
  onAuthRequired,
  onClose,
}: ControlDrawerProps) {
  const portName = selection.portName
  const portConfig = portName
    ? device.ports?.find((p) => p.name === portName)
    : undefined
  const portState = portName ? state?.ports?.[portName] : undefined
  const hasDriver = Boolean(device.driver)

  const [busy, setBusy] = useState(false)
  const [feedback, setFeedback] = useState<ActionFeedback>(null)
  const [confirmPortTarget, setConfirmPortTarget] = useState<boolean | null>(null)
  const [confirmSave, setConfirmSave] = useState(false)
  const [vlanInput, setVlanInput] = useState('')
  const [configText, setConfigText] = useState<string | null>(null)
  const [configOpen, setConfigOpen] = useState(false)
  const [copied, setCopied] = useState(false)

  // Reset transient state when user switches device or port
  useEffect(() => {
    setFeedback(null)
    setConfirmPortTarget(null)
    setConfirmSave(false)
    setConfigOpen(false)
    setConfigText(null)
    setCopied(false)
    setVlanInput(portState?.vlan_id ? String(portState.vlan_id) : '')
  }, [device.id, portName])

  // Keep VLAN input synced if blank when live state arrives
  useEffect(() => {
    if (vlanInput === '' && portState?.vlan_id) {
      setVlanInput(String(portState.vlan_id))
    }
  }, [portState?.vlan_id, vlanInput])

  // Close on Escape
  useEffect(() => {
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === 'Escape') onClose()
    }
    window.addEventListener('keydown', onKeyDown)
    return () => window.removeEventListener('keydown', onKeyDown)
  }, [onClose])

  async function handleTogglePort(targetUp: boolean) {
    if (!portName) return
    setBusy(true)
    setFeedback(null)
    try {
      const encoded = encodeURIComponent(portName)
      const res = await fetch(`/api/devices/${device.id}/ports/${encoded}/state`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ up: targetUp }),
      })
      if (!res.ok) {
        if (res.status === 401) onAuthRequired()
        throw new Error(await readErrorMessage(res))
      }
      setConfirmPortTarget(null)
      setFeedback({
        kind: 'ok',
        message: `Port ${portName} set to ${targetUp ? 'UP (no shutdown)' : 'DOWN (shutdown)'}.`,
      })
    } catch (err) {
      setFeedback({
        kind: 'error',
        message: err instanceof Error ? err.message : 'Failed to change port state',
      })
    } finally {
      setBusy(false)
    }
  }

  async function handleSetVlan(e: React.FormEvent) {
    e.preventDefault()
    if (!portName) return
    const parsed = Number.parseInt(vlanInput.trim(), 10)
    if (!Number.isInteger(parsed) || parsed < 1 || parsed > 4094) {
      setFeedback({ kind: 'error', message: 'VLAN ID must be an integer between 1 and 4094.' })
      return
    }
    setBusy(true)
    setFeedback(null)
    try {
      const encoded = encodeURIComponent(portName)
      const res = await fetch(`/api/devices/${device.id}/ports/${encoded}/vlan`, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ vlan_id: parsed }),
      })
      if (!res.ok) {
        if (res.status === 401) onAuthRequired()
        throw new Error(await readErrorMessage(res))
      }
      setFeedback({
        kind: 'ok',
        message: `Access VLAN for ${portName} updated to VLAN ${parsed}.`,
      })
    } catch (err) {
      setFeedback({
        kind: 'error',
        message: err instanceof Error ? err.message : 'Failed to update VLAN',
      })
    } finally {
      setBusy(false)
    }
  }

  async function handleSaveConfig() {
    setBusy(true)
    setFeedback(null)
    try {
      const res = await fetch(`/api/devices/${device.id}/save`, { method: 'POST' })
      if (!res.ok) {
        if (res.status === 401) onAuthRequired()
        throw new Error(await readErrorMessage(res))
      }
      setConfirmSave(false)
      setFeedback({ kind: 'ok', message: `Configuration saved on ${device.name}.` })
    } catch (err) {
      setFeedback({
        kind: 'error',
        message: err instanceof Error ? err.message : 'Failed to save config',
      })
    } finally {
      setBusy(false)
    }
  }

  async function handleFetchConfig() {
    setBusy(true)
    setFeedback(null)
    try {
      const res = await fetch(`/api/devices/${device.id}/config`, { cache: 'no-store' })
      if (!res.ok) {
        if (res.status === 401) onAuthRequired()
        throw new Error(await readErrorMessage(res))
      }
      const data = (await res.json()) as { config: string }
      setConfigText(data.config ?? '')
      setConfigOpen(true)
    } catch (err) {
      setFeedback({
        kind: 'error',
        message: err instanceof Error ? err.message : 'Failed to fetch running-config',
      })
    } finally {
      setBusy(false)
    }
  }

  async function handleCopyConfig() {
    if (!configText) return
    try {
      await navigator.clipboard.writeText(configText)
      setCopied(true)
      window.setTimeout(() => setCopied(false), 1800)
    } catch {
      // clipboard API may be unavailable on non-HTTPS LAN origins
    }
  }

  const isUp = state?.up ?? false
  const adminUp = portState?.admin_up ?? false
  const operUp = portState?.oper_up ?? false

  return (
    <aside
      className="fixed inset-y-0 right-0 z-30 flex w-full max-w-md flex-col border-l border-slate-800 bg-slate-950/98 shadow-2xl backdrop-blur"
      onClick={(e) => e.stopPropagation()}
      aria-label="Device control drawer"
    >
      {/* Header */}
      <div className="flex items-start justify-between border-b border-slate-800 px-5 py-4">
        <div className="min-w-0">
          <div className="flex items-center gap-2">
            <span
              className={`h-2 w-2 shrink-0 rounded-full ${isUp ? 'bg-emerald-400' : 'bg-red-400'}`}
            />
            <h2 className="truncate text-sm font-semibold text-slate-100">
              {device.name}
            </h2>
          </div>
          <p className="mt-1 font-mono text-[11px] text-slate-400">
            {device.host} · {isUp ? `${(state?.latency_ms ?? 0).toFixed(1)} ms` : 'OFFLINE'}
            {device.driver ? ` · ${device.driver}` : ' · read-only'}
          </p>
        </div>
        <button
          type="button"
          onClick={onClose}
          className="rounded-md border border-slate-800 px-2 py-1 font-mono text-[10px] text-slate-400 hover:border-slate-700 hover:bg-slate-900 hover:text-slate-200"
        >
          ESC
        </button>
      </div>

      {/* Scrollable body */}
      <div className="flex-1 space-y-5 overflow-y-auto px-5 py-4">
        {/* Polling diagnostic error (e.g., SNMP timeout/disabled) */}
        {state?.error && (
          <div className="rounded-lg border border-amber-500/30 bg-amber-500/10 px-3 py-2 font-mono text-[10.5px] text-amber-200">
            <span className="font-semibold uppercase">Poll error:</span> {state.error}
          </div>
        )}

        {/* Feedback banner */}
        {feedback && (
          <div
            className={`rounded-lg border px-3 py-2 text-xs ${
              feedback.kind === 'ok'
                ? 'border-emerald-500/40 bg-emerald-500/10 text-emerald-200'
                : 'border-red-500/40 bg-red-500/10 text-red-200'
            }`}
          >
            {feedback.message}
          </div>
        )}

        {/* Selected port section */}
        {portName ? (
          <section className="space-y-4">
            <div className="flex items-center justify-between">
              <div>
                <p className="font-mono text-[10px] uppercase tracking-wider text-slate-500">
                  Selected Port
                </p>
                <p className="font-mono text-base font-semibold text-slate-100">
                  {portName}
                  {portConfig?.label && portConfig.label !== portName ? (
                    <span className="ml-2 text-xs font-normal text-slate-400">
                      ({portConfig.label})
                    </span>
                  ) : null}
                </p>
              </div>
              <button
                type="button"
                onClick={() => onSelect({ deviceId: device.id })}
                className="font-mono text-[10px] text-sky-400 hover:text-sky-300"
              >
                ← ALL PORTS
              </button>
            </div>

            {/* Live metrics */}
            <div className="grid grid-cols-2 gap-2.5">
              <div className="rounded-lg border border-slate-800 bg-slate-900/70 p-3">
                <p className="font-mono text-[10px] text-slate-500">ADMIN / OPER</p>
                <p className="mt-1 font-mono text-xs font-semibold">
                  <span className={adminUp ? 'text-emerald-400' : 'text-amber-400'}>
                    {adminUp ? 'UP' : 'DOWN'}
                  </span>
                  <span className="mx-1.5 text-slate-600">/</span>
                  <span className={operUp ? 'text-emerald-400' : 'text-red-400'}>
                    {operUp ? 'UP' : 'DOWN'}
                  </span>
                </p>
              </div>
              <div className="rounded-lg border border-slate-800 bg-slate-900/70 p-3">
                <p className="font-mono text-[10px] text-slate-500">SPEED / VLAN</p>
                <p className="mt-1 font-mono text-xs font-semibold text-slate-200">
                  {portState?.speed_mbps ? `${portState.speed_mbps} Mbps` : '—'}
                  {portState?.vlan_id ? ` · V${portState.vlan_id}` : ''}
                </p>
              </div>
              <div className="rounded-lg border border-slate-800 bg-slate-900/70 p-3">
                <p className="font-mono text-[10px] text-slate-500">RX (IN)</p>
                <p className="mt-1 font-mono text-xs font-semibold text-sky-300">
                  {formatBps(portState?.in_bps ?? 0)}
                </p>
              </div>
              <div className="rounded-lg border border-slate-800 bg-slate-900/70 p-3">
                <p className="font-mono text-[10px] text-slate-500">TX (OUT)</p>
                <p className="mt-1 font-mono text-xs font-semibold text-emerald-300">
                  {formatBps(portState?.out_bps ?? 0)}
                </p>
              </div>
            </div>

            {hasDriver && (
              <>
                {/* Port Admin State Toggle */}
                <div className="rounded-lg border border-slate-800 bg-slate-900/40 p-3.5">
                  <div className="flex items-center justify-between gap-3">
                    <div>
                      <p className="text-xs font-medium text-slate-200">Port Power State</p>
                      <p className="text-[11px] text-slate-400">
                        {device.driver === 'huawei_ssh'
                          ? 'undo shutdown / shutdown'
                          : 'no shutdown / shutdown'}
                      </p>
                    </div>
                    {confirmPortTarget === null ? (
                      <button
                        type="button"
                        disabled={busy}
                        onClick={() => setConfirmPortTarget(!adminUp)}
                        className={`rounded-md border px-3 py-1.5 font-mono text-[11px] font-semibold transition disabled:opacity-50 ${
                          adminUp
                            ? 'border-amber-500/40 bg-amber-500/10 text-amber-300 hover:bg-amber-500/20'
                            : 'border-emerald-500/40 bg-emerald-500/10 text-emerald-300 hover:bg-emerald-500/20'
                        }`}
                      >
                        {adminUp ? 'SHUTDOWN' : 'ENABLE PORT'}
                      </button>
                    ) : null}
                  </div>

                  {confirmPortTarget !== null && (
                    <div className="mt-3 flex items-center justify-between gap-2 rounded-md border border-amber-500/30 bg-amber-500/10 px-3 py-2">
                      <span className="text-[11px] text-amber-200">
                        Confirm {confirmPortTarget ? 'enable' : 'shutdown'} {portName}?
                      </span>
                      <div className="flex items-center gap-1.5">
                        <button
                          type="button"
                          disabled={busy}
                          onClick={() => setConfirmPortTarget(null)}
                          className="rounded border border-slate-700 px-2 py-1 font-mono text-[10px] text-slate-300 hover:bg-slate-800"
                        >
                          CANCEL
                        </button>
                        <button
                          type="button"
                          disabled={busy}
                          onClick={() => void handleTogglePort(confirmPortTarget)}
                          className="rounded bg-amber-500 px-2.5 py-1 font-mono text-[10px] font-semibold text-slate-950 hover:bg-amber-400 disabled:opacity-50"
                        >
                          {busy ? 'WAIT...' : 'CONFIRM'}
                        </button>
                      </div>
                    </div>
                  )}
                </div>

                {/* Access VLAN form */}
                <form
                  onSubmit={(e) => void handleSetVlan(e)}
                  className="rounded-lg border border-slate-800 bg-slate-900/40 p-3.5"
                >
                  <label
                    htmlFor="vlan-input"
                    className="block text-xs font-medium text-slate-200"
                  >
                    Access VLAN
                  </label>
                  <p className="text-[11px] text-slate-400">
                    Valid range: 1–4094 (applied via driver whitelist)
                  </p>
                  <div className="mt-2.5 flex gap-2">
                    <input
                      id="vlan-input"
                      type="number"
                      min={1}
                      max={4094}
                      value={vlanInput}
                      onChange={(e) => setVlanInput(e.target.value)}
                      placeholder="e.g. 10"
                      className="w-full rounded-md border border-slate-700 bg-slate-950 px-3 py-1.5 font-mono text-xs text-slate-100 placeholder:text-slate-600 focus:border-sky-500 focus:outline-none"
                    />
                    <button
                      type="submit"
                      disabled={busy || vlanInput.trim() === ''}
                      className="shrink-0 rounded-md border border-sky-500/40 bg-sky-500/15 px-3 py-1.5 font-mono text-[11px] font-semibold text-sky-300 hover:bg-sky-500/25 disabled:opacity-50"
                    >
                      {busy ? '...' : 'APPLY'}
                    </button>
                  </div>
                </form>
              </>
            )}
          </section>
        ) : (
          /* Device ports overview */
          <section className="space-y-2.5">
            <p className="font-mono text-[10px] uppercase tracking-wider text-slate-500">
              Interfaces ({device.ports?.length ?? 0})
            </p>
            {device.ports && device.ports.length > 0 ? (
              <div className="space-y-1.5">
                {device.ports.map((p) => {
                  const ps = state?.ports?.[p.name]
                  const pUp = ps ? ps.admin_up && ps.oper_up : false
                  const pAdminDown = ps ? !ps.admin_up : false
                  const dot = pAdminDown
                    ? 'bg-amber-400'
                    : pUp
                      ? 'bg-emerald-400'
                      : 'bg-slate-600'
                  return (
                    <button
                      key={p.name}
                      type="button"
                      onClick={() => onSelect({ deviceId: device.id, portName: p.name })}
                      className="flex w-full items-center justify-between rounded-lg border border-slate-800 bg-slate-900/50 px-3 py-2 text-left transition hover:border-sky-500/40 hover:bg-slate-900"
                    >
                      <div className="flex items-center gap-2.5">
                        <span className={`h-2 w-2 rounded-full ${dot}`} />
                        <div>
                          <p className="font-mono text-xs font-medium text-slate-200">
                            {p.name}
                          </p>
                          <p className="font-mono text-[10px] text-slate-500">
                            {p.label || `ifIndex ${p.if_index ?? '—'}`}
                            {ps?.vlan_id ? ` · VLAN ${ps.vlan_id}` : ''}
                          </p>
                        </div>
                      </div>
                      <span className="font-mono text-[10px] text-slate-400">
                        {formatBps((ps?.in_bps ?? 0) + (ps?.out_bps ?? 0))}
                      </span>
                    </button>
                  )
                })}
              </div>
            ) : (
              <div className="rounded-lg border border-slate-800 bg-slate-900/40 p-3 text-xs text-slate-400">
                Read-only monitored node (no controllable ports configured).
              </div>
            )}
          </section>
        )}

        {/* Device-level config actions */}
        {hasDriver ? (
          <section className="space-y-2.5 border-t border-slate-800 pt-4">
            <p className="font-mono text-[10px] uppercase tracking-wider text-slate-500">
              Device Actions
            </p>
            <div className="flex gap-2">
              <button
                type="button"
                disabled={busy}
                onClick={() => void handleFetchConfig()}
                className="flex-1 rounded-md border border-slate-700 bg-slate-900 px-3 py-2 font-mono text-[11px] font-medium text-slate-200 hover:bg-slate-800 disabled:opacity-50"
              >
                {busy && !confirmSave ? 'LOADING...' : 'VIEW CONFIG'}
              </button>
              <button
                type="button"
                disabled={busy}
                onClick={() => setConfirmSave(true)}
                className="flex-1 rounded-md border border-emerald-500/40 bg-emerald-500/10 px-3 py-2 font-mono text-[11px] font-semibold text-emerald-300 hover:bg-emerald-500/20 disabled:opacity-50"
              >
                SAVE CONFIG
              </button>
            </div>

            {confirmSave && (
              <div className="flex items-center justify-between gap-2 rounded-md border border-emerald-500/30 bg-emerald-500/10 px-3 py-2">
                <span className="text-[11px] text-emerald-200">
                  Run {device.driver === 'huawei_ssh' ? 'save' : 'write memory'} on{' '}
                  {device.id}?
                </span>
                <div className="flex items-center gap-1.5">
                  <button
                    type="button"
                    disabled={busy}
                    onClick={() => setConfirmSave(false)}
                    className="rounded border border-slate-700 px-2 py-1 font-mono text-[10px] text-slate-300 hover:bg-slate-800"
                  >
                    CANCEL
                  </button>
                  <button
                    type="button"
                    disabled={busy}
                    onClick={() => void handleSaveConfig()}
                    className="rounded bg-emerald-500 px-2.5 py-1 font-mono text-[10px] font-semibold text-slate-950 hover:bg-emerald-400 disabled:opacity-50"
                  >
                    {busy ? 'SAVING...' : 'CONFIRM'}
                  </button>
                </div>
              </div>
            )}

            {configOpen && configText !== null && (
              <div className="rounded-lg border border-slate-800 bg-slate-950">
                <div className="flex items-center justify-between border-b border-slate-800 px-3 py-1.5">
                  <span className="font-mono text-[10px] text-slate-400">
                    running-config ({configText.split('\n').length} lines)
                  </span>
                  <div className="flex items-center gap-2">
                    <button
                      type="button"
                      onClick={() => void handleCopyConfig()}
                      className="font-mono text-[10px] text-sky-400 hover:text-sky-300"
                    >
                      {copied ? 'COPIED' : 'COPY'}
                    </button>
                    <button
                      type="button"
                      onClick={() => setConfigOpen(false)}
                      className="font-mono text-[10px] text-slate-500 hover:text-slate-300"
                    >
                      HIDE
                    </button>
                  </div>
                </div>
                <pre className="max-h-72 overflow-auto p-3 font-mono text-[10.5px] leading-relaxed text-slate-300">
                  {configText || '(empty output)'}
                </pre>
              </div>
            )}
          </section>
        ) : (
          <div className="border-t border-slate-800 pt-4 font-mono text-[11px] text-slate-500">
            Control actions are disabled for devices without a configured driver.
          </div>
        )}
      </div>
    </aside>
  )
}
