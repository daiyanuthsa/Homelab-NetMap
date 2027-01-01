package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"homelab-netmap/internal/drivers"
	"homelab-netmap/internal/store"
)

type portStateRequest struct {
	Up *bool `json:"up"`
}

type portVlanRequest struct {
	VlanID *int `json:"vlan_id"`
}

func (s *Server) handleSetPortState(w http.ResponseWriter, r *http.Request) {
	deviceID := r.PathValue("id")
	portName := r.PathValue("port")

	if _, ok := s.topo.FindPort(deviceID, portName); !ok {
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"error": fmt.Sprintf("unknown device or port not in whitelist: %s %s", deviceID, portName),
		})
		return
	}

	var req portStateRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&req); err != nil || req.Up == nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": `invalid body: expected {"up": true|false}`})
		return
	}

	payloadJSON := fmt.Sprintf(`{"up":%t}`, *req.Up)
	var err error
	if s.mockMode {
		s.updateMockPort(deviceID, portName, func(ps *store.PortStatus) {
			ps.AdminUp = *req.Up
			ps.OperUp = *req.Up
			if !*req.Up {
				ps.InBps = 0
				ps.OutBps = 0
			}
		})
	} else {
		err = s.drivers.Execute(r.Context(), deviceID, func(ctx context.Context, d drivers.NetworkDriver) error {
			return d.SetPortState(ctx, portName, *req.Up)
		})
	}

	s.recordAudit(actorFromRequest(r), deviceID, "set_port_state", portName, payloadJSON, err)
	if err != nil {
		writeDriverError(w, err)
		return
	}

	if s.onRefresh != nil {
		s.onRefresh()
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"status":    "ok",
		"device_id": deviceID,
		"port":      portName,
		"up":        *req.Up,
	})
}

func (s *Server) handleSetPortVlan(w http.ResponseWriter, r *http.Request) {
	deviceID := r.PathValue("id")
	portName := r.PathValue("port")

	if _, ok := s.topo.FindPort(deviceID, portName); !ok {
		writeJSON(w, http.StatusBadRequest, map[string]string{
			"error": fmt.Sprintf("unknown device or port not in whitelist: %s %s", deviceID, portName),
		})
		return
	}

	var req portVlanRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&req); err != nil || req.VlanID == nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": `invalid body: expected {"vlan_id": 1..4094}`})
		return
	}
	vlanID := *req.VlanID
	if vlanID < 1 || vlanID > 4094 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "vlan_id must be between 1 and 4094"})
		return
	}

	payloadJSON := fmt.Sprintf(`{"vlan_id":%d}`, vlanID)
	var err error
	if s.mockMode {
		s.updateMockPort(deviceID, portName, func(ps *store.PortStatus) {
			ps.VlanID = vlanID
		})
	} else {
		err = s.drivers.Execute(r.Context(), deviceID, func(ctx context.Context, d drivers.NetworkDriver) error {
			return d.SetAccessVlan(ctx, portName, vlanID)
		})
	}

	s.recordAudit(actorFromRequest(r), deviceID, "set_access_vlan", portName, payloadJSON, err)
	if err != nil {
		writeDriverError(w, err)
		return
	}

	if s.onRefresh != nil {
		s.onRefresh()
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"status":    "ok",
		"device_id": deviceID,
		"port":      portName,
		"vlan_id":   vlanID,
	})
}

func (s *Server) handleSaveConfig(w http.ResponseWriter, r *http.Request) {
	deviceID := r.PathValue("id")
	if _, ok := s.topo.FindDevice(deviceID); !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "unknown device"})
		return
	}

	var err error
	if !s.mockMode {
		err = s.drivers.Execute(r.Context(), deviceID, func(ctx context.Context, d drivers.NetworkDriver) error {
			return d.SaveConfig(ctx)
		})
	}

	s.recordAudit(actorFromRequest(r), deviceID, "save_config", deviceID, "", err)
	if err != nil {
		writeDriverError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"status":    "ok",
		"device_id": deviceID,
	})
}

func (s *Server) handleGetConfig(w http.ResponseWriter, r *http.Request) {
	deviceID := r.PathValue("id")
	if _, ok := s.topo.FindDevice(deviceID); !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "unknown device"})
		return
	}

	var cfg string
	var err error
	if s.mockMode {
		cfg = fmt.Sprintf("! Mock running-config for %s\nhostname %s\nend\n", deviceID, deviceID)
	} else {
		err = s.drivers.Execute(r.Context(), deviceID, func(ctx context.Context, d drivers.NetworkDriver) error {
			var innerErr error
			cfg, innerErr = d.GetRunningConfig(ctx)
			return innerErr
		})
	}

	s.recordAudit(actorFromRequest(r), deviceID, "get_running_config", deviceID, "", err)
	if err != nil {
		writeDriverError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"device_id": deviceID,
		"config":    cfg,
	})
}

func (s *Server) handleGetLogs(w http.ResponseWriter, _ *http.Request) {
	if s.audit == nil {
		writeJSON(w, http.StatusOK, map[string]any{"logs": []store.AuditEntry{}})
		return
	}
	logs, err := s.audit.ListRecent(50)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"logs": logs})
}

func (s *Server) recordAudit(actor, deviceID, action, target, payload string, actionErr error) {
	if s.audit == nil {
		return
	}
	status := "ok"
	errMsg := ""
	if actionErr != nil {
		status = "error"
		errMsg = actionErr.Error()
	}
	_ = s.audit.Insert(store.AuditEntry{
		Timestamp:    time.Now().UTC(),
		Actor:        actor,
		DeviceID:     deviceID,
		Action:       action,
		Target:       target,
		Payload:      payload,
		Status:       status,
		ErrorMessage: errMsg,
	})
}

func (s *Server) updateMockPort(deviceID, portName string, fn func(*store.PortStatus)) {
	snap := s.state.Snapshot()
	ds, ok := snap.Devices[deviceID]
	if !ok {
		return
	}
	ps := ds.Ports[portName]
	ps.Name = portName
	fn(&ps)
	if ds.Ports == nil {
		ds.Ports = make(map[string]store.PortStatus)
	}
	ds.Ports[portName] = ps
	ds.LastChecked = time.Now().UTC()
	s.state.UpdateDevice(ds)
}

func writeDriverError(w http.ResponseWriter, err error) {
	if errors.Is(err, drivers.ErrDriverNotConfigured) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
}
