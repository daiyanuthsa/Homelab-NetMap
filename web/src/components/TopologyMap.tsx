import { useMemo } from 'react'
import type { DeviceConfig, LinkConfig, Snapshot, Topology } from '../types'
import { formatBps } from '../types'
import { DeviceRack, getAnchorPoint, getDeviceDimensions, type Selection } from './DeviceRack'

interface TopologyMapProps {
  topology: Topology
  snapshot: Snapshot | null
  selection: Selection | null
  onSelect: (sel: Selection | null) => void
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
  // Faster animation for higher traffic, clamped to comfortable visual range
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
  const deviceMap = useMemo(() => {
    const map = new Map<string, DeviceConfig>()
    for (const d of topology.devices) map.set(d.id, d)
    return map
  }, [topology.devices])

  const viewBox = useMemo(() => {
    let minX = Infinity
    let minY = Infinity
    let maxX = -Infinity
    let maxY = -Infinity

    for (const d of topology.devices) {
      const dim = getDeviceDimensions(d)
      minX = Math.min(minX, d.position.x)
      minY = Math.min(minY, d.position.y)
      maxX = Math.max(maxX, d.position.x + dim.width)
      maxY = Math.max(maxY, d.position.y + dim.height)
    }

    if (!Number.isFinite(minX)) return '0 0 800 480'
    const pad = 64
    return `${minX - pad} ${minY - pad} ${maxX - minX + pad * 2} ${maxY - minY + pad * 2}`
  }, [topology.devices])

  return (
    <div
      className="schematic-bg relative h-full w-full overflow-hidden"
      onClick={() => onSelect(null)}
    >
      <svg
        viewBox={viewBox}
        className="h-full w-full"
        role="img"
        aria-label="Homelab network topology map"
      >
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
                {/* Base cable */}
                <path
                  d={d}
                  fill="none"
                  stroke={baseColor}
                  strokeWidth={2.5}
                  strokeOpacity={active ? 0.35 : 0.6}
                  strokeDasharray={active ? undefined : '4 4'}
                />

                {/* Animated traffic flow */}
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

                {/* Endpoint dots */}
                <circle cx={start.x} cy={start.y} r={3.5} fill={baseColor} />
                <circle cx={end.x} cy={end.y} r={3.5} fill={baseColor} />

                {/* Midpoint traffic pill */}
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
          {topology.devices.map((device) => (
            <DeviceRack
              key={device.id}
              device={device}
              state={snapshot?.devices?.[device.id]}
              selection={selection}
              onSelect={(sel) => onSelect(sel)}
            />
          ))}
        </g>
      </svg>
    </div>
  )
}
