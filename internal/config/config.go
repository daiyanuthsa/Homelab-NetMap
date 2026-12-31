package config

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

// EnvConfig holds runtime settings loaded from environment variables.
type EnvConfig struct {
	Port         string
	TopologyPath string
	SQLitePath   string
	MockMode     bool
}

// Position holds static SVG coordinates for a device node.
type Position struct {
	X int `yaml:"x" json:"x"`
	Y int `yaml:"y" json:"y"`
}

// Port defines a monitored/controlled interface on a device.
type Port struct {
	Name    string `yaml:"name" json:"name"`
	Label   string `yaml:"label" json:"label,omitempty"`
	IfIndex int    `yaml:"if_index" json:"if_index,omitempty"`
}

// Device defines a node in topology.yaml.
// Secret fields carry json:"-" so they are never serialized to clients.
type Device struct {
	ID            string   `yaml:"id" json:"id"`
	Name          string   `yaml:"name" json:"name"`
	Type          string   `yaml:"type" json:"type"`
	Driver        string   `yaml:"driver,omitempty" json:"driver,omitempty"`
	Host          string   `yaml:"host" json:"host"`
	SNMPCommunity string   `yaml:"snmp_community,omitempty" json:"-"`
	Position      Position `yaml:"position" json:"position"`
	Ports         []Port   `yaml:"ports,omitempty" json:"ports,omitempty"`
}

// LinkEndpoint references a device port in a topology link.
type LinkEndpoint struct {
	Device string `yaml:"device" json:"device"`
	Port   string `yaml:"port" json:"port"`
}

// Link connects two device ports on the topology map.
type Link struct {
	ID    string       `yaml:"id" json:"id"`
	From  LinkEndpoint `yaml:"from" json:"from"`
	To    LinkEndpoint `yaml:"to" json:"to"`
	Color string       `yaml:"color,omitempty" json:"color,omitempty"`
}

// Topology represents the full parsed topology.yaml configuration.
type Topology struct {
	PollIntervalSeconds int      `yaml:"poll_interval_seconds" json:"poll_interval_seconds"`
	Devices             []Device `yaml:"devices" json:"devices"`
	Links               []Link   `yaml:"links" json:"links"`
}

// PublicDevice is the sanitized device schema safe to expose to the frontend.
type PublicDevice struct {
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	Type     string   `json:"type"`
	Driver   string   `json:"driver,omitempty"`
	Host     string   `json:"host"`
	Position Position `json:"position"`
	Ports    []Port   `json:"ports,omitempty"`
}

// PublicTopology is the sanitized topology schema safe to expose to the frontend.
type PublicTopology struct {
	PollIntervalSeconds int            `json:"poll_interval_seconds"`
	Devices             []PublicDevice `json:"devices"`
	Links               []Link         `json:"links"`
}

// LoadDotEnv loads KEY=VALUE pairs from a .env file into process env
// without overriding variables already present in the environment.
// A missing file is ignored.
func LoadDotEnv(path string) error {
	f, err := os.Open(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return fmt.Errorf("open env file %q: %w", path, err)
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	lineNum := 0
	for scanner.Scan() {
		lineNum++
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, val, ok := strings.Cut(line, "=")
		if !ok {
			return fmt.Errorf("invalid env line %d in %q", lineNum, path)
		}
		key = strings.TrimSpace(key)
		val = strings.TrimSpace(val)
		val = strings.Trim(val, `"'`)
		if key == "" {
			return fmt.Errorf("empty env key on line %d in %q", lineNum, path)
		}
		if _, exists := os.LookupEnv(key); !exists {
			if err := os.Setenv(key, val); err != nil {
				return fmt.Errorf("set env %q: %w", key, err)
			}
		}
	}
	if err := scanner.Err(); err != nil {
		return fmt.Errorf("read env file %q: %w", path, err)
	}
	return nil
}

// LoadEnvConfig reads server runtime configuration from environment variables.
func LoadEnvConfig() EnvConfig {
	port := envOrDefault("PORT", "8080")
	topoPath := envOrDefault("TOPOLOGY_PATH", filepath.Join("config", "topology.yaml"))
	sqlitePath := envOrDefault("SQLITE_PATH", filepath.Join("data", "audit.db"))
	mockMode, _ := strconv.ParseBool(strings.TrimSpace(os.Getenv("MOCK_MODE")))

	return EnvConfig{
		Port:         port,
		TopologyPath: topoPath,
		SQLitePath:   sqlitePath,
		MockMode:     mockMode,
	}
}

// LoadTopology parses, expands environment placeholders for secrets, and validates topology.yaml.
func LoadTopology(path string) (*Topology, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read topology %q: %w", path, err)
	}

	var topo Topology
	if err := yaml.Unmarshal(data, &topo); err != nil {
		return nil, fmt.Errorf("parse topology %q: %w", path, err)
	}

	if topo.PollIntervalSeconds <= 0 {
		topo.PollIntervalSeconds = 5
	}

	for i := range topo.Devices {
		topo.Devices[i].SNMPCommunity = os.ExpandEnv(topo.Devices[i].SNMPCommunity)
	}

	if err := topo.Validate(); err != nil {
		return nil, fmt.Errorf("validate topology %q: %w", path, err)
	}

	return &topo, nil
}

