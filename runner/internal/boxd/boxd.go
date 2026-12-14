// Package boxd provisions one sandbox machine per job over the boxd CLI.
// The Provider interface is implemented by the live CLI driver here and by
// the in-memory FakeProvider in fake.go (tests, dry-run).
package boxd

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path"
	"sort"
	"strings"
	"time"
)

// GuestWorkDir is the job directory inside every sandbox.
const GuestWorkDir = "/home/boxd/job"

// Sandbox is a live provisioned machine.
type Sandbox struct {
	Name    string
	ID      string
	URL     string
	WorkDir string
}

// Provider creates, drives, and destroys sandboxes.
type Provider interface {
	Create(ctx context.Context, name string, labels map[string]string) (*Sandbox, error)
	Exec(ctx context.Context, sb *Sandbox, cmd string, env map[string]string, timeout time.Duration) (string, error)
	WriteFile(ctx context.Context, sb *Sandbox, guestPath string, data []byte, mode string) error
	ReadFile(ctx context.Context, sb *Sandbox, guestPath string) ([]byte, error)
	Destroy(ctx context.Context, sb *Sandbox) error
}

var (
	_ Provider = (*CLI)(nil)
	_ Provider = (*FakeProvider)(nil)
)

// Options configures the CLI driver. Sizes follow boxd's fixed menu
// (1 vCPU/4G, 2/8G, 4/16G, 8/32G); DeleteAfter is the safety-net timer
// ("2h", "30m") that deletes the machine even if the runner dies first.
type Options struct {
	Binary      string
	Org         string
	Region      string
	DeleteAfter string
	VCPU        int
	Memory      string
	ExtraEnv    map[string]string
	// CreateTimeout bounds the wait for status=running after machine new.
	CreateTimeout time.Duration
}

// CLI drives real sandboxes through the boxd binary. Auth flows through the
// environment (BOXD_TOKEN), exactly as the CLI documents.
type CLI struct {
	opts Options
}

// NewCLI builds the live driver, filling defaults for unset options.
func NewCLI(opts Options) *CLI {
	if opts.Binary == "" {
		opts.Binary = "boxd"
	}
	if opts.DeleteAfter == "" {
		opts.DeleteAfter = "2h"
	}
	if opts.CreateTimeout <= 0 {
		opts.CreateTimeout = 90 * time.Second
	}
	return &CLI{opts: opts}
}

// scopeArgs appends the org/region scoping flags when configured.
func (c *CLI) scopeArgs(args []string) []string {
	if c.opts.Org != "" {
		args = append(args, "--org", c.opts.Org)
	}
	if c.opts.Region != "" {
		args = append(args, "--region", c.opts.Region)
	}
	return args
}

// run invokes the boxd CLI. Stdin is wired only for cp uploads.
func (c *CLI) run(ctx context.Context, stdin []byte, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, c.opts.Binary, args...)
	if stdin != nil {
		cmd.Stdin = bytes.NewReader(stdin)
	}
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	cmd.Env = os.Environ()
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = strings.TrimSpace(stdout.String())
		}
		if msg == "" {
			msg = err.Error()
		}
		return "", fmt.Errorf("boxd %s: %s", strings.Join(args, " "), msg)
	}
	return stdout.String(), nil
}

func sanitizeLabel(s string) string {
	s = strings.ToLower(s)
	s = strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-' || r == '_' || r == '.' || r == '/' {
			return r
		}
		return '-'
	}, s)
	s = strings.Trim(s, "-./_")
	if len(s) > 200 {
		s = s[:200]
	}
	if s == "" {
		s = "unknown"
	}
	return s
}

// Create provisions one machine, waits for it to boot, and prepares the job
// directory. Every machine gets the delete-after safety net plus labels.
func (c *CLI) Create(ctx context.Context, name string, labels map[string]string) (*Sandbox, error) {
	args := []string{"machine", "new", name}
	if c.opts.VCPU > 0 {
		args = append(args, "--vcpu", fmt.Sprint(c.opts.VCPU))
	}
	if c.opts.Memory != "" {
		args = append(args, "--memory", c.opts.Memory)
	}
	args = append(args, "--delete-after", c.opts.DeleteAfter)
	keys := make([]string, 0, len(labels))
	for k := range labels {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		args = append(args, "--label", sanitizeLabel(k)+"="+sanitizeLabel(labels[k]))
	}
	args = c.scopeArgs(args)
	args = append(args, "--json")
	out, err := c.run(ctx, nil, args...)
	if err != nil {
		return nil, err
	}
	var created struct {
		Name string `json:"name"`
		ID   string `json:"id"`
		URL  string `json:"url"`
	}
	if err := json.Unmarshal([]byte(out), &created); err != nil {
		return nil, fmt.Errorf("boxd machine new: decode: %w", err)
	}
	if created.Name == "" {
		created.Name = name
	}
	sb := &Sandbox{Name: created.Name, ID: created.ID, URL: created.URL, WorkDir: GuestWorkDir}
	if err := c.waitRunning(ctx, sb.Name); err != nil {
		return nil, err
	}
	if _, err := c.Exec(ctx, sb, "mkdir -p "+GuestWorkDir, nil, time.Minute); err != nil {
		_ = c.Destroy(context.Background(), sb)
		return nil, fmt.Errorf("boxd: prepare workdir: %w", err)
	}
	return sb, nil
}

