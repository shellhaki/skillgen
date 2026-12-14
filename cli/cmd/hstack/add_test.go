package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/shellhaki/skillgen/cli/internal/agents"
)

func testEnv(t *testing.T) (agents.Env, string) {
	t.Helper()
	home := t.TempDir()
	return agents.Env{
		Home:      home,
		CodexHome: filepath.Join(home, ".codex"),
		XDGConfig: filepath.Join(home, ".config"),
	}, home
}

func TestAddProjectLocal(t *testing.T) {
	env, _ := testEnv(t)
	cwd := t.TempDir()
	if err := os.MkdirAll(filepath.Join(cwd, ".cursor"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("DELIVERY_BASE_URL", "https://skills.example.com")
	t.Setenv("REGISTRY_BASE_URL", "")

	var stdout, stderr bytes.Buffer
	if err := runAddWithEnv(&stdout, &stderr, cwd, env, []string{"meta/react"}); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(cwd, ".cursor", "skills", "meta-react", "SKILL.md")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	body := string(raw)
	if !strings.Contains(body, "name: meta-react") {
		t.Errorf("stub lacks name:\n%s", body)
	}
	if !strings.Contains(body, "https://skills.example.com/s/meta/react/latest/SKILL.md") {
		t.Errorf("stub lacks root URL:\n%s", body)
	}
	if !strings.Contains(body, "https://skills.example.com/s/meta/react/latest/manifest.json") {
		t.Errorf("stub lacks manifest URL:\n%s", body)
	}
	if !strings.Contains(stdout.String(), path) {
		t.Errorf("stdout = %q", stdout.String())
	}

	// Re-running refreshes in place (idempotent).
	var stdout2 bytes.Buffer
	if err := runAddWithEnv(&stdout2, &stderr, cwd, env, []string{"meta/react"}); err != nil {
		t.Fatal(err)
	}
	raw2, _ := os.ReadFile(path)
	if string(raw2) != body {
		t.Error("re-run changed the stub")
	}
}

func TestAddGlobalWithAgentOverride(t *testing.T) {
	env, home := testEnv(t)
	cwd := t.TempDir()
	t.Setenv("DELIVERY_BASE_URL", "https://skills.example.com")
	t.Setenv("REGISTRY_BASE_URL", "")

	var stdout, stderr bytes.Buffer
	if err := runAddWithEnv(&stdout, &stderr, cwd, env, []string{"meta/react", "-g", "--agent", "claude"}); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(home, ".claude", "skills", "meta-react", "SKILL.md")
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("global stub missing: %v", err)
	}
	if !strings.Contains(stdout.String(), "global") {
		t.Errorf("stdout = %q", stdout.String())
	}
}

func TestAddFallbackAgent(t *testing.T) {
	env, _ := testEnv(t)
	cwd := t.TempDir() // no markers, empty home
	t.Setenv("DELIVERY_BASE_URL", "")
	t.Setenv("REGISTRY_BASE_URL", "")

	var stdout, stderr bytes.Buffer
	if err := runAddWithEnv(&stdout, &stderr, cwd, env, []string{"acme/widgets"}); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(cwd, ".agents", "skills", "acme-widgets", "SKILL.md")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "http://127.0.0.1:18714/s/acme/widgets/latest/SKILL.md") {
		t.Errorf("stub lacks default delivery URL:\n%s", raw)
	}
}

func TestAddRejectsBadInput(t *testing.T) {
	env, _ := testEnv(t)
	cwd := t.TempDir()
	var stdout, stderr bytes.Buffer
	if err := runAddWithEnv(&stdout, &stderr, cwd, env, []string{"nope"}); err == nil {
		t.Error("want error for bad tag")
	}
	if err := runAddWithEnv(&stdout, &stderr, cwd, env, []string{"--agent", "clippy", "a/b"}); err == nil {
		t.Error("want error for unknown agent")
	}
	if err := runAddWithEnv(&stdout, &stderr, cwd, env, nil); err == nil {
		t.Error("want error for missing tag")
	}
}
