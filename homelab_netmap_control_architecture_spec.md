# Homelab NetMap & Control — Technical Specification

> **Purpose:** Blueprint arsitektur & panduan implementasi lengkap untuk **AI Coding Agent**.
> **Style:** Interactive Live Homelab Topology (terinspirasi dari `ha-homelab-map`) dengan kemampuan **direct control** ke perangkat jaringan.
> **Core Principle:** Pragmatic, Zero Over-Engineering, Single-Container Deployment untuk Armbian STB.

---

## 1. System Context & Hardware Constraints

AI Agent **WAJIB** memperhatikan batasan hardware berikut saat menulis driver/konektor:

| Device | Model / OS | Access Protocol | Critical Constraints |
| :--- | :--- | :--- | :--- |
| **Core Router** | Huawei AR1220V (`V200R003`) | **SSH** (port 22) + **SNMPv2c** | Firmware lama. SSH wajib mengizinkan legacy algorithm: `KexAlgorithms=+diffie-hellman-group1-sha1`, `HostKeyAlgorithms=+ssh-rsa`, `Ciphers=+aes128-cbc,3des-cbc`. |
| **Core Switch** | Cisco Catalyst 2960 (`DAIYAN-SWITCH`) | **Telnet** (port 23) + **SNMPv2c** | RAM kecil (64 MB). **Hanya boleh 1 koneksi Telnet aktif pada satu waktu** (gunakan queue/mutex). Hindari polling via CLI; gunakan SNMPv2c. |
| **Compute Nodes** | 3x Armbian STB (ARM64) | HTTP Agent / SSH / Ping | Host untuk menjalankan aplikasi ini via Docker Compose. |
| **Cloud Node** | VPS (Public IP) | ICMP / HTTP Healthcheck | Dihubungkan via Tailscale/WireGuard. |

---

## 2. Tech Stack (Pragmatic & Lightweight)

* **Backend:** **Go (1.22+)** — low memory footprint (< 30 MB RAM), ideal untuk Armbian STB.
  * Router HTTP: `chi` atau `net/http` standar (Go 1.22+).
  * Real-time Push: **Server-Sent Events (SSE)** (lebih simpel daripada WebSocket karena komunikasi push bersifat satu arah: Server → UI).
  * SNMP Client: `gosnmp` (`github.com/gosnmp/gosnmp`).
  * SSH Client (Huawei): `golang.org/x/crypto/ssh` dengan konfigurasi legacy `Config`.
  * Telnet Client (Cisco): `net.DialTimeout` standar (state-machine read/write sederhana, tanpa library berat).
  * Storage: **`topology.yaml`** (source of truth topologi) + **SQLite** (`modernc.org/sqlite`, pure Go tanpa CGO) untuk audit log aksi.
* **Frontend:** **React + TypeScript + Vite + Tailwind CSS**
  * Topology Rendering: **Custom SVG Component** (meniru estetika *dark-mode schematic* ala `ha-homelab-map`: node rak, ikon port, kabel animasi `stroke-dashoffset` yang kecepatannya proporsional dengan trafik SNMP).
  * State Management: React Hooks + `EventSource` (SSE).
* **Deployment:** **Multi-stage Dockerfile** → 1 binary Go yang men-serve API (`/api/*`) sekaligus static files React (`/*`).

---

## 3. Recommended Coding Patterns

AI Agent harus menerapkan 4 pattern utama ini:

### A. Adapter / Driver Pattern (Unified Device Interface)
Pisahkan logika vendor Huawei dan Cisco di balik satu interface agar REST handler tetap bersih:

```go
package network

type PortStatus struct {
    Name        string `json:"name"`
    AdminUp     bool   `json:"admin_up"`
    OperUp      bool   `json:"oper_up"`
    SpeedMbps   uint64 `json:"speed_mbps"`
    InBps       uint64 `json:"in_bps"`
    OutBps      uint64 `json:"out_bps"`
    VlanID      int    `json:"vlan_id,omitempty"`
}

type NetworkDriver interface {
    SetPortState(port string, up bool) error
    SetAccessVlan(port string, vlanID int) error
    SaveConfig() error
    GetRunningConfig() (string, error)
}
```

### B. Single-Worker Command Queue (Per-Device Mutex)
Karena Cisco 2960 & Huawei AR1220V rentan crash/VTY lock jika menerima koneksi CLI bersamaan:
* Setiap device ID memiliki `sync.Mutex` (atau buffered channel worker berukuran 1).
* Semua perintah write/control (`SetPortState`, `SetAccessVlan`, `SaveConfig`) **wajib** melewati antrean ini dengan timeout ketat (`15s`).

### C. Decoupled Polling Loop vs Control Plane
* **Read Path (SNMP + ICMP):** Berjalan di goroutine terpisah setiap `5-10 detik`, menyimpan snapshot terbaru ke **in-memory state** (`sync.RWMutex`), lalu broadcast diff/snapshot via **SSE** ke semua browser yang terbuka.
* **Write Path (SSH/Telnet):** Hanya dieksekusi on-demand saat user menekan tombol di UI. Setelah sukses, catat ke tabel `audit_logs` di SQLite dan trigger refresh SNMP segera.

### D. Declarative Topology (`topology.yaml`)
Jangan buat UI drag-and-drop builder di MVP (over-engineer). Semua posisi node, daftar port, dan kabel didefinisikan di satu file YAML yang mudah diedit.

---

## 4. Folder Structure