func (c *CLI) waitRunning(ctx context.Context, name string) error {
	deadline := time.Now().Add(c.opts.CreateTimeout)
	for {
		out, err := c.run(ctx, nil, c.scopeArgs([]string{"machine", "get", name, "--json"})...)
		if err != nil {
			return err
		}
		var got struct {
			Status string `json:"status"`
		}
		if json.Unmarshal([]byte(out), &got) == nil && got.Status == "running" {
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("boxd: machine %s not running after %s (last status %q)", name, c.opts.CreateTimeout, got.Status)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(2 * time.Second):
		}
	}
}

// Exec runs one shell command in the sandbox. Per-call env merges over the
// configured ExtraEnv. A non-zero remote exit is an error carrying the
// remote output.
func (c *CLI) Exec(ctx context.Context, sb *Sandbox, cmd string, env map[string]string, timeout time.Duration) (string, error) {
	merged := map[string]string{}
	for k, v := range c.opts.ExtraEnv {
		merged[k] = v
	}
	for k, v := range env {
		merged[k] = v
	}
	secs := int(timeout.Seconds())
	if secs <= 0 {
		secs = 300
	}
	args := []string{"machine", "exec", sb.Name}
	keys := make([]string, 0, len(merged))
	for k := range merged {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		args = append(args, "-e", k+"="+merged[k])
	}
	args = append(args, "--timeout", fmt.Sprint(secs))
	args = c.scopeArgs(args)
	args = append(args, "--json", "--", cmd)
	out, err := c.run(ctx, nil, args...)
	if err != nil {
		return "", err
	}
	var res struct {
		Output   string `json:"output"`
		ExitCode int    `json:"exit_code"`
	}
	if err := json.Unmarshal([]byte(out), &res); err != nil {
		// Non-JSON success output (older CLI): treat stdout as the output.
		return out, nil
	}
	if res.ExitCode != 0 {
		return "", fmt.Errorf("boxd exec %q on %s: exit %d: %s", cmd, sb.Name, res.ExitCode, truncate(res.Output, 2000))
	}
	return res.Output, nil
}

func guestAbs(guestPath string) string {
	if path.IsAbs(guestPath) {
		return path.Clean(guestPath)
	}
	return path.Join(GuestWorkDir, guestPath)
}

// WriteFile uploads bytes to an absolute guest path (stdin upload, so no
// size cap beyond the machine's disk). Mode is an optional octal mode.
func (c *CLI) WriteFile(ctx context.Context, sb *Sandbox, guestPath string, data []byte, mode string) error {
	args := []string{"machine", "cp", "-",
		sb.Name + ":" + guestAbs(guestPath)}
	if mode != "" {
		args = append(args, "--mode", mode)
	}
	args = c.scopeArgs(args)
	_, err := c.run(ctx, data, args...)
	return err
}

// ReadFile downloads one guest file to memory.
func (c *CLI) ReadFile(ctx context.Context, sb *Sandbox, guestPath string) ([]byte, error) {
	out, err := c.run(ctx, nil, c.scopeArgs([]string{
		"machine", "cp", sb.Name + ":" + guestAbs(guestPath), "-",
	})...)
	if err != nil {
		return nil, err
	}
	return []byte(out), nil
}

// Destroy deletes the machine. A machine that is already gone counts as
// destroyed.
func (c *CLI) Destroy(ctx context.Context, sb *Sandbox) error {
	_, err := c.run(ctx, nil, c.scopeArgs([]string{"machine", "remove", sb.Name, "--confirm"})...)
	if err != nil {
		msg := strings.ToLower(err.Error())
		if strings.Contains(msg, "not found") || strings.Contains(msg, "no such") || strings.Contains(msg, "does not exist") {
			return nil
		}
		return err
	}
	return nil
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…(truncated)"
}
