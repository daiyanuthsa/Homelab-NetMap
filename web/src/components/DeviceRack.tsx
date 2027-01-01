import type { DeviceConfig, DeviceState, PortConfig, PortStatus } from '../types'
import { formatBps } from '../types'

export const RACK_WIDTH = 276
const HEADER_HEIGHT = 60
const PORT_ROW_HEIGHT = 38
const PADDING_X = 14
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
    return { width: RACK_WIDTH, height: HEADER_HEIGHT + 12 }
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

function typeTheme(type: string): { label: string; color: string; rackMounted: boolean } {
  switch (type) {
    case 'modem':
      return { label: 'ONT', color: '#38bdf8', rackMounted: false }
    case 'router':
      return { label: 'RTR', color: '#a78bfa', rackMounted: true }
    case 'switch':
      return { label: 'SW', color: '#34d399', rackMounted: true }
    case 'compute':
      return { label: 'STB', color: '#fbbf24', rackMounted: false }
    case 'cloud':
      return { label: 'VPS', color: '#f472b6', rackMounted: false }
    default:
      return { label: 'DEV', color: '#94a3b8', rackMounted: false }
  }
}

function HardwareIcon({ type, color }: { type: string; color: string }) {
  switch (type) {
    case 'modem':
      // Fibre ONT box with optical signal arcs
      return (
        <g transform="translate(14, 15)">
          <rect width={38} height={28} rx={5} fill="#0b1220" stroke={color} strokeWidth={1.1} />
          <path d="M9 17c3-4 7-4 10 0" fill="none" stroke={color} strokeWidth={1.4} strokeLinecap="round" />
          <path d="M11.5 14c1.8-2 4.2-2 6 0" fill="none" stroke={color} strokeWidth={1.2} strokeLinecap="round" opacity={0.75} />
          <circle cx={14} cy={20} r={1.6} fill={color} />
          <circle cx={26} cy={13} r={1.4} fill="#10b981" />
          <circle cx={31} cy={13} r={1.4} fill={color} opacity={0.7} />
          <line x1={24} y1={20} x2={33} y2={20} stroke="#475569" strokeWidth={1.5} strokeLinecap="round" />
        </g>
      )
    case 'router':
      // Enterprise rack router with mini console/LED/ports
      return (
        <g transform="translate(14, 15)">
          <rect width={38} height={28} rx={4} fill="#0b1220" stroke={color} strokeWidth={1.1} />
          <rect x={4} y={6} width={30} height={16} rx={2} fill="#111827" stroke="#334155" strokeWidth={0.8} />
          <circle cx={9} cy={11} r={1.3} fill="#10b981" />
          <circle cx={13} cy={11} r={1.3} fill={color} />
          <rect x={8} y={15} width={5} height={4} rx={0.8} fill="#1e293b" stroke={color} strokeWidth={0.6} />
          <rect x={16} y={15} width={5} height={4} rx={0.8} fill="#1e293b" stroke="#64748b" strokeWidth={0.6} />
          <rect x={24} y={15} width={5} height={4} rx={0.8} fill="#1e293b" stroke="#64748b" strokeWidth={0.6} />
        </g>
      )
    case 'switch':
      // Managed switch with dual row of mini RJ45 ports
      return (
        <g transform="translate(14, 15)">
          <rect width={38} height={28} rx={4} fill="#0b1220" stroke={color} strokeWidth={1.1} />
          {[0, 1, 2, 3, 4].map((i) => (
            <g key={i}>
              <rect x={5 + i * 6} y={8} width={4.2} height={4.5} rx={0.6} fill="#1e293b" stroke={i < 3 ? color : '#475569'} strokeWidth={0.6} />
              <rect x={5 + i * 6} y={15} width={4.2} height={4.5} rx={0.6} fill="#1e293b" stroke={i < 2 ? color : '#475569'} strokeWidth={0.6} />
            </g>
          ))}
        </g>
      )
    case 'compute':
      // Armbian STB mini-PC box with vents & power LED
      return (
        <g transform="translate(14, 15)">
          <rect width={38} height={28} rx={5} fill="#0b1220" stroke={color} strokeWidth={1.1} />
          <rect x={6} y={8} width={26} height={12} rx={2} fill="#111827" stroke="#334155" strokeWidth={0.8} />
          <line x1={10} y1={12} x2={22} y2={12} stroke="#475569" strokeWidth={1.2} strokeLinecap="round" />
          <line x1={10} y1={16} x2={22} y2={16} stroke="#475569" strokeWidth={1.2} strokeLinecap="round" />
          <circle cx={28} cy={14} r={2} fill={color} />
        </g>
      )
    case 'cloud':
      // Cloud VPS glyph
      return (
        <g transform="translate(14, 15)">
          <rect width={38} height={28} rx={6} fill="#0b1220" stroke={color} strokeWidth={1.1} />
          <path
            d="M12 20h14a4 4 0 0 0 .5-7.97A5.5 5.5 0 0 0 16 10.5a4.5 4.5 0 0 0-4 9.5Z"
            fill="#1e1b2e"
            stroke={color}
            strokeWidth={1.2}
            strokeLinejoin="round"
          />
        </g>
      )
    default:
      return (
        <g transform="translate(14, 15)">
          <rect width={38} height={28} rx={5} fill="#0b1220" stroke={color} strokeWidth={1.1} />
          <circle cx={19} cy={14} r={4} fill="none" stroke={color} strokeWidth={1.3} />
        </g>
      )
  }
}

