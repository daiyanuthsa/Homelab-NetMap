package poller

import (
	"context"
	"encoding/json"
	"log"
	"math/rand"
	"sync"
	"time"

	"homelab-netmap/internal/config"
	"homelab-netmap/internal/store"
)

// SSEHub broadcasts serialized JSON snapshots to connected SSE clients.
type SSEHub struct {
	mu      sync.RWMutex
	clients map[chan []byte]struct{}
}

// NewSSEHub creates a new broadcaster hub.
func NewSSEHub() *SSEHub {
	return &SSEHub{
		clients: make(map[chan []byte]struct{}),
	}
}

// Subscribe registers a new client channel and returns an unsubscribe cleanup func.
func (h *SSEHub) Subscribe() (<-chan []byte, func()) {
	ch := make(chan []byte, 4)
	h.mu.Lock()
	h.clients[ch] = struct{}{}
	h.mu.Unlock()

	var once sync.Once
	unsubscribe := func() {
		once.Do(func() {
			h.mu.Lock()
			if _, exists := h.clients[ch]; exists {
				delete(h.clients, ch)
				close(ch)
			}
			h.mu.Unlock()
		})
	}
	return ch, unsubscribe
}

// Broadcast sends payload to all subscribers without blocking slow clients.
func (h *SSEHub) Broadcast(payload []byte) {
	h.mu.RLock()
	defer h.mu.RUnlock()

	for ch := range h.clients {
		select {
		case ch <- payload:
		default:
			// Drop stale frame for slow consumer to protect poller loop.
		}
	}
}

// Poller runs decoupled SNMPv2c/ICMP polling and publishes snapshots to SSEHub.
type Poller struct {
	topo      *config.Topology
	state     *store.StateStore
	hub       *SSEHub
	snmp      *SNMPPoller
	mockMode  bool
	triggerCh chan struct{}
}

// NewPoller constructs a Poller.
func NewPoller(topo *config.Topology, state *store.StateStore, hub *SSEHub, mockMode bool) *Poller {
	return &Poller{
		topo:      topo,
		state:     state,
		hub:       hub,
		snmp:      NewSNMPPoller(),
		mockMode:  mockMode,
		triggerCh: make(chan struct{}, 1),
	}
}

// TriggerRefresh requests an immediate out-of-band poll cycle (e.g., after a write action).
func (p *Poller) TriggerRefresh() {
	select {
	case p.triggerCh <- struct{}{}:
	default:
	}
}

// Start runs the background polling loop until ctx is canceled.
func (p *Poller) Start(ctx context.Context) {
	interval := time.Duration(p.topo.PollIntervalSeconds) * time.Second
	if interval <= 0 {
		interval = 5 * time.Second
	}

	p.pollOnce(ctx)

	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			p.pollOnce(ctx)
		case <-p.triggerCh:
			p.pollOnce(ctx)
		}
	}
}

func (p *Poller) pollOnce(ctx context.Context) {
	if p.mockMode {
		p.tickMock()
		p.broadcastSnapshot()
		return
	}

	var wg sync.WaitGroup
	for _, dev := range p.topo.Devices {
		dev := dev
		wg.Add(1)
		go func() {
			defer wg.Done()
			var ds store.DeviceState
			if dev.SNMPCommunity != "" {
				ds = p.snmp.PollDevice(dev)
			} else {
				ds = PollICMP(ctx, dev)
			}
			p.state.UpdateDevice(ds)
		}()
	}
	wg.Wait()
	p.broadcastSnapshot()
}

func (p *Poller) tickMock() {
	snap := p.state.Snapshot()
	now := time.Now().UTC()
	for _, ds := range snap.Devices {
		ds.Up = true
		ds.LastChecked = now
		ds.LatencyMs = float64(int((1.0+rand.Float64()*3.0)*100)) / 100.0
		for name, ps := range ds.Ports {
			ps.AdminUp = true
			ps.OperUp = true
			deltaIn := uint64(rand.Intn(800_000))
			deltaOut := uint64(rand.Intn(500_000))
			ps.InBps = 500_000 + deltaIn
			ps.OutBps = 300_000 + deltaOut
			ds.Ports[name] = ps
		}
		p.state.UpdateDevice(ds)
	}
}

func (p *Poller) broadcastSnapshot() {
	payload, err := json.Marshal(p.state.Snapshot())
	if err != nil {
		log.Printf("poller: marshal snapshot error: %v", err)
		return
	}
	p.hub.Broadcast(payload)
}
