package config

import (
	"testing"
	"time"
)

func TestLoadDryRunDefaults(t *testing.T) {
	t.Setenv("RUNNER_DRY_RUN", "true")
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.DryRun {
		t.Fatal("dry-run should default to true")
	}
	if cfg.RegistryBaseURL != "http://127.0.0.1:18714" {
		t.Fatalf("registry base = %q", cfg.RegistryBaseURL)
	}
	if cfg.DeliveryBaseURL != cfg.RegistryBaseURL {
		t.Fatalf("delivery base = %q, want registry fallback", cfg.DeliveryBaseURL)
	}
	if cfg.ModelName != "muse-ember-1.1" {
		t.Fatalf("model = %q", cfg.ModelName)
	}
	if cfg.PollInterval != 5*time.Second || cfg.HeartbeatInterval != 20*time.Second {
		t.Fatalf("intervals = %s/%s", cfg.PollInterval, cfg.HeartbeatInterval)
	}
	if cfg.SandboxVCPU != 2 || cfg.SandboxMemory != "8G" || cfg.SandboxDeleteAfter != "2h" {
		t.Fatalf("sandbox = %d/%s/%s", cfg.SandboxVCPU, cfg.SandboxMemory, cfg.SandboxDeleteAfter)
	}
}

func TestLoadPollURLFallback(t *testing.T) {
	t.Setenv("RUNNER_DRY_RUN", "true")
	t.Setenv("REGISTRY_BASE_URL", "https://reg.example.test/")
	t.Setenv("RUNNER_POLL_URL", "https://poll.example.test/")
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.RegistryBaseURL != "https://poll.example.test" {
		t.Fatalf("poll url = %q, want RUNNER_POLL_URL without trailing slash", cfg.RegistryBaseURL)
	}
}

func TestLoadLiveRequiresSecrets(t *testing.T) {
	t.Setenv("RUNNER_DRY_RUN", "false")
	if _, err := Load(); err == nil {
		t.Fatal("live mode without tokens should fail")
	}
	t.Setenv("RUNNER_TOKEN", "r")
	if _, err := Load(); err == nil {
		t.Fatal("live mode without model key should fail")
	}
	t.Setenv("MODEL_API_KEY", "m")
	if _, err := Load(); err != nil {
		t.Fatalf("live mode with tokens: %v", err)
	}
}

func TestLoadRejectsSlowHeartbeat(t *testing.T) {
	t.Setenv("RUNNER_DRY_RUN", "true")
	t.Setenv("RUNNER_HEARTBEAT_INTERVAL", "90s")
	if _, err := Load(); err == nil {
		t.Fatal("heartbeat slower than the 60s lease should fail")
	}
}

func TestLoadRejectsGarbage(t *testing.T) {
	t.Setenv("RUNNER_DRY_RUN", "true")
	t.Setenv("RUNNER_MAX_JOBS", "lots")
	if _, err := Load(); err == nil {
		t.Fatal("non-integer max jobs should fail")
	}
}

func TestLoadBoxdEnv(t *testing.T) {
	t.Setenv("RUNNER_DRY_RUN", "true")
	t.Setenv("BOXD_ENV", "A=1,B=two words")
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.BoxdEnv()["A"] != "1" || cfg.BoxdEnv()["B"] != "two words" {
		t.Fatalf("boxd env = %v", cfg.BoxdEnv())
	}
	t.Setenv("BOXD_ENV", "no-equals")
	if _, err := Load(); err == nil {
		t.Fatal("malformed BOXD_ENV should fail")
	}
}
