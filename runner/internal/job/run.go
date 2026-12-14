// Package job runs the generation lifecycle for one leased job:
//
//	provisioning (boxd sandbox) -> scanning (snapshot into sandbox)
//	-> generating (Ember agent, sandbox-bounded) -> publishing
//	(registry complete) -> done, with destroy always and fail on any error.
//
// Heartbeats hold the registry lease for the whole run; if heartbeats stop,
// the registry returns the job to queued (contracts/ARCHITECTURE.md).
package job

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/shellhaki/skillgen/runner/internal/boxd"
	"github.com/shellhaki/skillgen/runner/internal/ember"
	"github.com/shellhaki/skillgen/runner/internal/manifest"
	"github.com/shellhaki/skillgen/runner/internal/registry"
)

// Phases reported in heartbeat bodies (local lifecycle hints).
const (
	PhaseProvisioning = "provisioning"
	PhaseScanning     = "scanning"
	PhaseGenerating   = "generating"
	PhasePublishing   = "publishing"
)

// Completer is the registry surface the job flow needs (client or fake).
type Completer interface {
	Heartbeat(ctx context.Context, jobID, phase string) error
	// LatestVersion reports the newest published version of a tag (0 when
	// the tag is new); Complete returns the version the registry assigned.
	LatestVersion(ctx context.Context, tag string) (int, error)
	Complete(ctx context.Context, jobID string, manifest map[string]any, files []registry.UpFile) (int, error)
	Fail(ctx context.Context, jobID, reason string) error
}

// Deps wires one job run.
type Deps struct {
	Registry       Completer
	Sandboxes      boxd.Provider
	Agent          ember.Agent
	DeliveryBase   string
	JobPrefix      string
	HeartbeatEvery time.Duration
	ModelName      string
	RunnerVersion  string
	MaxIn, MaxOut  int
	MaxSteps       int
	Log            *log.Logger
	// Now fixes the clock (tests).
	Now func() time.Time
}

func (d *Deps) now() time.Time {
	if d.Now != nil {
		return d.Now()
	}
	return time.Now().UTC()
}

func (d *Deps) logger() *log.Logger {
	if d.Log != nil {
		return d.Log
	}
	return log.Default()
}

// Outcome summarizes a finished job run.
type Outcome struct {
	JobID        string
	Tag          string
	Files        int
	InputTokens  int
	OutputTokens int
	ToolSteps    int
	BundleSHA256 string // authoritative hash of the shipped skill.tgz
}

