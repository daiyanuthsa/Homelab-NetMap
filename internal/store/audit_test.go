package store

import (
	"testing"
)

func TestAuditStoreInsertAndListRecent(t *testing.T) {
	as, err := OpenAuditStore(":memory:")
	if err != nil {
		t.Fatalf("OpenAuditStore failed: %v", err)
	}
	defer func() { _ = as.Close() }()

	if err := as.Insert(AuditEntry{
		DeviceID: "switch-2960",
		Action:   "set_port_state",
		Target:   "Fa0/1",
		Payload:  `{"up":false}`,
		Status:   "ok",
	}); err != nil {
		t.Fatalf("Insert 1 failed: %v", err)
	}

	if err := as.Insert(AuditEntry{
		DeviceID: "switch-2960",
		Action:   "set_access_vlan",
		Target:   "Fa0/1",
		Payload:  `{"vlan_id":20}`,
		Status:   "ok",
	}); err != nil {
		t.Fatalf("Insert 2 failed: %v", err)
	}

	logs, err := as.ListRecent(50)
	if err != nil {
		t.Fatalf("ListRecent failed: %v", err)
	}
	if len(logs) != 2 {
		t.Fatalf("expected 2 entries, got %d", len(logs))
	}
	// Newest first
	if logs[0].Action != "set_access_vlan" {
		t.Fatalf("expected newest action set_access_vlan, got %s", logs[0].Action)
	}
}
