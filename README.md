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
├── cmd/server/                 # Entrypoint Go, HTTP server
├── internal/
│   ├── config/                 # Loader topology.yaml & .env
│   ├── store/                  # SQLite audit log & in-memory state cache
│   ├── poller/                 # SNMPv2c & ICMP background poller + SSE hub
│   ├── drivers/                # NetworkDriver interface, queue mutex, vendor drivers
│   └── api/                    # REST handlers, SSE, static SPA handler
├── web/                        # React + TypeScript + Vite + Tailwind CSS
├── config/                     # topology.example.yaml
├── data/                       # SQLite persistence & putty host key cache (gitignored)
├── .github/workflows/          # Auto build & release saat push tag v*
├── Dockerfile                  # Multi-stage build (Node -> Go -> Alpine + plink)
└── docker-compose.yml          # Ready-to-run untuk Armbian STB
```

## Install di Armbian STB (ARM64) — Docker Compose (Direkomendasikan)

```bash
mkdir -p ~/homelab-netmap/config ~/homelab-netmap/data/putty
cd ~/homelab-netmap

# Download config template & docker-compose.yml dari repo/release
curl -fsSLO https://raw.githubusercontent.com/daiyanuthsa/Homelab-NetMap/main/docker-compose.yml
curl -fsSLo .env https://raw.githubusercontent.com/daiyanuthsa/Homelab-NetMap/main/.env.example
curl -fsSLo config/topology.yaml https://raw.githubusercontent.com/daiyanuthsa/Homelab-NetMap/main/config/topology.example.yaml

# Edit kredensial & topologi
nano .env
nano config/topology.yaml

# Jalankan
docker compose up -d
```

**Pertama kali konek Huawei AR1220V (cache host key `plink`):**
```bash
docker exec -it homelab-netmap plink -ssh -P 22 <user>@<ip-ar1220>
# ketik 'y' untuk menyimpan host key ke ./data/putty, lalu ketik 'quit'
```

## Update di Armbian STB

```bash
cd ~/homelab-netmap
docker compose pull && docker compose up -d
```
File `.env`, `config/topology.yaml`, SQLite `data/audit.db`, dan host key `data/putty` tetap aman tidak tertimpa.

## Cara Membuat Release Baru

Push tag versi `v*` ke GitHub — workflow [release.yml](./.github/workflows/release.yml) otomatis:
1. Build frontend & jalankan `go test ./...`
2. Cross-compile archive `linux/arm64` & `linux/amd64` + `checksums.txt` ke **GitHub Releases**
3. Build & push Docker image multi-arch (`linux/arm64`, `linux/amd64`) ke `ghcr.io/daiyanuthsa/homelab-netmap:<tag>` dan `:latest`

```bash
git tag v0.1.0
git push origin v0.1.0
```

## Status
- **Phase 1 (Read-Only Map & Poller):** Selesai
- **Phase 2 (Control Drivers & Audit Log):** Selesai (AR1220V verified via `plink`)
- **Packaging (`Dockerfile`, `docker-compose.yml`, Release CI):** Selesai
- **Phase 3 (Auth, `ControlDrawer.tsx`, Audit Log UI, `//go:embed`):** Next — lihat [docs/DEV_BACKLOG.md](./docs/DEV_BACKLOG.md)
