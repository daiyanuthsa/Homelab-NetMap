package drivers

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"strings"
	"time"

	"golang.org/x/crypto/ssh"
)

// HuaweiSSHConfig holds credentials and target address for Huawei AR1220V (V200R003).
type HuaweiSSHConfig struct {
	Host     string
	Port     int
	Username string
	Password string
}

// HuaweiSSHDriver implements NetworkDriver over legacy SSH algorithms required by V200R003.
type HuaweiSSHDriver struct {
	cfg HuaweiSSHConfig
}

// NewHuaweiSSHDriver creates a driver for Huawei AR1220V.
func NewHuaweiSSHDriver(cfg HuaweiSSHConfig) *HuaweiSSHDriver {
	if cfg.Port <= 0 {
		cfg.Port = 22
	}
	return &HuaweiSSHDriver{cfg: cfg}
}

func (d *HuaweiSSHDriver) clientConfig(timeout time.Duration) *ssh.ClientConfig {
	return &ssh.ClientConfig{
		User: d.cfg.Username,
		Auth: []ssh.AuthMethod{
			ssh.Password(d.cfg.Password),
			ssh.KeyboardInteractive(func(_, _ string, questions []string, _ []bool) ([]string, error) {
				answers := make([]string, len(questions))
				for i := range questions {
					answers[i] = d.cfg.Password
				}
				return answers, nil
			}),
		},
		HostKeyCallback: ssh.InsecureIgnoreHostKey(),
		Timeout:         timeout,
		Config: ssh.Config{
			KeyExchanges: []string{
				"diffie-hellman-group1-sha1",
				"diffie-hellman-group14-sha1",
			},
			Ciphers: []string{
				"aes128-cbc",
				"3des-cbc",
				"aes128-ctr",
			},
		},
		HostKeyAlgorithms: []string{
			ssh.KeyAlgoRSA,
		},
	}
}

func (d *HuaweiSSHDriver) dialShell(ctx context.Context) (*ssh.Client, *ssh.Session, io.WriteCloser, io.Reader, error) {
	if d.cfg.Username == "" || d.cfg.Password == "" {
		return nil, nil, nil, nil, errors.New("huawei ssh credentials not configured in .env")
	}

	timeout := DefaultCommandTimeout
	if deadline, ok := ctx.Deadline(); ok {
		if rem := time.Until(deadline); rem > 0 && rem < timeout {
			timeout = rem
		}
	}

	addr := fmt.Sprintf("%s:%d", d.cfg.Host, d.cfg.Port)
	var dialer net.Dialer
	netConn, err := dialer.DialContext(ctx, "tcp", addr)
	if err != nil {
		return nil, nil, nil, nil, fmt.Errorf("huawei dial %s: %w", addr, err)
	}

	sshConn, chans, reqs, err := ssh.NewClientConn(netConn, addr, d.clientConfig(timeout))
	if err != nil {
		_ = netConn.Close()
		return nil, nil, nil, nil, fmt.Errorf("huawei ssh handshake %s: %w", addr, err)
	}
	client := ssh.NewClient(sshConn, chans, reqs)

	session, err := client.NewSession()
	if err != nil {
		_ = client.Close()
		return nil, nil, nil, nil, fmt.Errorf("huawei ssh session: %w", err)
	}

	if err := session.RequestPty("vt100", 40, 200, ssh.TerminalModes{}); err != nil {
		_ = session.Close()
		_ = client.Close()
		return nil, nil, nil, nil, fmt.Errorf("huawei request pty: %w", err)
	}

	stdin, err := session.StdinPipe()
	if err != nil {
		_ = session.Close()
		_ = client.Close()
		return nil, nil, nil, nil, err
	}
	stdout, err := session.StdoutPipe()
	if err != nil {
		_ = session.Close()
		_ = client.Close()
		return nil, nil, nil, nil, err
	}
	if err := session.Shell(); err != nil {
		_ = session.Close()
		_ = client.Close()
		return nil, nil, nil, nil, fmt.Errorf("huawei shell: %w", err)
	}

	return client, session, stdin, stdout, nil
}

func (d *HuaweiSSHDriver) runCommands(ctx context.Context, cmds []string) (string, error) {
	client, session, stdin, stdout, err := d.dialShell(ctx)
	if err != nil {
		return "", err
	}
	defer func() { _ = session.Close() }()
	defer func() { _ = client.Close() }()

	if _, err := readUntilPrompt(ctx, stdout, stdin, []string{">", "]"}); err != nil {
		return "", fmt.Errorf("huawei initial prompt: %w", err)
	}

	var combined strings.Builder
	for _, cmd := range cmds {
		if _, err := io.WriteString(stdin, cmd+"\n"); err != nil {
			return combined.String(), fmt.Errorf("huawei send %q: %w", cmd, err)
		}
		out, err := readUntilPrompt(ctx, stdout, stdin, []string{">", "]"})
		combined.WriteString(out)
		if err != nil {
			return combined.String(), fmt.Errorf("huawei wait %q: %w", cmd, err)
		}
	}
	_, _ = io.WriteString(stdin, "quit\n")
	return combined.String(), nil
}

func (d *HuaweiSSHDriver) SetPortState(ctx context.Context, port string, up bool) error {
	action := "shutdown"
	if up {
		action = "undo shutdown"
	}
	_, err := d.runCommands(ctx, []string{
		"system-view",
		"interface " + port,
		action,
		"quit",
		"quit",
	})
	return err
}

func (d *HuaweiSSHDriver) SetAccessVlan(ctx context.Context, port string, vlanID int) error {
	_, err := d.runCommands(ctx, []string{
		"system-view",
		"interface " + port,
		"port link-type access",
		fmt.Sprintf("port default vlan %d", vlanID),
		"quit",
		"quit",
	})
	return err
}

func (d *HuaweiSSHDriver) SaveConfig(ctx context.Context) error {
	_, err := d.runCommands(ctx, []string{"save", "Y"})
	return err
}

func (d *HuaweiSSHDriver) GetRunningConfig(ctx context.Context) (string, error) {
	return d.runCommands(ctx, []string{
		"screen-length 0 temporary",
		"display current-configuration",
	})
}

func readUntilPrompt(ctx context.Context, r io.Reader, w io.Writer, prompts []string) (string, error) {
	var buf bytes.Buffer
	tmp := make([]byte, 1024)
	type readResult struct {
		n   int
		err error
	}

	for {
		resCh := make(chan readResult, 1)
		go func() {
			n, err := r.Read(tmp)
			resCh <- readResult{n: n, err: err}
		}()

		select {
		case <-ctx.Done():
			return buf.String(), ctx.Err()
		case res := <-resCh:
			if res.n > 0 {
				buf.Write(tmp[:res.n])
				text := buf.String()
				if strings.Contains(text, "---- More ----") {
					_, _ = io.WriteString(w, " ")
					continue
				}
				trimmed := strings.TrimSpace(text)
				if strings.Contains(strings.ToUpper(trimmed), "[Y/N]") {
					return text, nil
				}
				for _, p := range prompts {
					if strings.HasSuffix(trimmed, p) {
						return text, nil
					}
				}
			}
			if res.err != nil {
				if errors.Is(res.err, io.EOF) {
					return buf.String(), nil
				}
				return buf.String(), res.err
			}
		}
	}
}
