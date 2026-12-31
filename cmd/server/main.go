package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"homelab-netmap/internal/api"
	"homelab-netmap/internal/config"
	"homelab-netmap/internal/poller"
	"homelab-netmap/internal/store"
)

func main() {
	if err := config.LoadDotEnv(".env"); err != nil {
		log.Fatalf("load .env: %v", err)
	}

	env := config.LoadEnvConfig()
	topoPath := resolveTopologyPath(env.TopologyPath)

	topo, err := config.LoadTopology(topoPath)
	if err != nil {
		log.Fatalf("load topology: %v", err)
	}

	state := store.NewStateStore(topo)
	if env.MockMode {
		log.Printf("MOCK_MODE enabled: seeding sample device/port metrics")
		state.SeedMock()
	}

	hub := poller.NewSSEHub()
	bgPoller := poller.NewPoller(topo, state, hub, env.MockMode)

	pollCtx, cancelPoll := context.WithCancel(context.Background())
	defer cancelPoll()
	go bgPoller.Start(pollCtx)

	apiSrv := api.NewServer(topo, state, hub, env.MockMode)
	httpSrv := &http.Server{
		Addr:              ":" + env.Port,
		Handler:           apiSrv.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	go func() {
		log.Printf("homelab-netmap listening on http://localhost:%s (topology=%s, devices=%d, mock=%v, poll=%ds)",
			env.Port, topoPath, len(topo.Devices), env.MockMode, topo.PollIntervalSeconds)
		if err := httpSrv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("http server: %v", err)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop

	log.Println("shutting down gracefully...")
	cancelPoll()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := httpSrv.Shutdown(ctx); err != nil {
		log.Printf("graceful shutdown error: %v", err)
	}
}

func resolveTopologyPath(configured string) string {
	if _, err := os.Stat(configured); err == nil {
		return configured
	}
	defaultPath := filepath.Join("config", "topology.yaml")
	examplePath := filepath.Join("config", "topology.example.yaml")
	if configured == defaultPath {
		if _, err := os.Stat(examplePath); err == nil {
			log.Printf("warning: %s not found, falling back to %s", configured, examplePath)
			return examplePath
		}
	}
	return configured
}
