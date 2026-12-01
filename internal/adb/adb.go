package adb

import (
	"AndroidSafeLocal/internal/platform"
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"sort"
	"strings"
	"sync"
)

// Client wraps the adb executable commands in a thread-safe, context-aware manner.
type Client struct {
	Path   string
	mu     sync.RWMutex
	serial string
}

// NewClient creates a new ADB client, verifying adb is in PATH.
func NewClient() (*Client, error) {
	path, err := exec.LookPath("adb")
	if err != nil {
		return nil, fmt.Errorf("adb not found in PATH: %w", err)
	}
	return &Client{Path: path}, nil
}

// SetSerial sets the active target device serial safely across goroutines.
func (c *Client) SetSerial(serial string) {
	c.mu.Lock()
	c.serial = serial
	c.mu.Unlock()
}

// Serial returns the currently selected target device serial.
func (c *Client) Serial() string {
	c.mu.RLock()
	s := c.serial
	c.mu.RUnlock()
	return s
}

// Device represents a connected Android device.
type Device struct {
	Serial string
	State  string
	Model  string
}

// runRaw executes an adb command without prepending -s <serial>.
// Used for server-wide commands such as "devices" and "kill-server".
func (c *Client) runRaw(ctx context.Context, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, c.Path, args...)
	platform.HideWindow(cmd)
	var out bytes.Buffer
	var stderr bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &stderr

	err := cmd.Run()
	if err != nil {
		return strings.TrimSpace(out.String()), fmt.Errorf("adb command failed: %w. Stderr: %s", err, strings.TrimSpace(stderr.String()))
	}
	return strings.TrimSpace(out.String()), nil
}

// RunCommandContext executes a device-targeted adb command with context cancellation.
// If Serial is set, -s <Serial> is prepended.
func (c *Client) RunCommandContext(ctx context.Context, args ...string) (string, error) {
	final := args
	if serial := c.Serial(); serial != "" {
		final = make([]string, 0, len(args)+2)
		final = append(final, "-s", serial)
		final = append(final, args...)
	}
	return c.runRaw(ctx, final...)
}

// RunCommand executes a device-targeted adb command with context.Background().
func (c *Client) RunCommand(args ...string) (string, error) {
	return c.RunCommandContext(context.Background(), args...)
}

// PullContext copies a remote file from the device to a local path.
func (c *Client) PullContext(ctx context.Context, remotePath, localPath string) error {
	_, err := c.RunCommandContext(ctx, "pull", remotePath, localPath)
	return err
}

// PushContext copies a local file or directory to the device.
func (c *Client) PushContext(ctx context.Context, localPath, remotePath string) error {
	_, err := c.RunCommandContext(ctx, "push", localPath, remotePath)
	return err
}

// Push copies a local file or directory to the device.
func (c *Client) Push(localPath, remotePath string) error {
	return c.PushContext(context.Background(), localPath, remotePath)
}

// MkdirAllContext ensures all given remote directories exist on the device
// by batching `mkdir -p` calls.
func (c *Client) MkdirAllContext(ctx context.Context, remoteDirs []string) error {
	if len(remoteDirs) == 0 {
		return nil
	}
	seen := make(map[string]bool, len(remoteDirs))
	unique := make([]string, 0, len(remoteDirs))
	for _, d := range remoteDirs {
		d = strings.TrimSpace(d)
		if d == "" || d == "/" || d == "." || seen[d] {
			continue
		}
		seen[d] = true
		unique = append(unique, d)
	}
	if len(unique) == 0 {
		return nil
	}
	sort.Strings(unique)

	const batchSize = 40
	for i := 0; i < len(unique); i += batchSize {
		end := i + batchSize
		if end > len(unique) {
			end = len(unique)
		}
		quoted := make([]string, 0, end-i)
		for _, dir := range unique[i:end] {
			quoted = append(quoted, ShellQuote(dir))
		}
		shellCmd := "mkdir -p " + strings.Join(quoted, " ")
		if _, err := c.RunCommandContext(ctx, "shell", shellCmd); err != nil {
			return fmt.Errorf("failed to create remote directories: %w", err)
		}
	}
	return nil
}

// RemoteHashContext computes a file checksum on the Android device, trying
// sha256sum first and falling back to md5sum. Returns algorithm ("sha256" or "md5"),
// lowercase hex digest, and error if neither tool is available or fails.
func (c *Client) RemoteHashContext(ctx context.Context, remotePath string) (string, string, error) {
	q := ShellQuote(remotePath)
	if out, err := c.RunCommandContext(ctx, "shell", "sha256sum "+q); err == nil {
		if h := parseHashToken(out, 64); h != "" {
			return "sha256", h, nil
		}
	}
	if out, err := c.RunCommandContext(ctx, "shell", "md5sum "+q); err == nil {
		if h := parseHashToken(out, 32); h != "" {
			return "md5", h, nil
		}
	}
	return "", "", fmt.Errorf("remote hash unavailable for %s", remotePath)
}

func parseHashToken(out string, expectedLen int) string {
	fields := strings.Fields(strings.TrimSpace(out))
	if len(fields) == 0 {
		return ""
	}
	tok := strings.ToLower(fields[0])
	if len(tok) != expectedLen {
		return ""
	}
	for _, r := range tok {
		if !((r >= '0' && r <= '9') || (r >= 'a' && r <= 'f')) {
			return ""
		}
	}
	return tok
}

// KillServerContext stops the ADB server daemon.
func (c *Client) KillServerContext(ctx context.Context) error {
	_, err := c.runRaw(ctx, "kill-server")
	return err
}

// KillServer stops the ADB server daemon to clean up lingering processes.
func (c *Client) KillServer() error {
	return c.KillServerContext(context.Background())
}

// DevicesContext lists connected devices (including unauthorized/offline states).
func (c *Client) DevicesContext(ctx context.Context) ([]Device, error) {
	out, err := c.runRaw(ctx, "devices", "-l")
	if err != nil {
		return nil, err
	}
	return parseDevicesOutput(out), nil
}

// Devices lists connected devices.
func (c *Client) Devices() ([]Device, error) {
	return c.DevicesContext(context.Background())
}

// parseDevicesOutput parses the output of `adb devices -l`.
func parseDevicesOutput(out string) []Device {
	var devices []Device
	lines := strings.Split(out, "\n")
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "List of devices attached") || strings.HasPrefix(trimmed, "*") {
			continue
		}
		parts := strings.Fields(trimmed)
		if len(parts) < 2 {
			continue
		}
		d := Device{
			Serial: parts[0],
			State:  parts[1],
		}
		for _, p := range parts[2:] {
			if strings.HasPrefix(p, "model:") {
				d.Model = strings.TrimPrefix(p, "model:")
			}
		}
		devices = append(devices, d)
	}
	return devices
}

// ShellQuote safely single-quotes a string for POSIX / Android sh execution.
func ShellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}
