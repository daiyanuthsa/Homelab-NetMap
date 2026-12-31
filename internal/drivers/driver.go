package drivers

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"
)

const DefaultCommandTimeout = 15 * time.Second

var ErrDriverNotConfigured = errors.New("device driver not configured")

// NetworkDriver defines vendor-agnostic control operations for network hardware.
type NetworkDriver interface {
	SetPortState(ctx context.Context, port string, up bool) error
	SetAccessVlan(ctx context.Context, port string, vlanID int) error
	SaveConfig(ctx context.Context) error
	GetRunningConfig(ctx context.Context) (string, error)
}

type managedDevice struct {
	mu     sync.Mutex
	driver NetworkDriver
}

// Manager holds registered drivers and enforces a strict single-worker mutex
// queue per device ID with a 15-second timeout.
type Manager struct {
	mu      sync.RWMutex
	devices map[string]*managedDevice
	timeout time.Duration
}

// NewManager creates a driver registry with the default 15s command timeout.
func NewManager(timeout time.Duration) *Manager {
	if timeout <= 0 {
		timeout = DefaultCommandTimeout
	}
	return &Manager{
		devices: make(map[string]*managedDevice),
		timeout: timeout,
	}
}

// Register binds a NetworkDriver to a device ID.
func (m *Manager) Register(deviceID string, driver NetworkDriver) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.devices[deviceID] = &managedDevice{driver: driver}
}

// HasDriver reports whether deviceID has a registered control driver.
func (m *Manager) HasDriver(deviceID string) bool {
	m.mu.RLock()
	defer m.mu.RUnlock()
	_, ok := m.devices[deviceID]
	return ok
}

// Execute acquires the per-device mutex so only one CLI session runs at a time
// on that device (critical for Cisco Catalyst 2960 & Huawei AR1220V).
func (m *Manager) Execute(ctx context.Context, deviceID string, fn func(context.Context, NetworkDriver) error) error {
	m.mu.RLock()
	md, ok := m.devices[deviceID]
	m.mu.RUnlock()
	if !ok || md.driver == nil {
		return fmt.Errorf("%w: %s", ErrDriverNotConfigured, deviceID)
	}

	cmdCtx, cancel := context.WithTimeout(ctx, m.timeout)
	defer cancel()

	// Lock acquisition respects context cancellation/timeout.
	acquired := make(chan struct{})
	go func() {
		md.mu.Lock()
		close(acquired)
	}()

	select {
	case <-acquired:
		defer md.mu.Unlock()
	case <-cmdCtx.Done():
		// If lock is eventually acquired after timeout, release it immediately.
		go func() {
			<-acquired
			md.mu.Unlock()
		}()
		return fmt.Errorf("device %s busy/timeout waiting for CLI lock: %w", deviceID, cmdCtx.Err())
	}

	return fn(cmdCtx, md.driver)
}
