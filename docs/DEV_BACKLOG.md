# Development Backlog & Phase Breakdown — Homelab NetMap & Control

> **Source Spec:** [homelab_netmap_control_architecture_spec.md](../homelab_netmap_control_architecture_spec.md)
> **Status:** Phase 1, 2 & 3 complete (MVP ready! — next: Phase 4 hardware smoke test & polish)
> **Target Environment:** Armbian STB (ARM64), single-container Docker deployment (< 30 MB RAM backend)

Legend:
- `[x]` Done
- `[ ]` Todo
- Priority: **P0** (Blocker / Critical), **P1** (Core MVP), **P2** (Polish / Post-MVP)

---

## Phase 0 — Project Initialization & Planning

**Goal:** Menyiapkan struktur folder, dokumentasi fase, backlog, memory/context AI agent, dan template konfigurasi.

- [x] **P0-01** `[P0]` Init folder structure sesuai arsitektur (`cmd/`, `internal/`, `web/`, `config/`, `docs/`, `data/`)
- [x] **P0-02** `[P0]` Buat `docs/DEV_BACKLOG.md` (breakdown phase + acceptance criteria)
- [x] **P0-03** `[P0]` Buat `docs/PROJECT_MEMORY.md` & `AGENTS.md` (persistent context & guardrails)
- [x] **P0-04** `[P0]` Buat `config/topology.example.yaml`, `.env.example`, `.gitignore`, `README.md`

**Exit Criteria:** Repo siap untuk langsung mulai Phase 1 tanpa setup ulang struktur.

---

## Phase 1 — Foundation & Read-Only Live Map

**Goal:** Backend Go dapat membaca `topology.yaml` & `.env`, melakukan polling SNMPv2c + ICMP ke perangkat secara periodik, menyimpan state in-memory, menyiarkan update via SSE, dan Frontend React menampilkan peta SVG interaktif dengan animasi kabel sesuai trafik.

### Backend (`Go 1.22+`)
- [x] **P1-01** `[P0]` Setup `go.mod` & dependencies ringan (`gopkg.in/yaml.v3`, stdlib `net/http` Go 1.24; `gosnmp` menyusul di P1-04)
  - *Acceptance Criteria:* `go mod tidy` & `go build ./cmd/server` berhasil.
- [x] **P1-02** `[P0]` Implementasi `internal/config/` — loader `topology.yaml` + ekspansi env `${VAR}` untuk secrets + validasi schema dasar
  - *Deps:* P1-01
  - *Acceptance Criteria:*
    - Secrets (SNMP community, SSH/Telnet creds) **tidak** di-hardcode di YAML dan **tidak** terekspos di response API.
    - Validasi whitelist device ID, port name, dan `if_index`.
- [x] **P1-03** `[P0]` Implementasi `internal/store/state.go` — in-memory thread-safe snapshot cache (`sync.RWMutex`)
  - *Deps:* P1-02
  - *Acceptance Criteria:* Menyimpan status device (up/down, latency ms) dan status port (`AdminUp`, `OperUp`, `SpeedMbps`, `InBps`, `OutBps`, `VlanID`).
- [x] **P1-04** `[P0]` Implementasi `internal/poller/snmp.go` — SNMPv2c poller (`gosnmp`) untuk Huawei AR1220V & Cisco 2960
  - *Deps:* P1-02, P1-03
  - *Acceptance Criteria:*
    - Hitung delta counter `ifInOctets`/`ifOutOctets` (32-bit IF-MIB) ke `in_bps` & `out_bps`.
    - Handle counter wrap-around dan timeout perangkat tanpa menghentikan loop poller.
- [x] **P1-05** `[P1]` Implementasi `internal/poller/icmp.go` — ICMP healthcheck via OS `ping` (tanpa `CAP_NET_RAW`) untuk ONT, STB, dan VPS Cloud Node
  - *Deps:* P1-03
  - *Acceptance Criteria:* Status reachability + RTT latency diperbarui tiap `poll_interval_seconds`.
- [x] **P1-06** `[P0]` Implementasi `internal/poller/hub.go` — SSE broadcaster + loop polling ter-decouple (5–10s) + `TriggerRefresh()`
  - *Deps:* P1-04, P1-05
  - *Acceptance Criteria:* Multiple client bisa subscribe/unsubscribe tanpa goroutine leak atau blocking slow client.
- [x] **P1-07** `[P0]` Implementasi `internal/api/` (read-only endpoints)
  - [x] `GET /api/topology` (struktur statis sanitasi + snapshot state terbaru)
  - [x] `GET /api/events` (SSE stream)
  - [x] `GET /api/health` (liveness check untuk container)
  - *Deps:* P1-06
  - *Acceptance Criteria:* `curl -N /api/events` menampilkan event JSON berkala; tidak ada secret dalam output JSON.
- [x] **P1-08** `[P0]` Setup `cmd/server/main.go` — graceful shutdown, config wiring, mock/dry-run mode opsional untuk dev lokal tanpa hardware
  - *Deps:* P1-07

