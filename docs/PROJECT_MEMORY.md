# Project Memory — Homelab NetMap & Control

> Persistent context file untuk AI Coding Agent & developer. Update file ini setiap kali ada keputusan arsitektur baru, fakta hardware terverifikasi, atau milestone yang selesai.

---

## 1. Project Identity

- **Name:** Homelab NetMap & Control (`homelab-netmap`)
- **Purpose:** Interactive live homelab topology map (dark-mode schematic SVG terinspirasi `ha-homelab-map`) dengan kemampuan **direct control** ke perangkat jaringan.
- **Core Principle:** Pragmatic, Zero Over-Engineering, Single-Container Deployment untuk **Armbian STB (ARM64)**.
- **Spec Utama:** [homelab_netmap_control_architecture_spec.md](../homelab_netmap_control_architecture_spec.md)
- **Backlog Utama:** [DEV_BACKLOG.md](./DEV_BACKLOG.md)

---

## 2. Current State

- **Last Updated:** 2026-12-31
- **Current Phase:** **Phase 1, 2 & 3 selesai (100% MVP Complete!)**. **Next:** Release tag `v0.2.0` & Phase 4 (`P4-01` smoke test Cisco 2960 asli, `P4-02` `go test -race`).
- **Implemented Code:** Single-binary Go (`web/embed.go`, `config`, `store` state+SQLite audit, `poller`, `drivers` queue+huawei_ssh/plink+cisco_telnet, `api` auth+read+control+embedded SPA, `cmd/server`) + React/TS/Tailwind v4 (`TopologyMap`, `DeviceRack`, `ControlDrawer`, `AuditLogDrawer`, `LoginModal`, `useLiveMap`).
- **Toolchain Verified:** Go `1.26.0` (auto-upgraded oleh `x/crypto v0.62.0`; `gosnmp v1.47.0`, `modernc.org/sqlite v1.64.0`, `yaml.v3`) + Node `v24.21.0` (React 19, Vite 6, Tailwind v4).

---

## 3. Hardware Constraints (CRITICAL — Jangan Dilanggar)

| Device | Model / OS | Default Host (Example) | Protocol | Hard Constraints |
| :--- | :--- | :--- | :--- | :--- |
| Core Router | Huawei AR1220V (`V200R003`) | `192.168.100.37` | SSH (22) + SNMPv2c | Firmware lama. SSH wajib allow legacy: `KexAlgorithms=+diffie-hellman-group1-sha1`, `HostKeyAlgorithms=+ssh-rsa`, `Ciphers=+aes128-cbc,3des-cbc`, `MACs=+hmac-sha1,hmac-md5`. |
| Core Switch | Cisco Catalyst 2960 (`DAIYAN-SWITCH`) | `192.168.100.2` | Telnet (23) + SNMPv2c | RAM kecil (64 MB). **Max 1 koneksi Telnet aktif pada satu waktu** (wajib per-device mutex/queue). **Dilarang** polling via CLI; gunakan SNMPv2c. |
| Fibre ONT | Modem | `192.168.100.1` | ICMP / HTTP | Read-only monitoring. |
| Compute Nodes | 3x Armbian STB (ARM64) | TBD | HTTP Agent / SSH / Ping | Target deployment via Docker Compose. |
| Cloud Node | VPS (Public IP) | TBD | ICMP / HTTP Healthcheck | Terhubung via Tailscale / WireGuard. |

---

## 4. Architecture & Coding Patterns (ADR Summary)

1. **ADR-001: Go Backend + Pure-Go SQLite (`modernc.org/sqlite`)**
   - Footprint < 30 MB RAM, ideal untuk Armbian STB.
   - `CGO_ENABLED=0` memudahkan cross-compile ke `linux/arm64` di Docker multi-stage.
2. **ADR-002: SSE instead of WebSocket**
   - Push real-time satu arah (Server → Browser). Lebih sederhana, auto-reconnect bawaan via `EventSource`.
3. **ADR-003: Adapter / Driver Pattern (`NetworkDriver`)**
   - Memisahkan logika vendor Huawei SSH & Cisco Telnet dari REST handlers.
4. **ADR-004: Per-Device Single-Worker Command Queue (`sync.Mutex`)**
   - Semua write command (`SetPortState`, `SetAccessVlan`, `SaveConfig`, `GetRunningConfig`) wajib antre per device dengan timeout `15s`.
5. **ADR-005: Decoupled Read Path vs Write Path**
   - Read: goroutine SNMP + ICMP polling tiap `5-10s` → in-memory state (`sync.RWMutex`) → SSE broadcast.
   - Write: on-demand SSH/Telnet → catat ke SQLite `audit_logs` → trigger immediate SNMP refresh.
6. **ADR-006: Declarative `topology.yaml` (No Drag-and-Drop Builder)**
   - Tidak membuat drag-and-drop topology editor di MVP. Edit posisi node/port/kabel di YAML.
7. **ADR-007: Custom SVG Frontend (React + TS + Vite + Tailwind)**
   - Estetika dark-mode schematic, animasi kabel `stroke-dashoffset` proporsional dengan `in_bps`/`out_bps`.