// Run executes one leased job to done or failed. It always destroys the
// sandbox it created, and always reports complete or fail to the registry.
func Run(ctx context.Context, d Deps, job *registry.Job) (Outcome, error) {
	out := Outcome{JobID: job.JobID, Tag: job.Tag}
	logger := d.logger()
	phase := PhaseProvisioning

	// Heartbeat loop holds the lease until the job settles.
	hbCtx, stopHB := context.WithCancel(context.Background())
	defer stopHB()
	go func() {
		t := time.NewTicker(d.HeartbeatEvery)
		defer t.Stop()
		for {
			select {
			case <-hbCtx.Done():
				return
			case <-t.C:
				c, cancel := context.WithTimeout(hbCtx, 10*time.Second)
				_ = d.Registry.Heartbeat(c, job.JobID, phase)
				cancel()
			}
		}
	}()
	fail := func(err error) (Outcome, error) {
		msg := err.Error()
		if len(msg) > 2000 {
			msg = msg[:2000]
		}
		c, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		if ferr := d.Registry.Fail(c, job.JobID, msg); ferr != nil {
			logger.Printf("job %s: fail report failed: %v (cause: %s)", job.JobID, ferr, msg)
		}
		return out, err
	}

	// --- provisioning ---
	name := fmt.Sprintf("%s-%s", d.JobPrefix, shortID(job.JobID))
	sb, err := d.Sandboxes.Create(ctx, name, map[string]string{
		"job":       job.JobID,
		"component": "skillgen-runner",
	})
	if err != nil {
		return fail(fmt.Errorf("provision sandbox: %w", err))
	}
	destroyed := false
	defer func() {
		if destroyed {
			return
		}
		c, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		if err := d.Sandboxes.Destroy(c, sb); err != nil {
			logger.Printf("job %s: destroy %s failed: %v", job.JobID, sb.Name, err)
		}
	}()
	logger.Printf("job %s: sandbox %s up", job.JobID, sb.Name)

	// --- scanning: materialize the source snapshot inside the sandbox ---
	phase = PhaseScanning
	view, repo, ref, err := scanSource(ctx, d.Sandboxes, sb, job)
	if err != nil {
		return fail(fmt.Errorf("scan source: %w", err))
	}

	// Diff jobs fetch the previous root so the agent carries it forward.
	var prevRoot string
	if job.BaseVersion > 0 && d.DeliveryBase != "" && job.Tag != "" {
		prevRoot = fetchPrevRoot(ctx, d.DeliveryBase, job.Tag, job.BaseVersion, logger)
	}

	// --- generating ---
	phase = PhaseGenerating
	res, err := d.Agent.Generate(ctx, view, ember.Request{
		Tag:         job.Tag,
		SourceRepo:  repo,
		SourceRef:   ref,
		BaseVersion: job.BaseVersion,
		Changed:     job.Changed,
		PrevRoot:    prevRoot,
		Budgets: ember.Budgets{
			MaxInputTokens:  d.MaxIn,
			MaxOutputTokens: d.MaxOut,
			MaxToolSteps:    d.MaxSteps,
		},
	})
	if err != nil {
		return fail(fmt.Errorf("generate: %w", err))
	}
	out.InputTokens, out.OutputTokens, out.ToolSteps = res.InputTokens, res.OutputTokens, res.ToolSteps

	// The registry assigns version = latest + 1, so the runner reads latest
	// first, embeds next in the manifest, and retries once on a 409
	// version-mismatch (a concurrent publish landed between the read and
	// the write). With the version known up front, reference links are
	// pinned to absolute versioned URLs at build time (contracts/MANIFEST.md
	// "Version pinning"); without a delivery base the draft keeps relative
	// links.
	if job.Tag == "" {
		return fail(fmt.Errorf("build manifest: job carries no tag (the submitter must set one)"))
	}
	build := func(version int) (*manifest.Output, []registry.UpFile, map[string]any, error) {
		files := res.Files
		if d.DeliveryBase != "" {
			files = manifest.RewriteLinksToVersioned(res.Files, d.DeliveryBase, job.Tag, version)
		}
		built, err := manifest.Build(manifest.Input{
			Tag:          job.Tag,
			Version:      version,
			SourceRepo:   repo,
			SourceCommit: ref,
			GeneratedAt:  d.now(),
			Model:        res.Model,
			Runner:       d.RunnerVersion,
			SkillFiles:   files,
		})
		if err != nil {
			return nil, nil, nil, fmt.Errorf("build manifest: %w", err)
		}
		if err := manifest.Verify(built.Manifest, built.Files); err != nil {
			return nil, nil, nil, fmt.Errorf("verify manifest: %w", err)
		}
		var mJSON map[string]any
		if err := json.Unmarshal(built.ManifestJSON, &mJSON); err != nil {
			return nil, nil, nil, fmt.Errorf("recode manifest: %w", err)
		}
		up := make([]registry.UpFile, 0, len(built.Files))
		for path, body := range built.Files {
			up = append(up, registry.UpFile{
				Path:       path,
				SHA256:     manifest.SHA256Hex(body),
				ContentB64: base64.StdEncoding.EncodeToString(body),
			})
		}
		sort.Slice(up, func(i, j int) bool { return up[i].Path < up[j].Path })
		return built, up, mJSON, nil
	}
	latest, err := d.Registry.LatestVersion(ctx, job.Tag)
	if err != nil {
		return fail(fmt.Errorf("read latest version: %w", err))
	}
	built, up, mJSON, err := build(latest + 1)
	if err != nil {
		return fail(err)
	}
	out.Files = len(built.Files)
	out.BundleSHA256 = manifest.SHA256Hex(built.Files["skill.tgz"])

	// --- publishing ---
	phase = PhasePublishing
	published, err := d.Registry.Complete(ctx, job.JobID, mJSON, up)
	if err != nil {
		var apiErr *registry.APIError
		if !errors.As(err, &apiErr) || apiErr.Code != "version-mismatch" {
			return fail(fmt.Errorf("publish: %w", err))
		}
		// A concurrent publish won the race: re-read latest, rebuild at
		// the new version (hashes change with it), and try once more.
		logger.Printf("job %s: version conflict, retrying publish once", job.JobID)
		latest, err = d.Registry.LatestVersion(ctx, job.Tag)
		if err != nil {
			return fail(fmt.Errorf("read latest version: %w", err))
		}
		built, up, mJSON, err = build(latest + 1)
		if err != nil {
			return fail(err)
		}
		out.Files = len(built.Files)
		out.BundleSHA256 = manifest.SHA256Hex(built.Files["skill.tgz"])
		published, err = d.Registry.Complete(ctx, job.JobID, mJSON, up)
		if err != nil {
			return fail(fmt.Errorf("publish: %w", err))
		}
	}
	logger.Printf("job %s: published %s v%d", job.JobID, job.Tag, published)

	// --- destroy (explicit; the delete-after timer is only the safety net) ---
	stopHB()
	c, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	if err := d.Sandboxes.Destroy(c, sb); err != nil {
		logger.Printf("job %s: destroy %s failed: %v", job.JobID, sb.Name, err)
	} else {
		destroyed = true
	}
	logger.Printf("job %s: done tag=%s files=%d in=%d out=%d steps=%d bundle=%s",
		job.JobID, job.Tag, out.Files, out.InputTokens, out.OutputTokens, out.ToolSteps, shortHash(out.BundleSHA256))
	return out, nil
}

func shortID(id string) string {
	id = strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-' {
			return r
		}
		return '-'
	}, strings.ToLower(id))
	if len(id) > 24 {
		id = id[:24]
	}
	return strings.Trim(id, "-")
}

func shortHash(h string) string {
	if len(h) > 12 {
		return h[:12]
	}
	return h
}