function portLedColor(ps: PortStatus | undefined, deviceUp: boolean): string {
  if (!deviceUp || !ps) return '#475569'
  if (!ps.admin_up) return '#f59e0b'
  return ps.oper_up ? '#10b981' : '#ef4444'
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

  const theme = typeTheme(device.type)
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
      {/* Rack mounting ears for enterprise router/switch */}
      {theme.rackMounted && (
        <g opacity={0.9}>
          <rect x={-7} y={8} width={7} height={height - 16} rx={2} fill="#1e293b" stroke="#334155" strokeWidth={0.8} />
          <circle cx={-3.5} cy={16} r={1.6} fill="#020617" />
          <circle cx={-3.5} cy={height - 16} r={1.6} fill="#020617" />
          <rect x={width} y={8} width={7} height={height - 16} rx={2} fill="#1e293b" stroke="#334155" strokeWidth={0.8} />
          <circle cx={width + 3.5} cy={16} r={1.6} fill="#020617" />
          <circle cx={width + 3.5} cy={height - 16} r={1.6} fill="#020617" />
        </g>
      )}

      {/* Main chassis */}
      <rect
        width={width}
        height={height}
        rx={theme.rackMounted ? 7 : 11}
        fill="#0f172a"
        stroke={editMode ? '#38bdf8' : isSelectedDevice ? '#38bdf8' : isUp ? '#334155' : '#7f1d1d'}
        strokeWidth={editMode || isSelectedDevice ? 1.8 : 1.25}
        strokeDasharray={editMode ? '5 3' : undefined}
      />

      {/* Subtle brushed-metal top bezel highlight */}
      <rect x={1} y={1} width={width - 2} height={3} rx={1.5} fill={theme.color} opacity={isUp ? 0.9 : 0.4} />

      {/* Hardware SVG icon */}
      <HardwareIcon type={device.type} color={theme.color} />

      {/* Name & host */}
      <text x={60} y={26} fontSize={11.5} fontWeight={600} fill="#f1f5f9">
        {device.name}
      </text>
      <text
        x={60}
        y={41}
        fontSize={10}
        fill="#94a3b8"
        fontFamily="ui-monospace, SFMono-Regular, Menlo, monospace"
      >
        {device.host}
      </text>

      {/* Power/Status LED + latency */}
      <circle cx={width - 18} cy={23} r={4} fill={ledColor} />
      {isUp && (
        <circle cx={width - 18} cy={23} r={7} fill="none" stroke={ledColor} strokeWidth={1} opacity={0.4} />
      )}
      <text
        x={width - 12}
        y={41}
        textAnchor="end"
        fontSize={9.5}
        fill={isUp ? '#64748b' : '#f87171'}
        fontFamily="ui-monospace, SFMono-Regular, Menlo, monospace"
      >
        {isUp ? `${(state?.latency_ms ?? 0).toFixed(1)} ms` : 'OFFLINE'}
      </text>

      {/* Vent / bezel divider */}
      {ports.length > 0 && (
        <line x1={12} y1={HEADER_HEIGHT - 6} x2={width - 12} y2={HEADER_HEIGHT - 6} stroke="#1e293b" strokeWidth={1} />
      )}

      {/* Physical RJ45-styled port jacks */}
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
            {/* Port housing */}
            <rect
              width={portWidth}
              height={PORT_ROW_HEIGHT}
              rx={5}
              fill="#020617"
              stroke={isPortSelected ? '#38bdf8' : '#1e293b'}
              strokeWidth={isPortSelected ? 1.5 : 1}
            />
            {/* Mini RJ45 jack */}
            <rect x={6} y={9} width={14} height={14} rx={2} fill="#0f172a" stroke="#334155" strokeWidth={0.9} />
            <rect x={9.5} y={19} width={7} height={3} rx={0.5} fill="#020617" />
            <line x1={9} y1={12} x2={9} y2={15} stroke={ps?.oper_up ? '#f59e0b' : '#475569'} strokeWidth={0.9} />
            <line x1={11.5} y1={12} x2={11.5} y2={15} stroke={ps?.oper_up ? '#f59e0b' : '#475569'} strokeWidth={0.9} />
            <line x1={14} y1={12} x2={14} y2={15} stroke={ps?.oper_up ? '#f59e0b' : '#475569'} strokeWidth={0.9} />
            <line x1={16.5} y1={12} x2={16.5} y2={15} stroke={ps?.oper_up ? '#f59e0b' : '#475569'} strokeWidth={0.9} />
            {/* Link LED */}
            <circle cx={13} cy={5.5} r={2} fill={pColor} />

            {/* Port label & speed/traffic */}
            <text
              x={26}
              y={16}
              fontSize={9.5}
              fontWeight={600}
              fill="#e2e8f0"
              fontFamily="ui-monospace, SFMono-Regular, Menlo, monospace"
            >
              {port.label || port.name}
            </text>
            <text
              x={26}
              y={29}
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
