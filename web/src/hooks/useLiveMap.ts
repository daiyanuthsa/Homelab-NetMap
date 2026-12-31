import { useEffect, useState } from 'react'
import type { Snapshot, SSEStatus, Topology, TopologyAPIResponse } from '../types'

interface UseLiveMapResult {
  topology: Topology | null
  snapshot: Snapshot | null
  status: SSEStatus
  error: string | null
}

export function useLiveMap(): UseLiveMapResult {
  const [topology, setTopology] = useState<Topology | null>(null)
  const [snapshot, setSnapshot] = useState<Snapshot | null>(null)
  const [status, setStatus] = useState<SSEStatus>('connecting')
  const [error, setError] = useState<string | null>(null)

  useEffect(() => {
    let active = true
    let es: EventSource | null = null

    async function bootstrap() {
      try {
        setStatus('connecting')
        const res = await fetch('/api/topology', { cache: 'no-store' })
        if (!res.ok) {
          throw new Error(`HTTP ${res.status} loading /api/topology`)
        }
        const data = (await res.json()) as TopologyAPIResponse
        if (!active) return
        setTopology(data.topology)
        setSnapshot(data.state)
        setError(null)
      } catch (err) {
        if (!active) return
        setStatus('error')
        setError(err instanceof Error ? err.message : 'Failed to load topology')
        return
      }

      es = new EventSource('/api/events')

      es.addEventListener('open', () => {
        if (!active) return
        setStatus('live')
        setError(null)
      })

      es.addEventListener('snapshot', (event) => {
        if (!active) return
        try {
          const next = JSON.parse((event as MessageEvent<string>).data) as Snapshot
          setSnapshot(next)
          setStatus('live')
          setError(null)
        } catch {
          // Ignore malformed frame and keep stream alive
        }
      })

      es.addEventListener('error', () => {
        if (!active) return
        setStatus((prev) => (prev === 'live' ? 'reconnecting' : 'error'))
      })
    }

    void bootstrap()

    return () => {
      active = false
      if (es) {
        es.close()
      }
    }
  }, [])

  return { topology, snapshot, status, error }
}
