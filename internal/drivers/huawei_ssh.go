package drivers

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// HuaweiSSHConfig holds credentials and target address for Huawei AR1220V (V200R003).
type HuaweiSSHConfig struct {
	Host     string
	Port     int
	Username string
	Password string
}

// HuaweiSSHDriver implements NetworkDriver for Huawei AR1220V (V200R003).
// Prefers PuTTY `plink` when installed because both golang.org/x/crypto/ssh and
// OpenSSH 9.5 reject V200R003's malformed SSH_MSG_USERAUTH_BANNER packet (missing
// RFC 4252 Language field). Falls back to system OpenSSH otherwise.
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

func (d *HuaweiSSHDriver) runCommands(ctx context.Context, cmds []string) (string, error) {
	if d.cfg.Username == "" || d.cfg.Password == "" {
		return "", errors.New("huawei ssh credentials not configured in .env")
	}

	if plinkBin, err := exec.LookPath("plink"); err == nil {
		return d.runWithPlink(ctx, plinkBin, cmds)
	}
	return d.runWithOpenSSH(ctx, cmds)
}

func (d *HuaweiSSHDriver) runWithPlink(ctx context.Context, plinkBin string, cmds []string) (string, error) {
	pwFile, err := os.CreateTemp("", "netmap-pw-*")
	if err != nil {
		return "", fmt.Errorf("create temp password file: %w", err)
	}
	pwPath := pwFile.Name()
	defer func() { _ = os.Remove(pwPath) }()

	if _, err := pwFile.WriteString(d.cfg.Password + "\n"); err != nil {
		_ = pwFile.Close()
		return "", err
	}
	if err := pwFile.Close(); err != nil {
		return "", err
	}
	_ = os.Chmod(pwPath, 0o600)

	args := []string{
		"-ssh",
		"-batch",
		"-no-antispoof",
		"-P", strconv.Itoa(d.cfg.Port),
		"-l", d.cfg.Username,
		"-pwfile", pwPath,
		d.cfg.Host,
	}

	cmd := exec.CommandContext(ctx, plinkBin, args...)

	stdin, err := cmd.StdinPipe()
	if err != nil {
		return "", fmt.Errorf("huawei plink stdin pipe: %w", err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return "", fmt.Errorf("huawei plink stdout pipe: %w", err)
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr

	if err := cmd.Start(); err != nil {
		return "", fmt.Errorf("huawei plink start: %w", err)
	}

	var combined strings.Builder
	// Wait for initial VRP prompt (e.g. "<Huawei>") before sending any command.
	initial, readErr := readPlinkUntilPrompt(ctx, stdout, stdin)
	combined.WriteString(initial)
	if readErr != nil && !errors.Is(readErr, io.EOF) {
		_ = stdin.Close()
		_ = cmd.Wait()
		return combined.String(), fmt.Errorf("huawei plink initial prompt: %w", readErr)
	}

	for _, c := range cmds {
		if _, err := io.WriteString(stdin, c+"\n"); err != nil {
			_ = stdin.Close()
			_ = cmd.Wait()
			return combined.String(), fmt.Errorf("huawei plink send %q: %w", c, err)
		}
		out, readErr := readPlinkUntilPrompt(ctx, stdout, stdin)
		combined.WriteString(out)
		if readErr != nil && !errors.Is(readErr, io.EOF) {
			_ = stdin.Close()
			_ = cmd.Wait()
			return combined.String(), fmt.Errorf("huawei plink wait %q: %w", c, readErr)
		}
	}

	_, _ = io.WriteString(stdin, "quit\n")
	_ = stdin.Close()

	// Drain remaining output before Wait so stdout pipe never blocks plink.
	if tail, err := io.ReadAll(stdout); err == nil && len(tail) > 0 {
		combined.Write(tail)
	}

	waitErr := cmd.Wait()
	out := combined.String()
	errText := strings.TrimSpace(stderr.String())
	if waitErr != nil {
		if strings.Contains(strings.ToLower(errText), "not cached") {
			return out, fmt.Errorf("huawei plink host key not cached for %s:%d — run 'plink -ssh -P %d %s@%s' once and press 'y' to trust it",
				d.cfg.Host, d.cfg.Port, d.cfg.Port, d.cfg.Username, d.cfg.Host)
		}
		detail := errText
		if detail == "" {
			detail = strings.TrimSpace(out)
		}
		if detail != "" {
			return out, fmt.Errorf("huawei plink %s:%d: %v (%s)", d.cfg.Host, d.cfg.Port, waitErr, detail)
		}
		return out, fmt.Errorf("huawei plink %s:%d: %w", d.cfg.Host, d.cfg.Port, waitErr)
	}
	return out, nil
}

func readPlinkUntilPrompt(ctx context.Context, r io.Reader, w io.Writer) (string, error) {
	var buf bytes.Buffer
	tmp := make([]byte, 2048)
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
					cleaned := strings.ReplaceAll(text, "---- More ----", "")
					buf.Reset()
					buf.WriteString(cleaned)
					_, _ = io.WriteString(w, " ")
					continue
				}
				trimmed := strings.TrimSpace(text)
				upper := strings.ToUpper(trimmed)
				if strings.Contains(upper, "[Y/N]") {
					return text, nil
				}
				if strings.HasSuffix(trimmed, ">") || strings.HasSuffix(trimmed, "]") {
					return text, nil
				}
			}
			if res.err != nil {
				return buf.String(), res.err
			}
		}
	}
}