---

## 5. REST & SSE Contract

| Method | Endpoint | Purpose | Auth |
| :--- | :--- | :--- | :--- |
| `POST` | `/api/auth/login` | Login 1 admin user, set `HttpOnly` cookie | Public |
| `GET` | `/api/topology` | Struktur statis `topology.yaml` (tanpa secret) + snapshot state | Session / LAN |
| `GET` | `/api/events` | SSE stream status port, trafik (`in_bps`, `out_bps`), latency | Session / LAN |
| `POST` | `/api/devices/{id}/ports/{port}/state` | `{"up": true\|false}` — toggle port state | Required |
| `POST` | `/api/devices/{id}/ports/{port}/vlan` | `{"vlan_id": 10}` — ubah access VLAN (Cisco 2960) | Required |
| `POST` | `/api/devices/{id}/save` | `save` (Huawei) / `write memory` (Cisco) | Required |
| `GET` | `/api/devices/{id}/config` | Ambil running-config terakhir via queue | Required |
| `GET` | `/api/logs` | 50 riwayat aksi terbaru dari SQLite | Required |

---

## 6. Security Rules (Non-Negotiable)

1. Tidak boleh diekspos publik langsung — hanya akses via **LAN / Tailscale**.
2. Single admin auth via `.env` (`ADMIN_PASSWORD_HASH` bcrypt).
3. Semua kredensial (SSH, Telnet, SNMP community) hanya di `.env`, tidak pernah masuk `topology.yaml` atau response API.
4. Anti command injection:
   - `port` wajib match whitelist di `topology.yaml`.
   - `vlan_id` wajib integer `1..4094`.
   - **Dilarang** membuat endpoint raw CLI execution di MVP.

---

## 7. Open Questions / To Verify on Real Hardware

- [ ] Daftar lengkap `if_index` SNMP di Huawei AR1220V (`snmpwalk`) dan Cisco 2960.
- [ ] Apakah Cisco 2960 memakai `enable` password terpisah dari login Telnet?
- [ ] Apakah Huawei AR1220V menggunakan prompt konfirmasi `[Y/N]:` saat menjalankan `save`?
- [ ] Konfigurasi host/IP aktual untuk 3x Armbian STB dan Cloud VPS (via Tailscale).
- [ ] Apakah container di Armbian STB akan memakai `network_mode: host` atau bridge + `CAP_NET_RAW` untuk ICMP ping?

---

## 8. Decision Log

| Date | Decision | Note |
| :--- | :--- | :--- |
| 2026-12-31 | Init workspace, backlog, memory, templates | Berdasarkan spec v1 (`homelab_netmap_control_architecture_spec.md`). |
| 2026-12-31 | Pakai stdlib `net/http` Go 1.24 (`ServeMux`) | Zero dependency tambahan untuk routing; `yaml.v3` + zero-dep `.env` loader. |
| 2026-12-31 | ICMP via OS `ping` + `ResponseController` untuk SSE | Tidak butuh `CAP_NET_RAW` di container; `WriteTimeout` dimatikan hanya untuk `/api/events`. |
| 2026-12-31 | Port URL param pakai encoding `%2F` (`Fa0%2F1`, `GE0%2F0%2F1`) | Standar REST; `r.PathValue("port")` unescape otomatis lalu divalidasi whitelist `topology.yaml`. |
| 2026-12-31 | **VERIFIED AR1220V (`192.168.100.37`) live via `plink`** | `GET /api/devices/ar1220/config` **berhasil mengembalikan running-config asli** dari Huawei AR1220V `V200R003` menggunakan PuTTY `plink` 0.79 (`-pwfile`). |
| 2027-01-01 | Packaging STB & CI Release (`v*` tag) | `Dockerfile` multi-stage (Alpine + `putty` untuk `plink`, `openssh-client`, `iputils`), `docker-compose.yml` (`network_mode: host`, persist `./data/putty`), dan `.github/workflows/release.yml` (GitHub Release `linux/arm64`+`amd64` tar.gz + GHCR multi-arch image). |
| 2027-01-01 | Single-Admin Auth (`P3-01`) via HMAC-signed `HttpOnly` cookie + bcrypt | Stateless (tidak butuh tabel session), actor tercatat di `audit_logs`, dan flag `-hash-password` untuk generate `ADMIN_PASSWORD_HASH`. Auth aktif otomatis begitu `ADMIN_PASSWORD_HASH` diisi di `.env`. |
| 2027-01-01 | Embed `web/dist` via `web/embed.go` (`P3-04`) | Aplikasi menjadi 1 binary static utuh (tidak butuh folder `web/dist/` terpisah di Docker image maupun release archive). |
| 2027-01-01 | Interactive SVG Canvas (pan, zoom, draggable nodes) | Zero library eksternal; drag node aktif lewat tombol `MOVE NODES`, snap grid 10px, simpan posisi di `localStorage` + tombol `COPY POS` (snippet YAML) & `RESET`. `topology.yaml` tetap read-only & aman. |
