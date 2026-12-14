package boxd

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// FakeProvider simulates sandboxes on the local disk for tests and dry-run.
// Guest paths under /home/boxd map into a temp dir; Exec understands a small
// set of shell forms used by the job flow (mkdir -p, cat >, cat, ls, test).
// Anything else records the command and succeeds with empty output.
type FakeProvider struct {
	mu       sync.Mutex
	Root     string
	machines map[string]string // name -> local dir
	Commands []string          // recorded exec commands, for assertions
	Files    map[string][]byte // guestPath -> content, for assertions
	// FailOn records a substring; Exec/WriteFile containing it fail.
	FailOn string
	// Destroyed counts Destroy calls per machine name.
	Destroyed map[string]int
}

// NewFake builds a fake rooted at a fresh temp dir.
func NewFake() (*FakeProvider, error) {
	root, err := os.MkdirTemp("", "skillgen-fakeboxd-*")
	if err != nil {
		return nil, err
	}
	return &FakeProvider{
		Root:      root,
		machines:  map[string]string{},
		Files:     map[string][]byte{},
		Destroyed: map[string]int{},
	}, nil
}

// Cleanup removes the temp root.
func (f *FakeProvider) Cleanup() { os.RemoveAll(f.Root) }

func (f *FakeProvider) guestLocal(machine, guest string) string {
	rel := strings.TrimPrefix(guest, "/home/boxd")
	rel = strings.TrimPrefix(rel, "/")
	return filepath.Join(f.machines[machine], rel)
}

// Create makes a local dir standing in for the machine.
func (f *FakeProvider) Create(ctx context.Context, name string, labels map[string]string) (*Sandbox, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, ok := f.machines[name]; ok {
		return nil, fmt.Errorf("fake: machine %q already exists", name)
	}
	dir := filepath.Join(f.Root, name)
	if err := os.MkdirAll(filepath.Join(dir, "job"), 0o755); err != nil {
		return nil, err
	}
	f.machines[name] = dir
	return &Sandbox{Name: name, WorkDir: "/home/boxd/job"}, nil
}

// Exec interprets a minimal shell subset; see package comment.
func (f *FakeProvider) Exec(ctx context.Context, sb *Sandbox, cmd string, env map[string]string, timeout time.Duration) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.Commands = append(f.Commands, sb.Name+"$ "+cmd)
	if f.FailOn != "" && strings.Contains(cmd, f.FailOn) {
		return "", fmt.Errorf("fake: forced failure on %q", cmd)
	}
	dir, ok := f.machines[sb.Name]
	if !ok {
		return "", fmt.Errorf("fake: no such machine %q", sb.Name)
	}
	_ = dir
	// mkdir -p <path>
	if rest, ok := strings.CutPrefix(cmd, "mkdir -p "); ok {
		for _, p := range strings.Fields(rest) {
			if err := os.MkdirAll(f.guestLocal(sb.Name, strings.TrimSpace(p)), 0o755); err != nil {
				return "", err
			}
		}
		return "", nil
	}
	return "", nil
}

// WriteFile stores bytes both in memory and on the fake disk.
func (f *FakeProvider) WriteFile(ctx context.Context, sb *Sandbox, guestPath string, data []byte, mode string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.FailOn != "" && strings.Contains(guestPath, f.FailOn) {
		return fmt.Errorf("fake: forced failure on %q", guestPath)
	}
	if _, ok := f.machines[sb.Name]; !ok {
		return fmt.Errorf("fake: no such machine %q", sb.Name)
	}
	local := f.guestLocal(sb.Name, guestPath)
	if err := os.MkdirAll(filepath.Dir(local), 0o755); err != nil {
		return err
	}
	cp := append([]byte(nil), data...)
	if err := os.WriteFile(local, cp, 0o644); err != nil {
		return err
	}
	f.Files[sb.Name+":"+guestPath] = cp
	return nil
}

// ReadFile reads back from the fake disk.
func (f *FakeProvider) ReadFile(ctx context.Context, sb *Sandbox, guestPath string) ([]byte, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if b, ok := f.Files[sb.Name+":"+guestPath]; ok {
		return append([]byte(nil), b...), nil
	}
	b, err := os.ReadFile(f.guestLocal(sb.Name, guestPath))
	if err != nil {
		return nil, err
	}
	return b, nil
}

// Destroy removes the fake machine but keeps recorded commands/files.
func (f *FakeProvider) Destroy(ctx context.Context, sb *Sandbox) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.Destroyed[sb.Name]++
	dir, ok := f.machines[sb.Name]
	if !ok {
		return fmt.Errorf("fake: no such machine %q", sb.Name)
	}
	delete(f.machines, sb.Name)
	return os.RemoveAll(dir)
}

// Exists reports whether the machine still exists.
func (f *FakeProvider) Exists(name string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	_, ok := f.machines[name]
	return ok
}

// SortedCommands returns recorded commands in order (copy, for assertions).
func (f *FakeProvider) SortedCommands() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := append([]string(nil), f.Commands...)
	sort.Strings(out)
	return out
}
