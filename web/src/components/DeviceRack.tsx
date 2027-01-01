import type { DeviceConfig, DeviceState, PortConfig, PortStatus } from '../types'
import { formatBps } from '../types'

export const RACK_WIDTH = 276
const HEADER_HEIGHT = 56
const PORT_ROW_HEIGHT = 34
const PADDING_X = 12
const PADDING_BOTTOM = 12
const PORT_GAP = 8

export interface Selection {
  deviceId: string
  portName?: string
}

export function getPortColumns(portCount: number): number {
  if (portCount <= 2) return Math.max(1, portCount)
  if (portCount <= 4) return 2
  return 4
}

export function getDeviceDimensions(device: DeviceConfig): { width: number; height: number } {
  const ports = device.ports ?? []
  if (ports.length === 0) {
    return { width: RACK_WIDTH, height: HEADER_HEIGHT + 8 }
  }
  const cols = getPortColumns(ports.length)
  const rows = Math.ceil(ports.length / cols)
  const height = HEADER_HEIGHT + rows * PORT_ROW_HEIGHT + (rows - 1) * PORT_GAP + PADDING_BOTTOM
  return { width: RACK_WIDTH, height }
}

export function getAnchorPoint(device: DeviceConfig, side: 'top' | 'bottom' | 'left' | 'right') {
  const { width, height } = getDeviceDimensions(device)
  const { x, y } = device.position
  switch (side) {
    case 'top':
      return { x: x + width / 2, y }
    case 'bottom':
      return { x: x + width / 2, y: y + height }
    case 'left':
      return { x, y: y + height / 2 }
    case 'right':
      return { x: x + width, y: y + height / 2 }
  }
}

function typeBadge(type: string): { label: string; color: string } {
  switch (type) {
    case 'modem':
      return { label: 'ONT', color: '#38bdf8' }
    case 'router':
      return { label: 'RTR', color: '#a78bfa' }
    case 'switch':
      return { label: 'SW', color: '#34d399' }
    case 'compute':
      return { label: 'STB', color: '#fbbf24' }
    case 'cloud':
      return { label: 'VPS', color: '#f472b6' }
    default:
      return { label: 'DEV', color: '#94a3b8' }
  }
}

function portLedColor(ps: PortStatus | undefined, deviceUp: boolean): string {
  if (!deviceUp || !ps) return '#475569'
  if (!ps.admin_up) return '#f59e0b' // admin-down (amber)
  return ps.oper_up ? '#10b981' : '#ef4444' // oper up (emerald) / down (red)
}

interface DeviceRackProps {
  device: DeviceConfig
  state?: DeviceState
  selection: Selection | null
  editMode?: boolean
  onSelect: (sel: Selection) => void
  onDragStart?: (deviceId: string, e: React.PointerEvent<SVGGElement>) => void
}