```text
homelab-netmap/
├── cmd/server/main.go          # Entrypoint, HTTP server, embed static dist/
├── internal/
│   ├── config/                 # Loader topology.yaml & .env
│   ├── store/                  # SQLite audit log & in-memory state cache
│   ├── poller/                 # SNMPv2c & ICMP background poller + SSE hub
│   ├── drivers/
│   │   ├── driver.go           # Interface NetworkDriver + per-device queue
│   │   ├── huawei_ssh.go       # SSH legacy config (AR1220V V200R003)
│   │   └── cisco_telnet.go     # Telnet state-machine (Catalyst 2960)
│   └── api/                    # REST handlers + auth middleware (single admin)
├── web/                        # React + Vite + Tailwind
│   ├── src/
│   │   ├── components/
│   │   │   ├── TopologyMap.tsx # SVG Canvas + Animated Cables
│   │   │   ├── DeviceRack.tsx  # Rack unit & port indicators
│   │   │   └── ControlDrawer.tsx # Slide-over panel saat klik device/port
│   │   ├── hooks/useLiveMap.ts # EventSource (SSE) hook
│   │   └── App.tsx
├── config/
│   └── topology.example.yaml   # Template topologi homelab
├── Dockerfile                  # Multi-stage build (Node -> Go -> Alpine)
└── docker-compose.yml
```

---

## 5. Configuration Schema (`topology.yaml`)

```yaml
poll_interval_seconds: 5

devices:
  - id: ont
    name: "Fibre ONT"
    type: modem
    host: "192.168.100.1"
    position: { x: 80, y: 60 }

  - id: ar1220
    name: "Huawei AR1220V"
    type: router
    driver: huawei_ssh
    host: "192.168.100.37"
    snmp_community: "${AR1220_SNMP_COMMUNITY}"
    position: { x: 80, y: 180 }
    ports:
      - { name: "GE0/0/0", label: "GE0 (WAN)", if_index: 1 }
      - { name: "GE0/0/1", label: "GE1 (LAN)", if_index: 2 }

  - id: switch-2960
    name: "DAIYAN-SWITCH (2960)"
    type: switch
    driver: cisco_telnet
    host: "192.168.100.2"
    snmp_community: "${CISCO_SNMP_COMMUNITY}"
    position: { x: 380, y: 180 }
    ports:
      - { name: "Fa0/1", label: "1", if_index: 10001 }
      - { name: "Fa0/2", label: "2", if_index: 10002 }
      # Tambahkan port lain sesuai kebutuhan

links:
  - id: link-ont-ar
    from: { device: ont, port: "LAN1" }
    to: { device: ar1220, port: "GE0/0/0" }
    color: "#3b82f6"

  - id: link-ar-sw
    from: { device: ar1220, port: "GE0/0/1" }
    to: { device: switch-2960, port: "Fa0/1" }
    color: "#10b981"
```

---

## 6. REST API & SSE Contract

| Method | Endpoint | Description |
| :--- | :--- | :--- |
| `POST` | `/api/auth/login` | Login 1 admin user (set `HttpOnly` session cookie). |
| `GET` | `/api/topology` | Mengembalikan struktur statis `topology.yaml` + state terbaru. |
| `GET` | `/api/events` | **SSE stream** update status port, trafik (`in_bps`, `out_bps`), dan latency setiap siklus polling. |
| `POST` | `/api/devices/{id}/ports/{port}/state` | Body: `{"up": true\|false}` — toggle `shutdown`/`no shutdown` (`undo shutdown` di Huawei). |
| `POST` | `/api/devices/{id}/ports/{port}/vlan` | Body: `{"vlan_id": 10}` — ubah access VLAN (Cisco 2960). |
| `POST` | `/api/devices/{id}/save` | Eksekusi `save` (Huawei) atau `write memory` (Cisco). |
| `GET` | `/api/devices/{id}/config` | Ambil running-config terakhir (on-demand via queue). |
| `GET` | `/api/logs` | Ambil 50 riwayat aksi kontrol terbaru dari SQLite. |

---

## 7. Security Rules (Minimal & Effective)

1. **No Public Exposure:** Akses dashboard hanya via **LAN / Tailscale**.
2. **Single Admin Auth:** Password disimpan di `.env` (`ADMIN_PASSWORD_HASH` bcrypt atau env secret).
3. **Secrets Isolation:** Kredensial SSH Huawei, Telnet Cisco, dan SNMP community hanya di `.env`, **tidak pernah** dikirim ke frontend atau di-hardcode di `topology.yaml`.
4. **Input Validation (Anti Command Injection):**
   * `port` wajib cocok dengan whitelist port di `topology.yaml` (misal `Fa0/1` atau `GE0/0/1`).
   * `vlan_id` wajib integer `1..4094`.
   * Tidak ada endpoint "raw CLI command execution" di MVP.

---

## 8. Phased Implementation Plan (Untuk AI Agent)

Kerjakan secara berurutan agar setiap tahap bisa langsung dites:

* **Phase 1 — Foundation & Read-Only Map:**
  1. Setup Go module + loader `topology.yaml` + `.env`.
  2. Implementasi **SNMPv2c & ICMP Poller** + in-memory store + SSE `/api/events`.
  3. Buat React SVG `TopologyMap.tsx` + animasi garis kabel berdasarkan `in_bps`/`out_bps`.
* **Phase 2 — Control Drivers (Write Path):**
  1. Implementasi `huawei_ssh.go` dengan legacy KEX (`diffie-hellman-group1-sha1`), host key (`ssh-rsa`), dan cipher (`aes128-cbc`).
  2. Implementasi `cisco_telnet.go` dengan per-device `sync.Mutex` queue dan timeout.
  3. Implementasi SQLite `audit_logs` untuk mencatat setiap aksi.
* **Phase 3 — Interactive UI & Packaging:**
  1. Tambahkan `ControlDrawer.tsx` saat user klik port/device di SVG.
  2. Tambahkan auth login sederhana (`HttpOnly` cookie).
  3. Buat `Dockerfile` multi-stage & `docker-compose.yml` untuk deployment di Armbian STB.