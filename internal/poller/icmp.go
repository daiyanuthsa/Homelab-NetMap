package poller

import (
	"context"
	"fmt"
	"os/exec"
	"regexp"
	"runtime"
	"strconv"
	"time"

	"homelab-netmap/internal/config"
	"homelab-netmap/internal/store"
)

var (
	reLinuxPing   = regexp.MustCompile(`time[=<]\s*([\d.]+)\s*ms`)
	reWindowsPing = regexp.MustCompile(`(?i)time[=<]\s*([\d.]+)\s*ms`)
)

// PollICMP checks device reachability using the OS ping command (no CAP_NET_RAW needed).
func PollICMP(ctx context.Context, dev config.Device) store.DeviceState {
	now := time.Now().UTC()
	state := store.DeviceState{
		ID:          dev.ID,
		LastChecked: now,
	}

	probeCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()

	var cmd *exec.Cmd
	if runtime.GOOS == "windows" {
		cmd = exec.CommandContext(probeCtx, "ping", "-n", "1", "-w", "1500", dev.Host)
	} else {
		cmd = exec.CommandContext(probeCtx, "ping", "-c", "1", "-W", "2", dev.Host)
	}

	start := time.Now()
	out, err := cmd.CombinedOutput()
	if err != nil {
		state.Error = fmt.Sprintf("ping failed: %v", err)
		return state
	}

	state.Up = true
	if rtt, ok := parsePingLatencyMs(string(out)); ok {
		state.LatencyMs = rtt
	} else {
		state.LatencyMs = roundMs(time.Since(start))
	}
	return state
}

func parsePingLatencyMs(output string) (float64, bool) {
	m := reWindowsPing.FindStringSubmatch(output)
	if len(m) < 2 {
		m = reLinuxPing.FindStringSubmatch(output)
	}
	if len(m) < 2 {
		return 0, false
	}
	v, err := strconv.ParseFloat(m[1], 64)
	if err != nil {
		return 0, false
	}
	return v, true
}
