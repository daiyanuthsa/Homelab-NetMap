import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import type { DeviceConfig, LinkConfig, Position, Snapshot, Topology } from '../types'
import { formatBps } from '../types'
import { DeviceRack, getAnchorPoint, getDeviceDimensions, type Selection } from './DeviceRack'

const STORAGE_KEY = 'homelab-netmap:positions:v1'
const GRID_SIZE = 10
const WORLD_MIN_X = 0
const WORLD_MIN_Y = 0
const WORLD_MAX_X = 2400
const WORLD_MAX_Y = 1600
const MIN_SCALE = 0.35
const MAX_SCALE = 2.0

interface TopologyMapProps {
  topology: Topology
  snapshot: Snapshot | null
  selection: Selection | null
  onSelect: (sel: Selection | null) => void
}

interface ViewTransform {
  x: number
  y: number
  scale: number
}

function snap(value: number): number {
  return Math.round(value / GRID_SIZE) * GRID_SIZE
}

function clamp(value: number, min: number, max: number): number {
  return Math.min(max, Math.max(min, value))
}

function isValidWorldPos(pos: Position): boolean {
  return (
    Number.isFinite(pos.x) &&
    Number.isFinite(pos.y) &&
    pos.x >= WORLD_MIN_X &&
    pos.y >= WORLD_MIN_Y &&
    pos.x <= WORLD_MAX_X &&
    pos.y <= WORLD_MAX_Y
  )
}

function clampPan(x: number, y: number, scale: number, viewW: number, viewH: number): { x: number; y: number } {
  const margin = 120
  const minX = margin - WORLD_MAX_X * scale
  const maxX = viewW - margin - WORLD_MIN_X * scale
  const minY = margin - WORLD_MAX_Y * scale
  const maxY = viewH - margin - WORLD_MIN_Y * scale
  return {
    x: minX <= maxX ? clamp(x, minX, maxX) : (minX + maxX) / 2,
    y: minY <= maxY ? clamp(y, minY, maxY) : (minY + maxY) / 2,
  }
}

function loadSavedPositions(): Record<string, Position> {
  try {
    const raw = window.localStorage.getItem(STORAGE_KEY)
    if (!raw) return {}
    const parsed = JSON.parse(raw) as unknown
    if (!parsed || typeof parsed !== 'object') return {}
    const out: Record<string, Position> = {}
    for (const [id, pos] of Object.entries(parsed as Record<string, unknown>)) {
      if (
        pos &&
        typeof pos === 'object' &&
        typeof (pos as Position).x === 'number' &&
        typeof (pos as Position).y === 'number' &&
        isValidWorldPos(pos as Position)
      ) {
        out[id] = { x: (pos as Position).x, y: (pos as Position).y }
      }
    }
    return out
  } catch {
    return {}
  }
}

function chooseAnchors(fromDev: DeviceConfig, toDev: DeviceConfig) {
  const fromDim = getDeviceDimensions(fromDev)
  const toDim = getDeviceDimensions(toDev)
  const fromCx = fromDev.position.x + fromDim.width / 2
  const fromCy = fromDev.position.y + fromDim.height / 2
  const toCx = toDev.position.x + toDim.width / 2
  const toCy = toDev.position.y + toDim.height / 2

  const dx = toCx - fromCx
  const dy = toCy - fromCy

  if (Math.abs(dx) > Math.abs(dy)) {
    return dx >= 0
      ? { start: getAnchorPoint(fromDev, 'right'), end: getAnchorPoint(toDev, 'left'), horiz: true }
      : { start: getAnchorPoint(fromDev, 'left'), end: getAnchorPoint(toDev, 'right'), horiz: true }
  }
  return dy >= 0
    ? { start: getAnchorPoint(fromDev, 'bottom'), end: getAnchorPoint(toDev, 'top'), horiz: false }
    : { start: getAnchorPoint(fromDev, 'top'), end: getAnchorPoint(toDev, 'bottom'), horiz: false }
}

function computeCableSpeedSeconds(totalBps: number): string {
  if (totalBps <= 0) return '0s'
  const mbps = totalBps / 1_000_000
  const duration = Math.max(0.35, Math.min(2.6, 2.2 / Math.log2(mbps + 2)))
  return `${duration.toFixed(2)}s`
}

