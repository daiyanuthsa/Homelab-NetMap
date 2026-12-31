package config

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadExampleTopologyAndSanitize(t *testing.T) {
	t.Setenv("AR1220_SNMP_COMMUNITY", "super-secret-ar")
	t.Setenv("CISCO_SNMP_COMMUNITY", "super-secret-cisco")

	path := filepath.Join("..", "..", "config", "topology.example.yaml")
	topo, err := LoadTopology(path)
	if err != nil {
		t.Fatalf("LoadTopology failed: %v", err)
	}

	if topo.PollIntervalSeconds != 5 {
		t.Fatalf("expected poll_interval_seconds=5, got %d", topo.PollIntervalSeconds)
	}
	if len(topo.Devices) < 3 {
		t.Fatalf("expected at least 3 devices, got %d", len(topo.Devices))
	}

	ar, ok := topo.FindDevice("ar1220")
	if !ok {
		t.Fatal("expected device ar1220")
	}
	if ar.SNMPCommunity != "super-secret-ar" {
		t.Fatalf("expected env expanded community, got %q", ar.SNMPCommunity)
	}

	if _, ok := topo.FindPort("switch-2960", "Fa0/1"); !ok {
		t.Fatal("expected port Fa0/1 on switch-2960")
	}
	if _, ok := topo.FindPort("switch-2960", "Fa0/1; reload"); ok {
		t.Fatal("unexpected invalid port match")
	}

	raw, err := json.Marshal(topo.Sanitized())
	if err != nil {
		t.Fatalf("marshal sanitized topology: %v", err)
	}
	if strings.Contains(string(raw), "super-secret") {
		t.Fatalf("sanitized JSON leaked secret: %s", string(raw))
	}
}

func TestValidateRejectsUnknownLinkDevice(t *testing.T) {
	topo := &Topology{
		Devices: []Device{{ID: "r1", Host: "192.168.1.1"}},
		Links: []Link{
			{
				ID:   "bad",
				From: LinkEndpoint{Device: "r1", Port: "GE0"},
				To:   LinkEndpoint{Device: "missing", Port: "Fa0/1"},
			},
		},
	}
	if err := topo.Validate(); err == nil {
		t.Fatal("expected validation error for unknown target device")
	}
}
