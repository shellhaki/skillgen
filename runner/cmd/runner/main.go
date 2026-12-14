// Command runner polls the registry for generation jobs and runs each in a
// fresh boxd sandbox: clone/scan, Ember agent, publish, destroy.
//
// Dry-run (default) simulates jobs locally with no credentials:
//
//	RUNNER_DRY_RUN=true go run ./cmd/runner --once --fixture ./fixtures/sample-job.json
//
// Live:
//
//	RUNNER_DRY_RUN=false RUNNER_TOKEN=... MODEL_API_KEY=... BOXD_TOKEN=... go run ./cmd/runner
package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/shellhaki/skillgen/runner/internal/boxd"
	"github.com/shellhaki/skillgen/runner/internal/config"
	"github.com/shellhaki/skillgen/runner/internal/ember"
	"github.com/shellhaki/skillgen/runner/internal/job"
	"github.com/shellhaki/skillgen/runner/internal/registry"
)

const runnerVersion = "skillgen-runner/0.1.0"

func main() {
	once := flag.Bool("once", false, "claim and run a single job, then exit")
	fixture := flag.String("fixture", "", "dry-run: load a registry.Job from this JSON file instead of polling")
	flag.Parse()
	if err := run(*once, *fixture); err != nil {
		log.Fatalf("runner: %v", err)
	}
}

func run(once bool, fixturePath string) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	logger := log.New(os.Stdout, "runner: ", log.LstdFlags|log.Lmsgprefix)
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	reg := registry.New(cfg.RegistryBaseURL, cfg.RunnerToken)
	var sandboxes boxd.Provider
	var agent ember.Agent
	if cfg.DryRun {
		fake, err := boxd.NewFake()
		if err != nil {
			return err
		}
		defer fake.Cleanup()
		sandboxes = fake
		agent = ember.FixtureAgent{Model: "fixture/0"}
		logger.Printf("dry-run against %s (model %s, budgets in=%d out=%d steps=%d)",
			cfg.RegistryBaseURL, cfg.ModelName, cfg.MaxInputTokens, cfg.MaxOutputTokens, cfg.MaxToolSteps)
	} else {
		sandboxes = boxd.NewCLI(boxd.Options{
			Binary:      cfg.BoxdBinary,
			DeleteAfter: cfg.SandboxDeleteAfter,
			VCPU:        cfg.SandboxVCPU,
			Memory:      cfg.SandboxMemory,
			Org:         cfg.BoxdOrg,
			Region:      cfg.BoxdRegion,
			ExtraEnv:    cfg.BoxdEnv(),
		})
		agent = ember.NewLive(cfg.ModelBaseURL, cfg.ModelAPIKey, cfg.ModelName, nil)
		logger.Printf("live: registry=%s model=%s sandbox(delete-after=%s)",
			cfg.RegistryBaseURL, cfg.ModelName, cfg.SandboxDeleteAfter)
	}
	deps := job.Deps{
		Registry:       &dryCompleteter{live: reg, dry: cfg.DryRun, log: logger},
		Sandboxes:      sandboxes,
		Agent:          agent,
		DeliveryBase:   cfg.DeliveryBaseURL,
		JobPrefix:      cfg.JobNamePrefix,
		HeartbeatEvery: cfg.HeartbeatInterval,
		ModelName:      cfg.ModelName,
		RunnerVersion:  runnerVersion,
		MaxIn:          cfg.MaxInputTokens,
		MaxOut:         cfg.MaxOutputTokens,
		MaxSteps:       cfg.MaxToolSteps,
		Log:            logger,
	}

	if fixturePath != "" {
		j, err := loadFixture(fixturePath)
		if err != nil {
			return err
		}
		_, err = job.Run(ctx, deps, j)
		return err
	}

	done := 0
	for {
		if err := ctx.Err(); err != nil {
			return nil // clean shutdown on signal
		}
		j, err := reg.NextJob(ctx)
		if err != nil {
			if cfg.DryRun {
				// No registry in dry-run: simulate one synthetic upload job,
				// then idle like an empty queue.
				logger.Printf("dry-run: no registry (%v); running synthetic job once", err)
				_, err = job.Run(ctx, deps, syntheticJob())
				if err != nil {
					return err
				}
				done++
				if once || (cfg.MaxJobs > 0 && done >= cfg.MaxJobs) {
					return nil
				}
				waitOrDone(ctx, cfg.PollInterval)
				continue
			}
			logger.Printf("jobs/next failed: %v; retrying in %s", err, cfg.PollInterval)
			waitOrDone(ctx, cfg.PollInterval)
			continue
		}
		if j == nil {
			if once {
				logger.Printf("queue empty (204); exiting --once")
				return nil
			}
			waitOrDone(ctx, cfg.PollInterval)
			continue
		}
		// Commit cache: identical (repo, commit) reuses the published skill.
		// The registry owns the canonical check at enqueue; the runner
		// re-checks before paying for a sandbox, and reports the job failed
		// with a cache-hit marker the registry folds back to done.
		if !cfg.DryRun && j.Tag != "" && j.Source.Repo != "" && j.Source.Ref != "" {
			if commit, ver, err := reg.LatestCommitFor(ctx, j.Tag); err == nil && commit == j.Source.Ref {
				logger.Printf("job %s: commit cache hit (%s == v%d); skipping sandbox", j.JobID, shortRef(commit), ver)
				_ = reg.Fail(ctx, j.JobID, fmt.Sprintf("cache-hit: %s already published as v%d", commit, ver))
				done++
				if once || (cfg.MaxJobs > 0 && done >= cfg.MaxJobs) {
					return nil
				}
				continue
			}
		}
		if _, err := job.Run(ctx, deps, j); err != nil {
			logger.Printf("job %s failed: %v", j.JobID, err)
		}
		done++
		if once || (cfg.MaxJobs > 0 && done >= cfg.MaxJobs) {
			return nil
		}
	}
}