function linkTraffic(link: LinkConfig, snapshot: Snapshot | null): { active: boolean; bps: number } {
  if (!snapshot) return { active: false, bps: 0 }
  const fromDev = snapshot.devices[link.from.device]
  const toDev = snapshot.devices[link.to.device]
  const fromPort = fromDev?.ports?.[link.from.port]
  const toPort = toDev?.ports?.[link.to.port]

  const endpointsUp = (fromDev?.up ?? false) && (toDev?.up ?? false)
  const portOk =
    (fromPort ? fromPort.admin_up && fromPort.oper_up : true) &&
    (toPort ? toPort.admin_up && toPort.oper_up : true)

  const fromBps = fromPort ? fromPort.in_bps + fromPort.out_bps : 0
  const toBps = toPort ? toPort.in_bps + toPort.out_bps : 0
  return { active: endpointsUp && portOk, bps: Math.max(fromBps, toBps) }
}

export function TopologyMap({ topology, snapshot, selection, onSelect }: TopologyMapProps) {
  const containerRef = useRef<HTMLDivElement | null>(null)
  const [editMode, setEditMode] = useState(false)
  const [savedPositions, setSavedPositions] = useState<Record<string, Position>>(() =>
    loadSavedPositions(),
  )
  const [view, setView] = useState<ViewTransform>({ x: 0, y: 0, scale: 1 })
  const [copiedCoords, setCopiedCoords] = useState(false)
  const [hasFitted, setHasFitted] = useState(false)

  const dragRef = useRef<
    | {
        kind: 'node'
        deviceId: string
        startClientX: number
        startClientY: number
        origX: number
        origY: number
      }
    | {
        kind: 'pan'
        startClientX: number
        startClientY: number
        origX: number
        origY: number
        moved: boolean
      }
    | null
  >(null)

  const positionedDevices = useMemo<DeviceConfig[]>(() => {
    return topology.devices.map((d) => {
      const saved = savedPositions[d.id]
      if (saved && isValidWorldPos(saved)) {
        const dim = getDeviceDimensions(d)
        return {
          ...d,
          position: {
            x: clamp(saved.x, WORLD_MIN_X, WORLD_MAX_X - dim.width),
            y: clamp(saved.y, WORLD_MIN_Y, WORLD_MAX_Y - dim.height),
          },
        }
      }
      // Fallback strictly to topology.yaml position.
      return d
    })
  }, [topology.devices, savedPositions])

  const deviceMap = useMemo(() => {
    const map = new Map<string, DeviceConfig>()
    for (const d of positionedDevices) map.set(d.id, d)
    return map
  }, [positionedDevices])

  // Persist dragged positions in localStorage
  useEffect(() => {
    try {
      if (Object.keys(savedPositions).length === 0) {
        window.localStorage.removeItem(STORAGE_KEY)
      } else {
        window.localStorage.setItem(STORAGE_KEY, JSON.stringify(savedPositions))
      }
    } catch {
      // ignore storage quota errors
    }
  }, [savedPositions])

  const fitToView = useCallback(() => {
    const el = containerRef.current
    if (!el || positionedDevices.length === 0) return
    const rect = el.getBoundingClientRect()
    if (rect.width === 0 || rect.height === 0) return

    let minX = Infinity
    let minY = Infinity
    let maxX = -Infinity
    let maxY = -Infinity
    for (const d of positionedDevices) {
      const dim = getDeviceDimensions(d)
      minX = Math.min(minX, d.position.x)
      minY = Math.min(minY, d.position.y)
      maxX = Math.max(maxX, d.position.x + dim.width)
      maxY = Math.max(maxY, d.position.y + dim.height)
    }

    const pad = 72
    const contentW = Math.max(100, maxX - minX + pad * 2)
    const contentH = Math.max(100, maxY - minY + pad * 2)
    const scale = clamp(Math.min(rect.width / contentW, rect.height / contentH), MIN_SCALE, 1.15)
    const cx = (minX + maxX) / 2
    const cy = (minY + maxY) / 2
    const p = clampPan(rect.width / 2 - cx * scale, rect.height / 2 - cy * scale, scale, rect.width, rect.height)

    setView({
      scale,
      x: p.x,
      y: p.y,
    })
  }, [positionedDevices])

  // Auto-fit once on initial topology load
  useEffect(() => {
    if (!hasFitted && positionedDevices.length > 0) {
      fitToView()
      setHasFitted(true)
    }
  }, [hasFitted, positionedDevices.length, fitToView])

  function handleCanvasPointerDown(e: React.PointerEvent<HTMLDivElement>) {
    if (e.button !== 0) return
    dragRef.current = {
      kind: 'pan',
      startClientX: e.clientX,
      startClientY: e.clientY,
      origX: view.x,
      origY: view.y,
      moved: false,
    }
  }

  function handleNodeDragStart(deviceId: string, e: React.PointerEvent<SVGGElement>) {
    if (e.button !== 0) return
    e.stopPropagation()
    const dev = deviceMap.get(deviceId)
    if (!dev) return
    dragRef.current = {
      kind: 'node',
      deviceId,
      startClientX: e.clientX,
      startClientY: e.clientY,
      origX: dev.position.x,
      origY: dev.position.y,
    }
    containerRef.current?.setPointerCapture(e.pointerId)
  }

  function handlePointerMove(e: React.PointerEvent<HTMLDivElement>) {
    const drag = dragRef.current
    if (!drag) return

    const dx = e.clientX - drag.startClientX
    const dy = e.clientY - drag.startClientY

    if (drag.kind === 'pan') {
      if (!drag.moved && (Math.abs(dx) > 4 || Math.abs(dy) > 4)) {
        drag.moved = true
        e.currentTarget.setPointerCapture(e.pointerId)
      }
      if (!drag.moved) return
      const rect = containerRef.current?.getBoundingClientRect()
      setView((prev) => {
        const nextX = drag.origX + dx
        const nextY = drag.origY + dy
        if (!rect) return { ...prev, x: nextX, y: nextY }
        const p = clampPan(nextX, nextY, prev.scale, rect.width, rect.height)
        return { ...prev, x: p.x, y: p.y }
      })
      return
    }

    const dev = deviceMap.get(drag.deviceId)
    const dim = dev ? getDeviceDimensions(dev) : { width: 276, height: 120 }
    const nextX = clamp(snap(drag.origX + dx / view.scale), WORLD_MIN_X, WORLD_MAX_X - dim.width)
    const nextY = clamp(snap(drag.origY + dy / view.scale), WORLD_MIN_Y, WORLD_MAX_Y - dim.height)
    setSavedPositions((prev) => ({
      ...prev,
      [drag.deviceId]: { x: nextX, y: nextY },
    }))
  }

  function handlePointerUp(e: React.PointerEvent<HTMLDivElement>) {
    const drag = dragRef.current
    dragRef.current = null
    if (e.currentTarget.hasPointerCapture(e.pointerId)) {
      e.currentTarget.releasePointerCapture(e.pointerId)
    }
    // Only deselect when clicking directly on empty canvas background.
    if (
      drag?.kind === 'pan' &&
      !drag.moved &&
      (e.target === e.currentTarget || (e.target as Element)?.tagName === 'svg')
    ) {
      onSelect(null)
    }
  }

  function handleWheel(e: React.WheelEvent<HTMLDivElement>) {
    const el = containerRef.current
    if (!el) return
    const rect = el.getBoundingClientRect()
    const px = e.clientX - rect.left
    const py = e.clientY - rect.top
    const factor = e.deltaY < 0 ? 1.1 : 0.9

    setView((prev) => {
      const nextScale = clamp(prev.scale * factor, MIN_SCALE, MAX_SCALE)
      const worldX = (px - prev.x) / prev.scale
      const worldY = (py - prev.y) / prev.scale
      const p = clampPan(px - worldX * nextScale, py - worldY * nextScale, nextScale, rect.width, rect.height)
      return {
        scale: nextScale,
        x: p.x,
        y: p.y,
      }
    })
  }

  function zoomBy(factor: number) {
    const el = containerRef.current
    if (!el) return
    const rect = el.getBoundingClientRect()
    const px = rect.width / 2
    const py = rect.height / 2
    setView((prev) => {
      const nextScale = clamp(prev.scale * factor, MIN_SCALE, MAX_SCALE)
      const worldX = (px - prev.x) / prev.scale
      const worldY = (py - prev.y) / prev.scale
      const p = clampPan(px - worldX * nextScale, py - worldY * nextScale, nextScale, rect.width, rect.height)
      return {
        scale: nextScale,
        x: p.x,
        y: p.y,
      }
    })
  }

  function handleResetLayout() {
    setSavedPositions({})
    window.setTimeout(() => fitToView(), 0)
  }

  async function handleCopyPositions() {
    const lines = positionedDevices.map(
      (d) => `  - id: ${d.id}\n    position: { x: ${d.position.x}, y: ${d.position.y} }`,
    )
    const text = lines.join('\n')
    try {
      await navigator.clipboard.writeText(text)
      setCopiedCoords(true)
      window.setTimeout(() => setCopiedCoords(false), 1800)
    } catch {
      // clipboard API unavailable on plain HTTP LAN origin
    }
  }

  const hasCustomPositions = Object.keys(savedPositions).length > 0

  return (
    <div
      ref={containerRef}
      className={`schematic-bg relative h-full w-full touch-none overflow-hidden select-none ${
        editMode ? 'cursor-crosshair' : 'cursor-grab active:cursor-grabbing'
      }`}
      onPointerDown={handleCanvasPointerDown}
      onPointerMove={handlePointerMove}
      onPointerUp={handlePointerUp}
      onPointerCancel={handlePointerUp}
      onWheel={handleWheel}
    >
      <svg
        className="h-full w-full"
        role="img"
        aria-label="Interactive homelab network topology canvas"
      >
        <g transform={`translate(${view.x}, ${view.y}) scale(${view.scale})`}>
          {/* World boundary frame visible while rearranging nodes */}
          {editMode && (
            <rect
              x={WORLD_MIN_X}
              y={WORLD_MIN_Y}
              width={WORLD_MAX_X - WORLD_MIN_X}
              height={WORLD_MAX_Y - WORLD_MIN_Y}
              rx={16}
              fill="rgba(15, 23, 42, 0.25)"
              stroke="#38bdf8"
              strokeWidth={1.5}
              strokeOpacity={0.35}
              strokeDasharray="10 8"
              pointerEvents="none"
            />
          )}

          {/* Cables layer */}
          <g>
            {topology.links.map((link) => {
              const fromDev = deviceMap.get(link.from.device)
              const toDev = deviceMap.get(link.to.device)
              if (!fromDev || !toDev) return null

              const { start, end, horiz } = chooseAnchors(fromDev, toDev)
              const c1x = horiz ? (start.x + end.x) / 2 : start.x
              const c1y = horiz ? start.y : (start.y + end.y) / 2
              const c2x = horiz ? (start.x + end.x) / 2 : end.x
              const c2y = horiz ? end.y : (start.y + end.y) / 2
              const d = `M ${start.x} ${start.y} C ${c1x} ${c1y}, ${c2x} ${c2y}, ${end.x} ${end.y}`
              const midX = (start.x + end.x) / 2
              const midY = (start.y + end.y) / 2

              const { active, bps } = linkTraffic(link, snapshot)
              const baseColor = active ? (link.color || '#38bdf8') : '#ef4444'
              const speed = computeCableSpeedSeconds(bps)

              return (
                <g key={link.id}>
                  <path
                    d={d}
                    fill="none"
                    stroke={baseColor}
                    strokeWidth={2.5}
                    strokeOpacity={active ? 0.35 : 0.6}
                    strokeDasharray={active ? undefined : '4 4'}
                  />
                  {active && bps > 0 && (
                    <path
                      d={d}
                      fill="none"
                      stroke={baseColor}
                      strokeWidth={2.5}
                      className="cable-flow"
                      style={{ animationDuration: speed }}
                    />
                  )}
                  <circle cx={start.x} cy={start.y} r={3.5} fill={baseColor} />
                  <circle cx={end.x} cy={end.y} r={3.5} fill={baseColor} />
                  <g transform={`translate(${midX}, ${midY})`}>
                    <rect
                      x={-38}
                      y={-10}
                      width={76}
                      height={20}
                      rx={10}
                      fill="#020617"
                      stroke={baseColor}
                      strokeWidth={0.9}
                      opacity={0.95}
                    />
                    <text
                      x={0}
                      y={3.5}
                      textAnchor="middle"
                      fontSize={9}
                      fontWeight={600}
                      fill={active ? '#e2e8f0' : '#fca5a5'}
                      fontFamily="ui-monospace, SFMono-Regular, Menlo, monospace"
                    >
                      {active ? (bps > 0 ? formatBps(bps) : 'IDLE') : 'DOWN'}
                    </text>
                  </g>
                </g>
              )
            })}
          </g>

          {/* Devices layer */}
          <g>
            {positionedDevices.map((device) => (
              <DeviceRack
                key={device.id}
                device={device}
                state={snapshot?.devices?.[device.id]}
                selection={selection}
                editMode={editMode}
                onSelect={(sel) => onSelect(sel)}
                onDragStart={handleNodeDragStart}
              />
            ))}
          </g>
        </g>
      </svg>

      {/* Canvas toolbar (bottom-left) */}
      <div
        className="absolute bottom-4 left-4 z-20 flex flex-wrap items-center gap-1.5 rounded-xl border border-slate-800/90 bg-slate-950/90 p-1.5 shadow-xl backdrop-blur"
        onPointerDown={(e) => e.stopPropagation()}
        onClick={(e) => e.stopPropagation()}
      >
        <button
          type="button"
          onClick={() => {
            setEditMode((prev) => {
              const next = !prev
              if (next) onSelect(null)
              return next
            })
          }}
          className={`rounded-lg border px-2.5 py-1 font-mono text-[10px] font-semibold transition ${
            editMode
              ? 'border-sky-500/60 bg-sky-500/20 text-sky-200'
              : 'border-slate-800 bg-slate-900 text-slate-300 hover:bg-slate-800'
          }`}
        >
          {editMode ? 'DONE MOVING' : 'MOVE NODES'}
        </button>

        <div className="mx-0.5 h-4 w-px bg-slate-800" />

        <button
          type="button"
          onClick={() => zoomBy(0.85)}
          className="rounded-md px-2 py-1 font-mono text-[11px] text-slate-300 hover:bg-slate-800"
          title="Zoom out"
        >
          −
        </button>
        <span className="min-w-[40px] text-center font-mono text-[10px] text-slate-400">
          {Math.round(view.scale * 100)}%
        </span>
        <button
          type="button"
          onClick={() => zoomBy(1.15)}
          className="rounded-md px-2 py-1 font-mono text-[11px] text-slate-300 hover:bg-slate-800"
          title="Zoom in"
        >
          +
        </button>
        <button
          type="button"
          onClick={fitToView}
          className="rounded-md border border-slate-800 px-2 py-1 font-mono text-[10px] text-slate-300 hover:bg-slate-800"
        >
          FIT
        </button>

        {hasCustomPositions && (
          <>
            <div className="mx-0.5 h-4 w-px bg-slate-800" />
            <button
              type="button"
              onClick={() => void handleCopyPositions()}
              className="rounded-md border border-slate-800 px-2 py-1 font-mono text-[10px] text-sky-300 hover:bg-slate-800"
              title="Copy node positions for topology.yaml"
            >
              {copiedCoords ? 'COPIED' : 'COPY POS'}
            </button>
            <button
              type="button"
              onClick={handleResetLayout}
              className="rounded-md border border-slate-800 px-2 py-1 font-mono text-[10px] text-amber-300 hover:bg-slate-800"
            >
              RESET
            </button>
          </>
        )}
      </div>

      {editMode && (
        <div className="pointer-events-none absolute top-3 left-1/2 z-20 -translate-x-1/2 rounded-full border border-sky-500/40 bg-sky-500/15 px-3 py-1 font-mono text-[10px] font-medium text-sky-200 backdrop-blur">
          Drag any device to rearrange · Positions auto-saved in browser
        </div>
      )}
    </div>
  )
}
