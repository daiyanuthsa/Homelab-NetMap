# AGENTS.md — Homelab NetMap & Control

Panduan ringkas untuk AI Coding Agent yang bekerja di repository ini.

## Before You Code
1. Baca [docs/PROJECT_MEMORY.md](./docs/PROJECT_MEMORY.md) untuk constraint hardware & keputusan arsitektur.
2. Cek [docs/DEV_BACKLOG.md](./docs/DEV_BACKLOG.md) untuk task aktif & acceptance criteria.
3. Rujuk [homelab_netmap_control_architecture_spec.md](./homelab_netmap_control_architecture_spec.md) untuk kontrak lengkap.

## Hard Rules
- **Pragmatic & Zero Over-Engineering:** Jangan tambah library berat, DB eksternal, message broker, atau drag-and-drop builder.
- **Huawei AR1220V (`V200R003`):** SSH wajib allow legacy KEX (`diffie-hellman-group1-sha1`), host key (`ssh-rsa`), cipher (`aes128-cbc`, `3des-cbc`).
- **Cisco Catalyst 2960 (64 MB RAM):** Max 1 sesi Telnet aktif per device (`sync.Mutex` / single-worker queue, timeout `15s`). Jangan pernah polling via CLI — gunakan SNMPv2c.
- **Pure Go / No CGO:** Gunakan `modernc.org/sqlite` agar binary mudah di-cross-compile ke `linux/arm64` (Armbian STB).
- **Secrets Isolation:** Kredensial & SNMP community hanya di `.env`, tidak pernah di-hardcode di YAML/source atau dikirim ke frontend.
- **Anti Command Injection:** Validasi `port` terhadap whitelist `topology.yaml`, `vlan_id` `1..4094`. Jangan buat endpoint raw CLI execution.

## Structure
- `cmd/server/` — entrypoint Go, HTTP server, embed `web/dist/`
- `internal/config/` — loader `topology.yaml` & `.env`
- `internal/store/` — in-memory state cache (`sync.RWMutex`) + SQLite `audit_logs`
- `internal/poller/` — SNMPv2c & ICMP poller + SSE hub
- `internal/drivers/` — `NetworkDriver` interface, queue mutex, `huawei_ssh.go`, `cisco_telnet.go`
- `internal/api/` — REST handlers, SSE endpoint, single-admin auth middleware
- `web/` — React + TypeScript + Vite + Tailwind CSS (custom SVG topology)
- `config/` — `topology.example.yaml` (file aktif `topology.yaml` di-gitignore)
- `data/` — runtime SQLite database (di-gitignore)

## After Finishing a Task
- Update checkbox di `docs/DEV_BACKLOG.md`.
- Catat temuan hardware baru atau keputusan arsitektur di `docs/PROJECT_MEMORY.md`.