func waitOrDone(ctx context.Context, d time.Duration) {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
	case <-t.C:
	}
}

func shortRef(r string) string {
	if len(r) > 12 {
		return r[:12]
	}
	return r
}

func loadFixture(path string) (*registry.Job, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var j registry.Job
	if err := json.Unmarshal(raw, &j); err != nil {
		return nil, fmt.Errorf("decode fixture %s: %w", path, err)
	}
	if j.JobID == "" {
		j.JobID = "fixture-job"
	}
	return &j, nil
}

// syntheticJob is the dry-run demo: a tiny upload job with no registry.
func syntheticJob() *registry.Job {
	enc := func(s string) string {
		return base64Of(s)
	}
	return &registry.Job{
		JobID: "dry-run-demo",
		Tag:   "local/demo",
		Source: registry.Source{Type: registry.SourceUpload, Files: []registry.UpFile{
			{Path: "README.md", ContentB64: enc("# demo\n\nA tiny dry-run repo.\n")},
			{Path: "main.go", ContentB64: enc("package main\n\nfunc main() {}\n")},
		}},
	}
}

func base64Of(s string) string {
	return base64.StdEncoding.EncodeToString([]byte(s))
}

// dryCompleteter logs complete/fail in dry-run instead of calling the
// registry, so the full pipeline runs with no credentials.
type dryCompleteter struct {
	live *registry.Client
	dry  bool
	log  *log.Logger
}

func (d *dryCompleteter) Heartbeat(ctx context.Context, jobID, phase string) error {
	if d.dry {
		return nil
	}
	return d.live.Heartbeat(ctx, jobID, phase)
}

func (d *dryCompleteter) LatestVersion(ctx context.Context, tag string) (int, error) {
	if d.dry {
		return 0, nil // dry-run always publishes "v1"
	}
	return d.live.LatestVersion(ctx, tag)
}

func (d *dryCompleteter) Complete(ctx context.Context, jobID string, m map[string]any, files []registry.UpFile) (int, error) {
	if d.dry {
		raw, _ := json.MarshalIndent(m, "", "  ")
		d.log.Printf("dry-run: would complete %s with manifest:\n%s", jobID, raw)
		for _, f := range files {
			d.log.Printf("dry-run:   file %-14s sha256=%.12s b64=%d bytes", f.Path, f.SHA256, len(f.ContentB64))
		}
		return 1, nil
	}
	return d.live.Complete(ctx, jobID, m, files)
}

func (d *dryCompleteter) Fail(ctx context.Context, jobID, reason string) error {
	if d.dry {
		d.log.Printf("dry-run: would fail %s: %s", jobID, reason)
		return nil
	}
	return d.live.Fail(ctx, jobID, reason)
}
