package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"golang.org/x/crypto/bcrypt"

	"homelab-netmap/internal/api"
	"homelab-netmap/internal/config"
	"homelab-netmap/internal/drivers"
	"homelab-netmap/internal/poller"
	"homelab-netmap/internal/store"
	"homelab-netmap/web"
)

func main() {
	hashPw := flag.String("hash-password", "", "generate a bcrypt hash for ADMIN_PASSWORD_HASH and exit")
	flag.Parse()
	if *hashPw != "" {
		hash, err := bcrypt.GenerateFromPassword([]byte(*hashPw), bcrypt.DefaultCost)
		if err != nil {
			log.Fatalf("bcrypt hash: %v", err)
		}
		fmt.Println(string(hash))
		return
	}

	if err := config.LoadDotEnv(".env"); err != nil {
		log.Fatalf("load .env: %v", err)
	}

	env := config.LoadEnvConfig()
	topoPath := resolveTopologyPath(env.TopologyPath)

	topo, err := config.LoadTopology(topoPath)
	if err != nil {
		log.Fatalf("load topology: %v", err)
	}

	auditStore, err := store.OpenAuditStore(env.SQLitePath)
	if err != nil {
		log.Fatalf("open audit store: %v", err)
	}
	defer func() { _ = auditStore.Close() }()

	driverMgr := registerDrivers(topo)

	auth := api.NewAuth(api.AuthConfig{
		Username:     os.Getenv("ADMIN_USERNAME"),
		PasswordHash: os.Getenv("ADMIN_PASSWORD_HASH"),
		Secret:       os.Getenv("SESSION_SECRET"),
	})
	if !auth.Enabled() {
		log.Printf("warning: ADMIN_PASSWORD_HASH not set; control auth disabled (LAN-only mode)")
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

	webFS, err := web.DistFS()
	if err != nil {
		log.Fatalf("load embedded frontend: %v", err)
	}

	apiSrv := api.NewServer(api.ServerDeps{
		Topo:      topo,
		State:     state,
		Hub:       hub,
		Drivers:   driverMgr,
		Audit:     auditStore,
		Auth:      auth,
		WebFS:     webFS,
		OnRefresh: bgPoller.TriggerRefresh,
		MockMode:  env.MockMode,
	})
	httpSrv := &http.Server{
		Addr:              ":" + env.Port,
		Handler:           apiSrv.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
		WriteTimeout:      20 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	go func() {
		log.Printf("homelab-netmap listening on http://localhost:%s (topology=%s, devices=%d, mock=%v, poll=%ds, auth=%v, sqlite=%s)",
			env.Port, topoPath, len(topo.Devices), env.MockMode, topo.PollIntervalSeconds, auth.Enabled(), env.SQLitePath)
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

func registerDrivers(topo *config.Topology) *drivers.Manager {
	mgr := drivers.NewManager(drivers.DefaultCommandTimeout)
	for _, dev := range topo.Devices {
		switch dev.Driver {
		case "huawei_ssh":
			mgr.Register(dev.ID, drivers.NewHuaweiSSHDriver(drivers.HuaweiSSHConfig{
				Host:     dev.Host,
				Port:     22,
				Username: os.Getenv("AR1220_SSH_USER"),
				Password: os.Getenv("AR1220_SSH_PASSWORD"),
			}))
		case "cisco_telnet":
			mgr.Register(dev.ID, drivers.NewCiscoTelnetDriver(drivers.CiscoTelnetConfig{
				Host:           dev.Host,
				Port:           23,
				Username:       os.Getenv("CISCO_TELNET_USER"),
				Password:       os.Getenv("CISCO_TELNET_PASSWORD"),
				EnablePassword: os.Getenv("CISCO_ENABLE_PASSWORD"),
			}))
		}
	}
	return mgr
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
