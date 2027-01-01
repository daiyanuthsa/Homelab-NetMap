export interface Position {
  x: number
  y: number
}

export interface PortConfig {
  name: string
  label?: string
  if_index?: number
}

export interface DeviceConfig {
  id: string
  name: string
  type: 'modem' | 'router' | 'switch' | 'compute' | 'cloud' | string
  driver?: string
  host: string
  position: Position
  ports?: PortConfig[]
}

export interface LinkEndpoint {
  device: string
  port: string
}

export interface LinkConfig {
  id: string
  from: LinkEndpoint
  to: LinkEndpoint
  color?: string
}

export interface Topology {
  poll_interval_seconds: number
  devices: DeviceConfig[]
  links: LinkConfig[]
}

export interface PortStatus {
  name: string
  admin_up: boolean
  oper_up: boolean
  speed_mbps: number
  in_bps: number
  out_bps: number
  vlan_id?: number
}

export interface DeviceState {
  id: string
  up: boolean
  latency_ms: number
  last_checked?: string
  error?: string
  ports?: Record<string, PortStatus>
}

export interface Snapshot {
  updated_at: string
  devices: Record<string, DeviceState>
}

export interface TopologyAPIResponse {
  topology: Topology
  state: Snapshot
}

export type SSEStatus = 'connecting' | 'live' | 'reconnecting' | 'error'

export interface AuditEntry {
  id: number
  timestamp: string
  actor: string
  device_id: string
  action: string
  target?: string
  payload?: string
  status: 'ok' | 'error' | string
  error_message?: string
}

export function formatBps(bps: number): string {
  if (!Number.isFinite(bps) || bps <= 0) return '0 bps'
  if (bps >= 1_000_000_000) return `${(bps / 1_000_000_000).toFixed(2)} Gbps`
  if (bps >= 1_000_000) return `${(bps / 1_000_000).toFixed(2)} Mbps`
  if (bps >= 1_000) return `${(bps / 1_000).toFixed(1)} Kbps`
  return `${Math.round(bps)} bps`
}