func (d *HuaweiSSHDriver) runWithOpenSSH(ctx context.Context, cmds []string) (string, error) {
	sshBin, err := exec.LookPath("ssh")
	if err != nil {
		return "", fmt.Errorf("neither plink nor openssh client found in PATH: %w", err)
	}

	askpassPath, err := createAskpassScript()
	if err != nil {
		return "", fmt.Errorf("create askpass helper: %w", err)
	}
	defer func() { _ = os.Remove(askpassPath) }()

	nullHosts := "/dev/null"
	if runtime.GOOS == "windows" {
		nullHosts = "NUL"
	}

	connectTimeout := 10
	if deadline, ok := ctx.Deadline(); ok {
		if secs := int(time.Until(deadline).Seconds()); secs > 0 && secs < connectTimeout {
			connectTimeout = secs
		}
	}

	args := []string{
		"-tt",
		"-o", "StrictHostKeyChecking=no",
		"-o", "UserKnownHostsFile=" + nullHosts,
		"-o", fmt.Sprintf("ConnectTimeout=%d", connectTimeout),
		"-o", "KexAlgorithms=+diffie-hellman-group1-sha1,diffie-hellman-group14-sha1",
		"-o", "HostKeyAlgorithms=+ssh-rsa",
		"-o", "PubkeyAcceptedAlgorithms=+ssh-rsa",
		"-o", "Ciphers=+aes128-cbc,3des-cbc",
		"-o", "MACs=+hmac-sha1,hmac-md5",
		"-o", "PreferredAuthentications=password,keyboard-interactive",
		"-o", "NumberOfPasswordPrompts=1",
		"-p", strconv.Itoa(d.cfg.Port),
		fmt.Sprintf("%s@%s", d.cfg.Username, d.cfg.Host),
	}

	cmd := exec.CommandContext(ctx, sshBin, args...)
	cmd.Env = append(os.Environ(),
		"SSH_ASKPASS="+askpassPath,
		"SSH_ASKPASS_REQUIRE=force",
		"DISPLAY=localhost:0",
		"NETMAP_SSH_PW="+d.cfg.Password,
	)

	var stdinBuf strings.Builder
	for _, c := range cmds {
		stdinBuf.WriteString(c)
		stdinBuf.WriteByte('\n')
	}
	stdinBuf.WriteString("quit\n")
	cmd.Stdin = strings.NewReader(stdinBuf.String())

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	err = cmd.Run()
	out := stdout.String()
	errText := strings.TrimSpace(stderr.String())
	if err != nil {
		detail := errText
		if detail == "" {
			detail = strings.TrimSpace(out)
		}
		if detail != "" {
			return out, fmt.Errorf("huawei openssh %s:%d: %v (%s)", d.cfg.Host, d.cfg.Port, err, detail)
		}
		return out, fmt.Errorf("huawei openssh %s:%d: %w", d.cfg.Host, d.cfg.Port, err)
	}
	return out, nil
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

func createAskpassScript() (string, error) {
	if runtime.GOOS == "windows" {
		f, err := os.CreateTemp("", "netmap-askpass-*.bat")
		if err != nil {
			return "", err
		}
		_, writeErr := f.WriteString("@echo off\r\necho %NETMAP_SSH_PW%\r\n")
		closeErr := f.Close()
		if writeErr != nil {
			_ = os.Remove(f.Name())
			return "", writeErr
		}
		if closeErr != nil {
			_ = os.Remove(f.Name())
			return "", closeErr
		}
		return f.Name(), nil
	}

	f, err := os.CreateTemp("", "netmap-askpass-*.sh")
	if err != nil {
		return "", err
	}
	_, writeErr := f.WriteString("#!/bin/sh\nprintf '%s\\n' \"$NETMAP_SSH_PW\"\n")
	closeErr := f.Close()
	if writeErr != nil {
		_ = os.Remove(f.Name())
		return "", writeErr
	}
	if closeErr != nil {
		_ = os.Remove(f.Name())
		return "", closeErr
	}
	if err := os.Chmod(f.Name(), 0o700); err != nil {
		_ = os.Remove(f.Name())
		return "", err
	}
	return f.Name(), nil
}
