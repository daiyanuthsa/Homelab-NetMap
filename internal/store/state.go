package store

import (
	"sync"
	"time"

	"homelab-netmap/internal/config"
)

// PortStatus represents live SNMP/operational state for a single interface.
type PortStatus struct {
	Name      string `json:"name"`
	AdminUp   bool   `json:"admin_up"`
	OperUp    bool   `json:"oper_up"`
	SpeedMbps uint64 `json:"speed_mbps"`
	InBps     uint64 `json:"in_bps"`
	OutBps    uint64 `json:"out_bps"`
	VlanID    int    `json:"vlan_id,omitempty"`
}

// DeviceState represents live reachability and port states for a single device.
type DeviceState struct {
	ID          string                `json:"id"`
	Up          bool                  `json:"up"`
	LatencyMs   float64               `json:"latency_ms"`
	LastChecked time.Time             `json:"last_checked,omitempty"`
	Error       string                `json:"error,omitempty"`
	Ports       map[string]PortStatus `json:"ports,omitempty"`
}

// Snapshot is an immutable point-in-time view of all devices.
type Snapshot struct {
	UpdatedAt time.Time              `json:"updated_at"`
	Devices   map[string]DeviceState `json:"devices"`
}

// StateStore maintains thread-safe in-memory device and port state.
type StateStore struct {
	mu      sync.RWMutex
	devices map[string]DeviceState
	updated time.Time
}

// NewStateStore initializes an empty store pre-seeded with device/port keys from topology.
func NewStateStore(topo *config.Topology) *StateStore {
	devices := make(map[string]DeviceState, len(topo.Devices))
	for _, d := range topo.Devices {
		ports := make(map[string]PortStatus, len(d.Ports))
		for _, p := range d.Ports {
			ports[p.Name] = PortStatus{Name: p.Name}
		}
		devices[d.ID] = DeviceState{
			ID:    d.ID,
			Ports: ports,
		}
	}
	return &StateStore{
		devices: devices,
		updated: time.Now().UTC(),
	}
}

// UpdateDevice replaces the state snapshot for one device.
func (s *StateStore) UpdateDevice(ds DeviceState) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.devices[ds.ID] = cloneDeviceState(ds)
	s.updated = time.Now().UTC()
}

// Snapshot returns a deep copy of the current state safe for concurrent JSON encoding.
func (s *StateStore) Snapshot() Snapshot {
	s.mu.RLock()
	defer s.mu.RUnlock()

	out := make(map[string]DeviceState, len(s.devices))
	for id, ds := range s.devices {
		out[id] = cloneDeviceState(ds)
	}
	return Snapshot{
		UpdatedAt: s.updated,
		Devices:   out,
	}
}

// SeedMock populates realistic sample metrics for local development without live hardware.
func (s *StateStore) SeedMock() {
	s.mu.Lock()
	defer s.mu.Unlock()

	now := time.Now().UTC()
	for id, ds := range s.devices {
		ds.Up = true
		ds.LatencyMs = 1.4
		ds.LastChecked = now
		ds.Error = ""
		if id == "switch-2960" {
			ds.LatencyMs = 2.8
		} else if id == "ar1220" {
			ds.LatencyMs = 1.9
		}
		i := uint64(1)
		for portName, ps := range ds.Ports {
			ps.AdminUp = true
			ps.OperUp = true
			ps.SpeedMbps = 1000
			if id == "switch-2960" {
				ps.SpeedMbps = 100
				ps.VlanID = 10
			}
			ps.InBps = 1_250_000 * i
			ps.OutBps = 850_000 * i
			ds.Ports[portName] = ps
			i++
		}
		s.devices[id] = ds
	}
	s.updated = now
}

func cloneDeviceState(in DeviceState) DeviceState {
	out := in
	if in.Ports != nil {
		out.Ports = make(map[string]PortStatus, len(in.Ports))
		for k, v := range in.Ports {
			out.Ports[k] = v
		}
	}
	return out
}