### Frontend (`React + TypeScript + Vite + Tailwind CSS`)
- [x] **P1-09** `[P0]` Init project di `web/` (Vite 6 + React 19 + TS + Tailwind CSS v4, dark-mode schematic theme)
- [x] **P1-10** `[P0]` Implementasi `web/src/hooks/useLiveMap.ts` — fetch `/api/topology` + subscribe `EventSource('/api/events')` + auto-reconnect
  - *Deps:* P1-07, P1-09
- [x] **P1-11** `[P0]` Implementasi `web/src/components/DeviceRack.tsx` — tampilan rack unit, status LED perangkat, dan indikator tiap port (up/down/admin-down)
  - *Deps:* P1-09
- [x] **P1-12** `[P0]` Implementasi `web/src/components/TopologyMap.tsx` — SVG canvas, kabel antar port, dan animasi `stroke-dashoffset` proporsional dengan `in_bps`/`out_bps`
  - *Deps:* P1-10, P1-11
  - *Acceptance Criteria:* Kecepatan animasi & visual garis berubah nyata saat trafik naik/turun atau link putus.
- [x] **P1-13** `[P1]` Wire `web/src/App.tsx` — top status bar (last update, connection status SSE, device summary) + integrasi `TopologyMap`
  - *Deps:* P1-12

**Phase 1 Exit Criteria:**
- Peta SVG dark-mode tampil akurat sesuai `topology.yaml`.
- Update SNMPv2c & ICMP masuk realtime via SSE tanpa refresh browser.
- Tidak ada kebocoran memory atau crash saat salah satu perangkat offline.

---

## Phase 2 — Control Drivers & Audit Log (Write Path)

**Goal:** Kemampuan kontrol langsung (port up/down, ganti access VLAN Cisco, save config, baca running-config) yang aman terhadap perangkat legacy dan tercatat di SQLite.

- [x] **P2-01** `[P0]` Implementasi `internal/drivers/driver.go`
  - Interface `NetworkDriver` (`SetPortState`, `SetAccessVlan`, `SaveConfig`, `GetRunningConfig`)
  - Registry driver per device ID
  - **Single-Worker Command Queue (per-device `sync.Mutex` / channel buffer 1)** dengan timeout ketat `15s`
  - *Acceptance Criteria:* Request paralel ke device yang sama dieksekusi serial (tidak pernah membuka 2 sesi CLI bersamaan).
- [x] **P2-02** `[P0]` Implementasi `internal/drivers/huawei_ssh.go` (Huawei AR1220V `V200R003`)
  - Legacy SSH config: `KexAlgorithms=+diffie-hellman-group1-sha1`, `HostKeyAlgorithms=+ssh-rsa`, `Ciphers=+aes128-cbc,3des-cbc`
  - Implementasi `shutdown` / `undo shutdown`, `save` (handle konfirmasi `Y/N`), dan `display current-configuration`
  - *Deps:* P2-01
  - *Acceptance Criteria:* Diuji langsung ke Huawei AR1220V atau mock SSH server legacy; koneksi selalu ditutup bersih (`defer close`). *(Unit test queue selesai; uji ke AR1220V fisik di P4-01.)*
- [x] **P2-03** `[P0]` Implementasi `internal/drivers/cisco_telnet.go` (Cisco Catalyst 2960 `DAIYAN-SWITCH`)
  - Pure `net.DialTimeout` Telnet state-machine (tanpa library berat)
  - Handle IAC negotiation dasar, login prompt, `enable` password, terminal length `0`
  - Implementasi `shutdown` / `no shutdown`, `switchport mode access` + `switchport access vlan <id>`, `write memory`, `show running-config`
  - *Deps:* P2-01
  - *Acceptance Criteria:* Hanya 1 sesi Telnet aktif dalam satu waktu; timeout & error handling bersih agar VTY tidak nyangkut. *(Unit test IAC & queue selesai; uji ke 2960 fisik di P4-01.)*
- [x] **P2-04** `[P0]` Implementasi `internal/store/audit.go` — SQLite (`modernc.org/sqlite`, pure Go tanpa CGO)
  - Tabel `audit_logs` (`id`, `timestamp`, `actor`, `device_id`, `action`, `target`, `payload`, `status`, `error_message`)
  - Query 50 log terbaru
  - *Acceptance Criteria:* Tidak butuh CGO sehingga cross-compile `linux/arm64` tetap mulus.
- [x] **P2-05** `[P0]` Implementasi write REST endpoints + strict input validation di `internal/api/control.go`
  - `POST /api/devices/{id}/ports/{port}/state` (`{"up": true|false}`)
  - `POST /api/devices/{id}/ports/{port}/vlan` (`{"vlan_id": 1..4094}`)
  - `POST /api/devices/{id}/save`
  - `GET /api/devices/{id}/config`
  - `GET /api/logs`
  - *Deps:* P2-02, P2-03, P2-04
  - *Acceptance Criteria:*
    - `port` wajib ada di whitelist `topology.yaml`.
    - `vlan_id` wajib integer `1..4094`.
    - **Tidak ada** endpoint raw CLI command.
    - Setiap aksi sukses/gagal tercatat di `audit_logs` dan aksi sukses memicu immediate SNMP refresh.

