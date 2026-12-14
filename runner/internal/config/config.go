// Package config loads runner settings from the environment. Names follow the
// scaffolded .env.example at the repo root; every knob has a safe default and
// dry-run is the default mode, so the runner starts with no credentials.
package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

// LeaseSeconds is the registry job lease renewed by heartbeat
// (registry/src/routes/jobs.ts LEASE_MS). Heartbeats must run faster.
const LeaseSeconds = 60

// Config is the full runner configuration. Durations parse with
// time.ParseDuration ("5s", "2h"); RUNNER_DRY_RUN parses with strconv.
type Config struct {
	DryRun            bool
	RegistryBaseURL   string
	DeliveryBaseURL   string
	RunnerToken       string
	PollInterval      time.Duration
	HeartbeatInterval time.Duration
	MaxJobs           int

	ModelBaseURL    string
	ModelAPIKey     string
	ModelName       string
	MaxInputTokens  int
	MaxOutputTokens int
	MaxToolSteps    int

	BoxdBinary   string
	BoxdOrg      string
	BoxdRegion   string
	BoxdExtraEnv map[string]string

	SandboxDeleteAfter string
	SandboxVCPU        int
	SandboxMemory      string
	JobNamePrefix      string
}

// BoxdEnv returns extra environment variables forwarded into sandbox exec
// calls (parsed from BOXD_ENV as "K=V,K=V").
func (c *Config) BoxdEnv() map[string]string { return c.BoxdExtraEnv }

func getenv(key, def string) string {
	if v, ok := os.LookupEnv(key); ok && strings.TrimSpace(v) != "" {
		return strings.TrimSpace(v)
	}
	return def
}

func getBool(key string, def bool) (bool, error) {
	v, ok := os.LookupEnv(key)
	if !ok || strings.TrimSpace(v) == "" {
		return def, nil
	}
	b, err := strconv.ParseBool(strings.TrimSpace(v))
	if err != nil {
		return false, fmt.Errorf("config: %s=%q is not a bool", key, v)
	}
	return b, nil
}

func getInt(key string, def int) (int, error) {
	v, ok := os.LookupEnv(key)
	if !ok || strings.TrimSpace(v) == "" {
		return def, nil
	}
	n, err := strconv.Atoi(strings.TrimSpace(v))
	if err != nil {
		return 0, fmt.Errorf("config: %s=%q is not an integer", key, v)
	}
	return n, nil
}

func getDuration(key string, def time.Duration) (time.Duration, error) {
	v, ok := os.LookupEnv(key)
	if !ok || strings.TrimSpace(v) == "" {
		return def, nil
	}
	d, err := time.ParseDuration(strings.TrimSpace(v))
	if err != nil {
		return 0, fmt.Errorf("config: %s=%q is not a duration (try \"5s\")", key, v)
	}
	return d, nil
}

func parseEnvList(raw string) (map[string]string, error) {
	out := map[string]string{}
	if strings.TrimSpace(raw) == "" {
		return out, nil
	}
	for _, kv := range strings.Split(raw, ",") {
		kv = strings.TrimSpace(kv)
		if kv == "" {
			continue
		}
		k, v, ok := strings.Cut(kv, "=")
		if !ok || strings.TrimSpace(k) == "" {
			return nil, fmt.Errorf("config: BOXD_ENV entry %q is not K=V", kv)
		}
		out[strings.TrimSpace(k)] = v
	}
	return out, nil
}

// Load reads the environment into a Config and validates it. Live mode
// (RUNNER_DRY_RUN=false) requires RUNNER_TOKEN and MODEL_API_KEY; dry-run
// requires nothing.
func Load() (*Config, error) {
	dry, err := getBool("RUNNER_DRY_RUN", true)
	if err != nil {
		return nil, err
	}
	registryBase := getenv("RUNNER_POLL_URL", "")
	if registryBase == "" {
		registryBase = getenv("REGISTRY_BASE_URL", "http://127.0.0.1:18714")
	}
	poll, err := getDuration("RUNNER_POLL_INTERVAL", 5*time.Second)
	if err != nil {
		return nil, err
	}
	hb, err := getDuration("RUNNER_HEARTBEAT_INTERVAL", 20*time.Second)
	if err != nil {
		return nil, err
	}
	maxJobs, err := getInt("RUNNER_MAX_JOBS", 0)
	if err != nil {
		return nil, err
	}
	maxIn, err := getInt("RUNNER_MAX_INPUT_TOKENS", 200_000)
	if err != nil {
		return nil, err
	}
	maxOut, err := getInt("RUNNER_MAX_OUTPUT_TOKENS", 32_000)
	if err != nil {
		return nil, err
	}
	maxSteps, err := getInt("RUNNER_MAX_TOOL_STEPS", 120)
	if err != nil {
		return nil, err
	}
	vcpu, err := getInt("SANDBOX_VCPU", 2)
	if err != nil {
		return nil, err
	}
	extraEnv, err := parseEnvList(getenv("BOXD_ENV", ""))
	if err != nil {
		return nil, err
	}
	cfg := &Config{
		DryRun:            dry,
		RegistryBaseURL:   strings.TrimSuffix(registryBase, "/"),
		DeliveryBaseURL:   strings.TrimSuffix(getenv("DELIVERY_BASE_URL", registryBase), "/"),
		RunnerToken:       getenv("RUNNER_TOKEN", ""),
		PollInterval:      poll,
		HeartbeatInterval: hb,
		MaxJobs:           maxJobs,

		ModelBaseURL:    strings.TrimSuffix(getenv("MUSE_EMBER_BASE_URL", "https://api.meta.ai/v1"), "/"),
		ModelAPIKey:     getenv("MODEL_API_KEY", ""),
		ModelName:       getenv("MUSE_EMBER_MODEL", "muse-ember-1.1"),
		MaxInputTokens:  maxIn,
		MaxOutputTokens: maxOut,
		MaxToolSteps:    maxSteps,

		BoxdBinary:   getenv("BOXD_BINARY", "boxd"),
		BoxdOrg:      getenv("BOXD_ORG", ""),
		BoxdRegion:   getenv("BOXD_REGION", ""),
		BoxdExtraEnv: extraEnv,

		SandboxDeleteAfter: getenv("SANDBOX_DELETE_AFTER", "2h"),
		SandboxVCPU:        vcpu,
		SandboxMemory:      getenv("SANDBOX_MEMORY", "8G"),
		JobNamePrefix:      getenv("JOB_NAME_PREFIX", "skillgen"),
	}
	if cfg.PollInterval <= 0 {
		return nil, fmt.Errorf("config: RUNNER_POLL_INTERVAL must be positive")
	}
	if cfg.HeartbeatInterval <= 0 {
		return nil, fmt.Errorf("config: RUNNER_HEARTBEAT_INTERVAL must be positive")
	}
	if cfg.HeartbeatInterval >= LeaseSeconds*time.Second {
		return nil, fmt.Errorf("config: RUNNER_HEARTBEAT_INTERVAL must beat the %ds registry lease", LeaseSeconds)
	}
	if !dry {
		if cfg.RunnerToken == "" {
			return nil, fmt.Errorf("config: live mode needs RUNNER_TOKEN (or keep RUNNER_DRY_RUN=true)")
		}
		if cfg.ModelAPIKey == "" {
			return nil, fmt.Errorf("config: live mode needs MODEL_API_KEY (or keep RUNNER_DRY_RUN=true)")
		}
		if cfg.ModelBaseURL == "" {
			return nil, fmt.Errorf("config: live mode needs MUSE_EMBER_BASE_URL")
		}
	}
	return cfg, nil
}
