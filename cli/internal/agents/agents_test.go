package agents

import (
	"os"
	"path/filepath"
	"testing"
)

func testEnv(t *testing.T) (Env, string) {
	t.Helper()
	home := t.TempDir()
	return Env{
		Home:      home,
		CodexHome: filepath.Join(home, ".codex"),
		XDGConfig: filepath.Join(home, ".config"),
	}, home
}

func mkdir(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(path, 0o755); err != nil {
		t.Fatal(err)
	}
}

func TestDetectProjectMarker(t *testing.T) {
	env, _ := testEnv(t)
	root := t.TempDir()
	mkdir(t, filepath.Join(root, ".claude"))
	sub := filepath.Join(root, "apps", "web")
	mkdir(t, sub)
	agent, found := Detect(sub, env)
	if agent.ID != "claude" || found != root {
		t.Errorf("Detect = %s %s", agent.ID, found)
	}
}

func TestDetectNearestLevelWins(t *testing.T) {
	env, _ := testEnv(t)
	root := t.TempDir()
	mkdir(t, filepath.Join(root, ".claude"))
	sub := filepath.Join(root, "sub")
	mkdir(t, filepath.Join(sub, ".cursor"))
	agent, found := Detect(sub, env)
	if agent.ID != "cursor" || found != sub {
		t.Errorf("Detect = %s %s", agent.ID, found)
	}
}

func TestDetectPriorityWithinLevel(t *testing.T) {
	env, _ := testEnv(t)
	root := t.TempDir()
	mkdir(t, filepath.Join(root, ".agents"))
	mkdir(t, filepath.Join(root, ".cursor"))
	agent, _ := Detect(root, env)
	if agent.ID != "cursor" {
		t.Errorf("Detect = %s, want cursor", agent.ID)
	}
}

func TestDetectHomeSignal(t *testing.T) {
	env, home := testEnv(t)
	mkdir(t, filepath.Join(home, ".claude"))
	cwd := t.TempDir()
	agent, found := Detect(cwd, env)
	if agent.ID != "claude" || found != cwd {
		t.Errorf("Detect = %s %s", agent.ID, found)
	}
}

func TestDetectCodexHomeSignal(t *testing.T) {
	env, home := testEnv(t)
	env.CodexHome = filepath.Join(home, "custom-codex")
	mkdir(t, filepath.Join(env.CodexHome, "skills"))
	cwd := t.TempDir()
	agent, _ := Detect(cwd, env)
	if agent.ID != "codex" {
		t.Errorf("Detect = %s, want codex", agent.ID)
	}
}

func TestDetectFallback(t *testing.T) {
	env, _ := testEnv(t)
	cwd := t.TempDir()
	agent, found := Detect(cwd, env)
	if agent.ID != "agents" || found != cwd {
		t.Errorf("Detect = %s %s", agent.ID, found)
	}
}

func TestInstallDir(t *testing.T) {
	env, home := testEnv(t)
	claude, _ := ByID("claude")
	if got := claude.InstallDir(false, "/proj", env, "s"); got != filepath.Join("/proj", ".claude", "skills", "s") {
		t.Errorf("claude project = %s", got)
	}
	if got := claude.InstallDir(true, "/proj", env, "s"); got != filepath.Join(home, ".claude", "skills", "s") {
		t.Errorf("claude global = %s", got)
	}
	codex, _ := ByID("codex")
	if got := codex.InstallDir(true, "/proj", env, "s"); got != filepath.Join(home, ".codex", "skills", "s") {
		t.Errorf("codex global = %s", got)
	}
	opencode, _ := ByID("opencode")
	if got := opencode.InstallDir(true, "/proj", env, "s"); got != filepath.Join(home, ".config", "opencode", "skills", "s") {
		t.Errorf("opencode global = %s", got)
	}
}

func TestByIDRejectsUnknown(t *testing.T) {
	if _, err := ByID("clippy"); err == nil {
		t.Error("want error for unknown agent")
	}
}