// scanSource materializes the job source inside the sandbox and returns a
// FileView over it plus the (repo, ref) identity for the manifest.
func scanSource(ctx context.Context, p boxd.Provider, sb *boxd.Sandbox, job *registry.Job) (ember.FileView, string, string, error) {
	switch job.Source.Type {
	case registry.SourceUpload, "":
		files := map[string]string{}
		for _, f := range job.Source.Files {
			raw, err := base64.StdEncoding.DecodeString(f.ContentB64)
			if err != nil {
				return nil, "", "", fmt.Errorf("decode %s: %w", f.Path, err)
			}
			guest := sb.WorkDir + "/" + strings.TrimPrefix(f.Path, "/")
			if err := p.WriteFile(ctx, sb, guest, raw, ""); err != nil {
				return nil, "", "", fmt.Errorf("stage %s: %w", f.Path, err)
			}
			files[strings.TrimPrefix(f.Path, "/")] = string(raw)
		}
		if len(files) == 0 {
			return nil, "", "", fmt.Errorf("upload job carries no files")
		}
		return memView{files: files}, "", "", nil
	case registry.SourceGithubPublic, registry.SourceGithubPrivate:
		if job.Source.Repo == "" || job.Source.Ref == "" {
			return nil, "", "", fmt.Errorf("github source needs repo and pinned ref")
		}
		cloneURL := "https://github.com/" + job.Source.Repo + ".git"
		if job.Source.Type == registry.SourceGithubPrivate {
			if job.Source.Token == "" {
				return nil, "", "", fmt.Errorf("github-private source needs an installation token")
			}
			cloneURL = "https://oauth2:" + job.Source.Token + "@github.com/" + job.Source.Repo + ".git"
		}
		// Clone at the pinned commit, shallow and blobless; the token never
		// lands on disk (URL only, single command).
		clone := fmt.Sprintf(
			"rm -rf %[1]s && git clone --filter=blob:none --no-checkout %[2]s %[1]s && "+
				"git -C %[1]s checkout --quiet %[3]s -- 2>/dev/null || "+
				"(git -C %[1]s fetch --quiet --depth 1 origin %[3]s && git -C %[1]s checkout --quiet FETCH_HEAD)",
			sb.WorkDir, quote(cloneURL), quote(job.Source.Ref))
		if _, err := p.Exec(ctx, sb, clone, nil, 5*time.Minute); err != nil {
			return nil, "", "", fmt.Errorf("clone %s: %w", job.Source.Repo, err)
		}
		return execView{provider: p, sb: sb}, job.Source.Repo, job.Source.Ref, nil
	default:
		return nil, "", "", fmt.Errorf("unknown source type %q", job.Source.Type)
	}
}

func quote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// fetchPrevRoot best-effort loads the previous SKILL.md for diff jobs.
// Failures degrade to "" (the agent still gets the changed-file list).
func fetchPrevRoot(ctx context.Context, deliveryBase, tag string, version int, logger *log.Logger) string {
	url := fmt.Sprintf("%s/s/%s/v:%d/SKILL.md", strings.TrimSuffix(deliveryBase, "/"), tag, version)
	c, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(c, http.MethodGet, url, nil)
	if err != nil {
		return ""
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		logger.Printf("prev root fetch failed (non-fatal): %v", err)
		return ""
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return ""
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return ""
	}
	return string(body)
}

// memView serves already-staged upload files (contents mirrored in memory so
// the agent loop needs no extra sandbox round-trips).
type memView struct{ files map[string]string }

func (v memView) List(ctx context.Context) ([]string, error) {
	names := make([]string, 0, len(v.files))
	for n := range v.files {
		names = append(names, n)
	}
	sort.Strings(names)
	return names, nil
}

func (v memView) Read(ctx context.Context, path string) (string, error) {
	c, ok := v.files[path]
	if !ok {
		return "", fmt.Errorf("no such file %q", path)
	}
	return c, nil
}

// execView lists/reads repo files through sandbox exec (github sources),
// keeping every byte inside the sandbox boundary.
type execView struct {
	provider boxd.Provider
	sb       *boxd.Sandbox
}

func (v execView) List(ctx context.Context) ([]string, error) {
	out, err := v.provider.Exec(ctx, v.sb,
		fmt.Sprintf("git -C %s ls-files", v.sb.WorkDir), nil, time.Minute)
	if err != nil {
		return nil, err
	}
	var names []string
	for _, line := range strings.Split(out, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			names = append(names, line)
		}
	}
	sort.Strings(names)
	return names, nil
}

func (v execView) Read(ctx context.Context, path string) (string, error) {
	if strings.Contains(path, "..") || strings.HasPrefix(path, "/") {
		return "", fmt.Errorf("invalid path %q", path)
	}
	// Cap single reads at ~200 KiB; binaries surface as errors and are skipped.
	out, err := v.provider.Exec(ctx, v.sb,
		fmt.Sprintf("head -c 204800 %s/%s", v.sb.WorkDir, quote(path)), nil, time.Minute)
	if err != nil {
		return "", err
	}
	return out, nil
}
