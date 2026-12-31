package poller

import (
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/gosnmp/gosnmp"

	"homelab-netmap/internal/config"
	"homelab-netmap/internal/store"
)

const (
	oidIfSpeed     = "1.3.6.1.2.1.2.2.1.5"
	oidIfAdminStat = "1.3.6.1.2.1.2.2.1.7"
	oidIfOperStat  = "1.3.6.1.2.1.2.2.1.8"
	oidIfInOctets  = "1.3.6.1.2.1.2.2.1.10"
	oidIfOutOctets = "1.3.6.1.2.1.2.2.1.16"
	maxUint32      = uint64(1<<32 - 1)
)

type counterKey struct {
	deviceID string
	ifIndex  int
}

type counterSample struct {
	inOctets  uint64
	outOctets uint64
	at        time.Time
}

// SNMPPoller polls SNMPv2c devices and computes per-port bps deltas.
type SNMPPoller struct {
	mu      sync.Mutex
	prev    map[counterKey]counterSample
	timeout time.Duration
	retries int
}

// NewSNMPPoller creates a new SNMPv2c poller with conservative timeouts for legacy gear.
func NewSNMPPoller() *SNMPPoller {
	return &SNMPPoller{
		prev:    make(map[counterKey]counterSample),
		timeout: 2 * time.Second,
		retries: 1,
	}
}

// PollDevice queries all configured ports on a device via SNMPv2c.
func (p *SNMPPoller) PollDevice(dev config.Device) store.DeviceState {
	now := time.Now().UTC()
	state := store.DeviceState{
		ID:          dev.ID,
		LastChecked: now,
		Ports:       make(map[string]store.PortStatus, len(dev.Ports)),
	}
	for _, port := range dev.Ports {
		state.Ports[port.Name] = store.PortStatus{Name: port.Name}
	}

	if strings.TrimSpace(dev.SNMPCommunity) == "" {
		state.Error = "missing snmp_community"
		return state
	}

	client := &gosnmp.GoSNMP{
		Target:    dev.Host,
		Port:      161,
		Community: dev.SNMPCommunity,
		Version:   gosnmp.Version2c,
		Timeout:   p.timeout,
		Retries:   p.retries,
	}

	start := time.Now()
	if err := client.Connect(); err != nil {
		state.Error = fmt.Sprintf("snmp connect: %v", err)
		return state
	}
	defer func() { _ = client.Conn.Close() }()

	if len(dev.Ports) == 0 {
		// Minimal liveness check using sysUpTime.0 when no ports are configured.
		if _, err := client.Get([]string{"1.3.6.1.2.1.1.3.0"}); err != nil {
			state.Error = fmt.Sprintf("snmp get sysUpTime: %v", err)
			return state
		}
		state.Up = true
		state.LatencyMs = roundMs(time.Since(start))
		return state
	}

	var firstErr error
	anySuccess := false

	for _, port := range dev.Ports {
		if port.IfIndex <= 0 {
			continue
		}
		oids := []string{
			fmt.Sprintf("%s.%d", oidIfAdminStat, port.IfIndex),
			fmt.Sprintf("%s.%d", oidIfOperStat, port.IfIndex),
			fmt.Sprintf("%s.%d", oidIfSpeed, port.IfIndex),
			fmt.Sprintf("%s.%d", oidIfInOctets, port.IfIndex),
			fmt.Sprintf("%s.%d", oidIfOutOctets, port.IfIndex),
		}

		res, err := client.Get(oids)
		if err != nil {
			if firstErr == nil {
				firstErr = fmt.Errorf("port %s: %w", port.Name, err)
			}
			continue
		}
		anySuccess = true

		ps := store.PortStatus{Name: port.Name}
		var inOct, outOct uint64
		for _, v := range res.Variables {
			val := gosnmp.ToBigInt(v.Value).Uint64()
			name := strings.TrimPrefix(v.Name, ".")
			switch {
			case strings.HasPrefix(name, oidIfAdminStat+"."):
				ps.AdminUp = val == 1
			case strings.HasPrefix(name, oidIfOperStat+"."):
				ps.OperUp = val == 1
			case strings.HasPrefix(name, oidIfSpeed+"."):
				ps.SpeedMbps = val / 1_000_000
			case strings.HasPrefix(name, oidIfInOctets+"."):
				inOct = val
			case strings.HasPrefix(name, oidIfOutOctets+"."):
				outOct = val
			}
		}

		ps.InBps, ps.OutBps = p.updateAndComputeBps(dev.ID, port.IfIndex, inOct, outOct, now)
		state.Ports[port.Name] = ps
	}

	state.Up = anySuccess
	if anySuccess {
		state.LatencyMs = roundMs(time.Since(start))
	}
	if firstErr != nil {
		state.Error = firstErr.Error()
	}
	return state
}

func (p *SNMPPoller) updateAndComputeBps(deviceID string, ifIndex int, inOct, outOct uint64, now time.Time) (uint64, uint64) {
	p.mu.Lock()
	defer p.mu.Unlock()

	key := counterKey{deviceID: deviceID, ifIndex: ifIndex}
	prev, ok := p.prev[key]
	p.prev[key] = counterSample{
		inOctets:  inOct,
		outOctets: outOct,
		at:        now,
	}
	if !ok {
		return 0, 0
	}
	return computeBps(prev.inOctets, inOct, prev.at, now), computeBps(prev.outOctets, outOct, prev.at, now)
}

func computeBps(prev, curr uint64, prevTime, currTime time.Time) uint64 {
	dt := currTime.Sub(prevTime).Seconds()
	if dt <= 0 {
		return 0
	}
	var delta uint64
	if curr >= prev {
		delta = curr - prev
	} else {
		// Handle 32-bit IF-MIB counter wrap-around.
		delta = (maxUint32 - prev) + curr + 1
	}
	return uint64(float64(delta*8) / dt)
}

func roundMs(d time.Duration) float64 {
	ms := float64(d.Microseconds()) / 1000.0
	return float64(int(ms*100+0.5)) / 100.0
}
