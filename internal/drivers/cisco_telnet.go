package drivers

import (
	"bytes"
	"context"
	"fmt"
	"net"
	"strings"
	"time"
)

const (
	telnetIAC  = 255
	telnetDONT = 254
	telnetDO   = 253
	telnetWONT = 252
	telnetWILL = 251
	telnetSB   = 250
	telnetSE   = 240
)

// CiscoTelnetConfig holds credentials and target address for Cisco Catalyst 2960.
type CiscoTelnetConfig struct {
	Host           string
	Port           int
	Username       string
	Password       string
	EnablePassword string
}

// CiscoTelnetDriver implements NetworkDriver using a minimal pure-Go Telnet state machine.
// Only one session per switch is allowed (enforced by Manager's per-device mutex).
type CiscoTelnetDriver struct {
	cfg CiscoTelnetConfig
}

// NewCiscoTelnetDriver creates a driver for Cisco Catalyst 2960.
func NewCiscoTelnetDriver(cfg CiscoTelnetConfig) *CiscoTelnetDriver {
	if cfg.Port <= 0 {
		cfg.Port = 23
	}
	return &CiscoTelnetDriver{cfg: cfg}
}

func (d *CiscoTelnetDriver) runCommands(ctx context.Context, cmds []string) (string, error) {
	timeout := DefaultCommandTimeout
	if deadline, ok := ctx.Deadline(); ok {
		if rem := time.Until(deadline); rem > 0 && rem < timeout {
			timeout = rem
		}
	}

	addr := fmt.Sprintf("%s:%d", d.cfg.Host, d.cfg.Port)
	var dialer net.Dialer
	conn, err := dialer.DialContext(ctx, "tcp", addr)
	if err != nil {
		return "", fmt.Errorf("cisco telnet dial %s: %w", addr, err)
	}
	defer func() { _ = conn.Close() }()

	if err := conn.SetDeadline(time.Now().Add(timeout)); err != nil {
		return "", err
	}

	// Authenticate (handles both password-only and username+password VTY configs).
	prompt, err := readTelnetUntil(conn, []string{"username:", "login:", "password:", ">", "#"})
	if err != nil {
		return "", fmt.Errorf("cisco initial prompt: %w", err)
	}
	lower := strings.ToLower(prompt)
	if strings.Contains(lower, "username:") || strings.Contains(lower, "login:") {
		if _, err := fmt.Fprintf(conn, "%s\r\n", d.cfg.Username); err != nil {
			return "", err
		}
		prompt, err = readTelnetUntil(conn, []string{"password:", ">", "#"})
		if err != nil {
			return "", fmt.Errorf("cisco password prompt: %w", err)
		}
		lower = strings.ToLower(prompt)
	}
	if strings.Contains(lower, "password:") {
		if _, err := fmt.Fprintf(conn, "%s\r\n", d.cfg.Password); err != nil {
			return "", err
		}
		prompt, err = readTelnetUntil(conn, []string{">", "#"})
		if err != nil {
			return "", fmt.Errorf("cisco login failed: %w", err)
		}
	}

	// Enter privileged EXEC mode if needed.
	if strings.HasSuffix(strings.TrimSpace(prompt), ">") {
		if _, err := fmt.Fprint(conn, "enable\r\n"); err != nil {
			return "", err
		}
		enPrompt, err := readTelnetUntil(conn, []string{"password:", "#"})
		if err != nil {
			return "", fmt.Errorf("cisco enable prompt: %w", err)
		}
		if strings.Contains(strings.ToLower(enPrompt), "password:") {
			pw := d.cfg.EnablePassword
			if pw == "" {
				pw = d.cfg.Password
			}
			if _, err := fmt.Fprintf(conn, "%s\r\n", pw); err != nil {
				return "", err
			}
			if _, err := readTelnetUntil(conn, []string{"#"}); err != nil {
				return "", fmt.Errorf("cisco enable auth failed: %w", err)
			}
		}
	}

	var combined strings.Builder
	allCmds := append([]string{"terminal length 0"}, cmds...)
	for _, cmd := range allCmds {
		if _, err := fmt.Fprintf(conn, "%s\r\n", cmd); err != nil {
			return combined.String(), fmt.Errorf("cisco send %q: %w", cmd, err)
		}
		out, err := readTelnetUntil(conn, []string{"#"})
		combined.WriteString(out)
		if err != nil {
			return combined.String(), fmt.Errorf("cisco wait %q: %w", cmd, err)
		}
	}

	_, _ = fmt.Fprint(conn, "exit\r\n")
	return combined.String(), nil
}

func (d *CiscoTelnetDriver) SetPortState(ctx context.Context, port string, up bool) error {
	action := "shutdown"
	if up {
		action = "no shutdown"
	}
	_, err := d.runCommands(ctx, []string{
		"configure terminal",
		"interface " + port,
		action,
		"end",
	})
	return err
}

func (d *CiscoTelnetDriver) SetAccessVlan(ctx context.Context, port string, vlanID int) error {
	_, err := d.runCommands(ctx, []string{
		"configure terminal",
		"interface " + port,
		"switchport mode access",
		fmt.Sprintf("switchport access vlan %d", vlanID),
		"end",
	})
	return err
}

func (d *CiscoTelnetDriver) SaveConfig(ctx context.Context) error {
	_, err := d.runCommands(ctx, []string{"write memory"})
	return err
}

func (d *CiscoTelnetDriver) GetRunningConfig(ctx context.Context) (string, error) {
	return d.runCommands(ctx, []string{"show running-config"})
}

func readTelnetUntil(conn net.Conn, prompts []string) (string, error) {
	var clean bytes.Buffer
	raw := make([]byte, 1024)

	for {
		n, err := conn.Read(raw)
		if n > 0 {
			data, reply := stripTelnetIAC(raw[:n])
			if len(reply) > 0 {
				_, _ = conn.Write(reply)
			}
			clean.Write(data)
			text := clean.String()
			trimmed := strings.ToLower(strings.TrimSpace(text))
			for _, p := range prompts {
				if strings.HasSuffix(trimmed, p) {
					return text, nil
				}
			}
		}
		if err != nil {
			return clean.String(), err
		}
	}
}

// stripTelnetIAC removes Telnet IAC control sequences and politely refuses option negotiations.
func stripTelnetIAC(in []byte) (data []byte, reply []byte) {
	data = make([]byte, 0, len(in))
	for i := 0; i < len(in); i++ {
		if in[i] != telnetIAC {
			data = append(data, in[i])
			continue
		}
		if i+1 >= len(in) {
			break
		}
		cmd := in[i+1]
		switch cmd {
		case telnetIAC:
			data = append(data, telnetIAC)
			i++
		case telnetDO, telnetDONT:
			if i+2 < len(in) {
				opt := in[i+2]
				if cmd == telnetDO {
					reply = append(reply, telnetIAC, telnetWONT, opt)
				}
				i += 2
			}
		case telnetWILL, telnetWONT:
			if i+2 < len(in) {
				opt := in[i+2]
				if cmd == telnetWILL {
					reply = append(reply, telnetIAC, telnetDONT, opt)
				}
				i += 2
			}
		case telnetSB:
			// Skip subnegotiation until IAC SE.
			i += 2
			for i+1 < len(in) {
				if in[i] == telnetIAC && in[i+1] == telnetSE {
					i++
					break
				}
				i++
			}
		default:
			i++
		}
	}
	return data, reply
}