export function DeviceRack({
  device,
  state,
  selection,
  editMode = false,
  onSelect,
  onDragStart,
}: DeviceRackProps) {
  const { width, height } = getDeviceDimensions(device)
  const ports: PortConfig[] = device.ports ?? []
  const cols = getPortColumns(ports.length)
  const innerWidth = width - PADDING_X * 2
  const portWidth = cols > 0 ? (innerWidth - PORT_GAP * (cols - 1)) / cols : innerWidth

  const badge = typeBadge(device.type)
  const isUp = state?.up ?? false
  const isSelectedDevice = selection?.deviceId === device.id && !selection.portName
  const ledColor = isUp ? '#10b981' : '#ef4444'

  return (
    <g
      transform={`translate(${device.position.x}, ${device.position.y})`}
      className={editMode ? 'cursor-grab select-none active:cursor-grabbing' : 'cursor-pointer select-none'}
      onPointerDown={(e) => {
        if (editMode && onDragStart) {
          onDragStart(device.id, e)
        }
      }}
      onClick={(e) => {
        e.stopPropagation()
        if (editMode) return
        onSelect({ deviceId: device.id })
      }}
    >
      {/* Rack chassis */}
      <rect
        width={width}
        height={height}
        rx={10}
        fill="#0f172a"
        stroke={editMode ? '#38bdf8' : isSelectedDevice ? '#38bdf8' : isUp ? '#334155' : '#7f1d1d'}
        strokeWidth={editMode || isSelectedDevice ? 1.75 : 1.25}
        strokeDasharray={editMode ? '5 3' : undefined}
      />

      {/* Top accent strip */}
      <rect x={0} y={0} width={width} height={3} rx={1.5} fill={badge.color} opacity={isUp ? 0.9 : 0.4} />

      {/* Type badge */}
      <rect x={12} y={14} width={34} height={22} rx={5} fill="#1e293b" stroke={badge.color} strokeWidth={0.8} />
      <text
        x={29}
        y={29}
        textAnchor="middle"
        fontSize={10}
        fontWeight={700}
        fill={badge.color}
        fontFamily="ui-monospace, SFMono-Regular, Menlo, monospace"
      >
        {badge.label}
      </text>

      {/* Name & host */}
      <text x={54} y={24} fontSize={11.5} fontWeight={600} fill="#f1f5f9">
        {device.name}
      </text>
      <text
        x={54}
        y={39}
        fontSize={10}
        fill="#94a3b8"
        fontFamily="ui-monospace, SFMono-Regular, Menlo, monospace"
      >
        {device.host}
      </text>

      {/* Status LED + latency */}
      <circle cx={width - 18} cy={22} r={4} fill={ledColor} />
      {isUp && (
        <circle cx={width - 18} cy={22} r={7} fill="none" stroke={ledColor} strokeWidth={1} opacity={0.45} />
      )}
      <text
        x={width - 12}
        y={40}
        textAnchor="end"
        fontSize={9.5}
        fill={isUp ? '#64748b' : '#f87171'}
        fontFamily="ui-monospace, SFMono-Regular, Menlo, monospace"
      >
        {isUp ? `${(state?.latency_ms ?? 0).toFixed(1)} ms` : 'OFFLINE'}
      </text>

      {/* Divider */}
      {ports.length > 0 && (
        <line x1={10} y1={HEADER_HEIGHT - 4} x2={width - 10} y2={HEADER_HEIGHT - 4} stroke="#1e293b" strokeWidth={1} />
      )}

      {/* Ports grid */}
      {ports.map((port, idx) => {
        const col = idx % cols
        const row = Math.floor(idx / cols)
        const px = PADDING_X + col * (portWidth + PORT_GAP)
        const py = HEADER_HEIGHT + row * (PORT_ROW_HEIGHT + PORT_GAP)
        const ps = state?.ports?.[port.name]
        const pColor = portLedColor(ps, isUp)
        const isPortSelected = selection?.deviceId === device.id && selection.portName === port.name
        const traffic = (ps?.in_bps ?? 0) + (ps?.out_bps ?? 0)

        return (
          <g
            key={port.name}
            transform={`translate(${px}, ${py})`}
            onClick={(e) => {
              e.stopPropagation()
              if (editMode) return
              onSelect({ deviceId: device.id, portName: port.name })
            }}
          >
            <rect
              width={portWidth}
              height={PORT_ROW_HEIGHT}
              rx={6}
              fill="#020617"
              stroke={isPortSelected ? '#38bdf8' : '#1e293b'}
              strokeWidth={isPortSelected ? 1.5 : 1}
            />
            <circle cx={9} cy={PORT_ROW_HEIGHT / 2} r={3} fill={pColor} />
            <text
              x={18}
              y={14}
              fontSize={9.5}
              fontWeight={600}
              fill="#e2e8f0"
              fontFamily="ui-monospace, SFMono-Regular, Menlo, monospace"
            >
              {port.label || port.name}
            </text>
            <text
              x={18}
              y={26}
              fontSize={8.5}
              fill="#64748b"
              fontFamily="ui-monospace, SFMono-Regular, Menlo, monospace"
            >
              {traffic > 0 ? formatBps(traffic) : ps?.vlan_id ? `VLAN ${ps.vlan_id}` : port.name}
            </text>
          </g>
        )
      })}
    </g>
  )
}
