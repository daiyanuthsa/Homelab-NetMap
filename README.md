# Homelab NetMap & Control

Interactive live homelab topology map (dark-mode schematic SVG) dengan kemampuan direct control ke perangkat jaringan (Huawei AR1220V & Cisco Catalyst 2960), dirancang ringan sebagai **single-container deployment** untuk **Armbian STB (ARM64)**.

## Documentation
- [Technical Specification](./homelab_netmap_control_architecture_spec.md)
- [Development Backlog & Phases](./docs/DEV_BACKLOG.md)
- [Project Memory & Hardware Constraints](./docs/PROJECT_MEMORY.md)
- [AI Agent Guidelines](./AGENTS.md)

## Structure
```text
homelab_netmap/
├── cmd/server/                 # Entrypoint Go, HTTP server, embed static dist/
├── internal/
│   ├── config/                 # Loader topology.yaml & .env
│   ├── store/                  # SQLite audit log & in-memory state cache
│   ├── poller/                 # SNMPv2c & ICMP background poller + SSE hub
│   ├── drivers/                # NetworkDriver interface, queue mutex, vendor drivers
│   └── api/                    # REST handlers + auth middleware
├── web/                        # React + TypeScript + Vite + Tailwind CSS
│   └── src/
│       ├── components/         # TopologyMap, DeviceRack, ControlDrawer
│       └── hooks/              # useLiveMap (SSE)
├── config/                     # topology.example.yaml
├── data/                       # SQLite persistence (gitignored)
└── docs/                       # Backlog & project memory
```

## Status
- **Phase 0 (Init):** Selesai
- **Phase 1 (Foundation & Read-Only Map):** Next — lihat [docs/DEV_BACKLOG.md](./docs/DEV_BACKLOG.md)