// Validate checks device/port uniqueness and link references.
func (t *Topology) Validate() error {
	if len(t.Devices) == 0 {
		return errors.New("at least one device is required")
	}

	deviceIDs := make(map[string]struct{}, len(t.Devices))
	for _, d := range t.Devices {
		if strings.TrimSpace(d.ID) == "" {
			return errors.New("device id must not be empty")
		}
		if _, dup := deviceIDs[d.ID]; dup {
			return fmt.Errorf("duplicate device id %q", d.ID)
		}
		if strings.TrimSpace(d.Host) == "" {
			return fmt.Errorf("device %q host must not be empty", d.ID)
		}
		deviceIDs[d.ID] = struct{}{}

		portNames := make(map[string]struct{}, len(d.Ports))
		for _, p := range d.Ports {
			if strings.TrimSpace(p.Name) == "" {
				return fmt.Errorf("device %q has empty port name", d.ID)
			}
			if _, dup := portNames[p.Name]; dup {
				return fmt.Errorf("device %q has duplicate port %q", d.ID, p.Name)
			}
			portNames[p.Name] = struct{}{}
		}
	}

	linkIDs := make(map[string]struct{}, len(t.Links))
	for _, l := range t.Links {
		if strings.TrimSpace(l.ID) == "" {
			return errors.New("link id must not be empty")
		}
		if _, dup := linkIDs[l.ID]; dup {
			return fmt.Errorf("duplicate link id %q", l.ID)
		}
		if _, ok := deviceIDs[l.From.Device]; !ok {
			return fmt.Errorf("link %q references unknown source device %q", l.ID, l.From.Device)
		}
		if _, ok := deviceIDs[l.To.Device]; !ok {
			return fmt.Errorf("link %q references unknown target device %q", l.ID, l.To.Device)
		}
		linkIDs[l.ID] = struct{}{}
	}

	return nil
}

// Sanitized returns a copy of the topology without secrets for API responses.
func (t *Topology) Sanitized() PublicTopology {
	devices := make([]PublicDevice, len(t.Devices))
	for i, d := range t.Devices {
		ports := make([]Port, len(d.Ports))
		copy(ports, d.Ports)
		devices[i] = PublicDevice{
			ID:       d.ID,
			Name:     d.Name,
			Type:     d.Type,
			Driver:   d.Driver,
			Host:     d.Host,
			Position: d.Position,
			Ports:    ports,
		}
	}

	links := make([]Link, len(t.Links))
	copy(links, t.Links)

	return PublicTopology{
		PollIntervalSeconds: t.PollIntervalSeconds,
		Devices:             devices,
		Links:               links,
	}
}

// FindDevice returns the configured device matching id.
func (t *Topology) FindDevice(id string) (*Device, bool) {
	for i := range t.Devices {
		if t.Devices[i].ID == id {
			return &t.Devices[i], true
		}
	}
	return nil, false
}

// FindPort verifies whether portName exists in deviceID's configured whitelist.
func (t *Topology) FindPort(deviceID, portName string) (*Port, bool) {
	dev, ok := t.FindDevice(deviceID)
	if !ok {
		return nil, false
	}
	for i := range dev.Ports {
		if dev.Ports[i].Name == portName {
			return &dev.Ports[i], true
		}
	}
	return nil, false
}

func envOrDefault(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}