**Phase 2 Exit Criteria:**
- Toggle port Huawei & Cisco bekerja serial melalui queue mutex.
- Ganti VLAN Cisco tervalidasi ketat dan tercatat di SQLite.
- Tidak terjadi VTY lock pada Cisco 2960.

---

## Phase 3 — Interactive Control UI, Auth & Deployment Packaging

**Goal:** Panel kontrol interaktif di UI, proteksi login single admin, dan 1 container siap deploy di Armbian STB.

- [x] **P3-01** `[P0]` Implementasi auth middleware & login endpoint di `internal/api/auth.go`
  - `POST /api/auth/login` (verifikasi `ADMIN_PASSWORD_HASH` bcrypt dari `.env`)
  - Set session cookie HMAC-SHA256 `HttpOnly`, `SameSite=Lax`
  - Protect semua endpoint write, `config`, dan `logs` (bypass otomatis hanya jika `ADMIN_PASSWORD_HASH` kosong di mode dev LAN)
  - `POST /api/auth/logout` & `GET /api/auth/me`
  - Flag helper: `go run ./cmd/server -hash-password <pw>` untuk generate bcrypt hash
- [x] **P3-02** `[P0]` Implementasi `web/src/components/ControlDrawer.tsx`
  - Slide-over panel saat klik device atau port di SVG
  - Toggle Admin Up/Down port (dengan konfirmasi inline)
  - Form ubah Access VLAN (`1..4094`)
  - Tombol Save Config & viewer `running-config` (dengan copy)
  - *Deps:* P2-05
- [x] **P3-03** `[P1]` Implementasi Login Modal (`LoginModal.tsx`) & Audit Log drawer (`web/src/components/AuditLogDrawer.tsx`) + tombol `LOGS`/`SIGN IN`/`LOGOUT` di top bar
  - Menampilkan 50 riwayat aksi terbaru dari `/api/logs`
  - Otomatis membuka modal login saat menerima `401`
  - *Deps:* P3-01, P3-02
- [x] **P3-04** `[P0]` Embed static build `web/dist/` ke binary Go (`web/embed.go` `//go:embed all:dist`) + SPA fallback routing
  - *Deps:* P1-13, P3-02
  - *Acceptance Criteria:* Single binary jalan mandiri dari direktori mana saja tanpa folder `web/dist/` terpisah.
- [x] **P3-05** `[P0]` Buat `Dockerfile` multi-stage (Node build `web/` → Go build pure Go `CGO_ENABLED=0` → Alpine minimal + `putty`/`plink`, `openssh-client`, `iputils`)
  - Support `linux/arm64` (Armbian STB) & `linux/amd64`
  - *Deps:* P3-04
- [x] **P3-06** `[P0]` Buat `docker-compose.yml` + GitHub Actions tag release workflow (`.github/workflows/release.yml`)
  - Mount `./config/topology.yaml` (read-only), `./data/` (SQLite + putty host key cache), `.env` file
  - `network_mode: host` agar akses LAN (SNMP/ICMP/SSH/Telnet) langsung mulus
  - *Deps:* P3-05

**Phase 3 Exit Criteria:**
- Single container berjalan stabil di Armbian STB dengan penggunaan RAM rendah.
- Auth cookie mencegah akses kontrol tanpa login.
- Audit log tetap persisten setelah container restart.

---

## Phase 4 — Verification, Hardening & Optional Enhancements (Post-MVP)

- [ ] **P4-01** `[P1]` Live hardware smoke test di jaringan homelab asli (verifikasi `if_index`, SSH prompt Huawei, Telnet prompt Cisco, VTY release)
- [ ] **P4-02** `[P1]` Race detector test (`go test -race ./...`) & simulasi disconnect/timeout perangkat
- [ ] **P4-03** `[P2]` Export / backup running-config otomatis sebelum save
- [ ] **P4-04** `[P2]` Sparkline grafik trafik mini di `ControlDrawer.tsx` (in-memory ring buffer, tanpa TSDB berat)
- [ ] **P4-05** `[P2]` Notifikasi sederhana (Telegram/webhook) saat link kritis down

---

## Suggested Implementation Order (Fastest Vertical Slice)

1. `P1-01` → `P1-02` → `P1-03` → `P1-07` → `P1-08` (skeleton API + mock state)
2. `P1-04` → `P1-05` → `P1-06` (real SNMP/ICMP polling + SSE)
3. `P1-09` → `P1-10` → `P1-11` → `P1-12` → `P1-13` (live read-only SVG map)
4. `P2-01` → `P2-04` → `P2-02` → `P2-03` → `P2-05` (control plane + audit log)
5. `P3-01` → `P3-02` → `P3-03` → `P3-04` → `P3-05` → `P3-06` (UI control, auth, Docker)
