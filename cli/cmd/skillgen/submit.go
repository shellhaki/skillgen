package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/shellhaki/skillgen/cli/internal/api"
	"github.com/shellhaki/skillgen/cli/internal/config"
	"github.com/shellhaki/skillgen/cli/internal/tag"
	"github.com/shellhaki/skillgen/cli/internal/upload"
)

type submitOptions struct {
	ref         string
	tag         string
	private     bool
	baseVersion int
	noWait      bool
	timeout     time.Duration
	registry    string
	token       string
	json        bool
}

func runSubmit(ctx context.Context, stdout, stderr io.Writer, args []string) error {
	fs := newFlagSet("submit")
	opts := submitOptions{}
	fs.StringVar(&opts.ref, "ref", "", "git ref to generate from (github sources)")
	fs.StringVar(&opts.tag, "tag", "", "skill tag (default: the repo, or local/<dir> for uploads)")
	fs.BoolVar(&opts.private, "private", false, "use a github-private source")
	fs.IntVar(&opts.baseVersion, "base-version", 0, "base version for update jobs")
	fs.BoolVar(&opts.noWait, "no-wait", false, "submit and print the job id without polling")
	fs.DurationVar(&opts.timeout, "timeout", 30*time.Minute, "how long to poll before giving up")
	fs.StringVar(&opts.registry, "registry", "", "registry base URL")
	fs.StringVar(&opts.token, "token", "", "bearer token")
	fs.BoolVar(&opts.json, "json", false, "print the final result as JSON")
	printUsage := func(w io.Writer) {
		fmt.Fprint(w, "Usage: skillgen <owner/repo|directory> [flags]\n\nFlags:\n")
		fs.SetOutput(w)
		fs.PrintDefaults()
	}
	fs.Usage = func() { printUsage(stderr) }
	pos, err := parseFlags(fs, printUsage, stdout, args)
	if err != nil {
		return err
	}
	if len(pos) != 1 {
		return &usageError{err: fmt.Errorf("want exactly one <owner/repo|directory> argument")}
	}
	if opts.baseVersion < 0 {
		return &usageError{err: fmt.Errorf("--base-version must be >= 0")}
	}

	source, defaultTag, progress, err := buildSource(pos[0], opts)
	if err != nil {
		return err
	}
	jobTag := opts.tag
	if jobTag == "" {
		jobTag = defaultTag
	}
	if jobTag != "" {
		jobTag, err = tag.Normalize(jobTag)
		if err != nil {
			return &usageError{err: err}
		}
	}

	token, _, err := config.LoadToken(opts.token)
	if err != nil {
		return err
	}
	if token == "" {
		return fmt.Errorf("no token: run 'skillgen login' or set SKILLGEN_TOKEN")
	}
	client := api.New(config.RegistryBase(opts.registry), token)

	req := api.SubmitRequest{Source: source, Tag: jobTag, BaseVersion: opts.baseVersion}
	jobID, err := client.SubmitJob(ctx, req)
	if err != nil {
		return err
	}
	if !opts.json {
		fmt.Fprintf(stderr, "submitted %s (%s)\n", jobID, progress)
	}
	if opts.noWait {
		if opts.json {
			return writeJSON(stdout, map[string]any{"job_id": jobID, "status": "queued"})
		}
		fmt.Fprintln(stdout, jobID)
		return nil
	}

	pollCtx, cancel := context.WithTimeout(ctx, opts.timeout)
	defer cancel()
	job, err := pollJob(pollCtx, client, jobID, opts.json, stderr, time.Sleep)
	if err != nil {
		return err
	}
	return printResult(stdout, stderr, client.Base, job, opts.json)
}

func buildSource(arg string, opts submitOptions) (api.JobSource, string, string, error) {
	if info, err := os.Stat(arg); err == nil && info.IsDir() {
		files, err := upload.Snapshot(arg)
		if err != nil {
			return api.JobSource{}, "", "", err
		}
		source := api.JobSource{Type: "upload"}
		var total int
		for _, f := range files {
			source.Files = append(source.Files, api.UploadFile{
				Path:       f.Path,
				SHA256:     f.SHA256,
				ContentB64: base64.StdEncoding.EncodeToString(f.Content),
			})
			total += len(f.Content)
		}
		defaultTag, err := tag.SlugifyLocal(filepath.Base(filepath.Clean(arg)))
		if err != nil {
			return api.JobSource{}, "", "", &usageError{err: err}
		}
		return source, defaultTag, fmt.Sprintf("upload, %d files, %s", len(files), humanBytes(total)), nil
	}
	repo, ref := parseRepoArg(arg)
	if repo == "" {
		return api.JobSource{}, "", "", &usageError{err: fmt.Errorf("%q is not a directory nor an <owner/repo>", arg)}
	}
	if _, err := tag.Normalize(repo); err != nil {
		return api.JobSource{}, "", "", &usageError{err: err}
	}
	if opts.ref != "" {
		ref = opts.ref
	}
	sourceType := "github-public"
	if opts.private {
		sourceType = "github-private"
	}
	progress := sourceType + " " + repo
	if ref != "" {
		progress += "@" + ref
	}
	return api.JobSource{Type: sourceType, Repo: repo, Ref: ref}, repo, progress, nil
}

func parseRepoArg(arg string) (repo, ref string) {
	trimmed := strings.TrimSpace(arg)
	if strings.HasPrefix(trimmed, "https://github.com/") || strings.HasPrefix(trimmed, "http://github.com/") {
		return parseGitHubURL(strings.TrimSuffix(trimmed, "/"))
	}
	return strings.ToLower(trimmed), ""
}

func parseGitHubURL(raw string) (repo, ref string) {
	path := strings.TrimPrefix(strings.TrimPrefix(raw, "https://github.com/"), "http://github.com/")
	path = strings.Trim(path, "/")
	parts := strings.Split(path, "/")
	if len(parts) < 2 {
		return "", ""
	}
	repo = strings.ToLower(parts[0] + "/" + strings.TrimSuffix(parts[1], ".git"))
	if len(parts) >= 4 && parts[2] == "tree" {
		ref = strings.Join(parts[3:], "/")
	}
	return repo, ref
}

func pollJob(ctx context.Context, client *api.Client, jobID string, quiet bool, stderr io.Writer, sleep func(time.Duration)) (*api.Job, error) {
	delay := time.Second
	const maxDelay = 10 * time.Second
	last := ""
	for {
		job, err := client.GetJob(ctx, jobID)
		if err != nil {
			return nil, err
		}
		if job.Status != last {
			last = job.Status
			if !quiet {
				fmt.Fprintf(stderr, "status: %s\n", job.Status)
			}
		}
		switch job.Status {
		case "done":
			return job, nil
		case "failed":
			return job, nil
		}
		select {
		case <-ctx.Done():
			return nil, fmt.Errorf("polling %s: %w", jobID, ctx.Err())
		default:
		}
		sleep(delay)
		delay = time.Duration(float64(delay) * 1.5)
		if delay > maxDelay {
			delay = maxDelay
		}
	}
}

func printResult(stdout, stderr io.Writer, base string, job *api.Job, asJSON bool) error {
	if asJSON {
		out := map[string]any{"job_id": job.JobID, "status": job.Status}
		if job.Tag != nil {
			out["tag"] = *job.Tag
		}
		if job.Version != nil {
			out["version"] = *job.Version
		}
		if job.Error != nil {
			out["error"] = *job.Error
		}
		if job.Manifest != nil {
			out["manifest"] = job.Manifest
		}
		return writeJSON(stdout, out)
	}
	if job.Status == "failed" {
		msg := "unknown error"
		if job.Error != nil {
			msg = *job.Error
		}
		return fmt.Errorf("job %s failed: %s", job.JobID, msg)
	}
	tagName := ""
	if job.Tag != nil {
		tagName = *job.Tag
	}
	version := 0
	if job.Version != nil {
		version = *job.Version
	}
	fmt.Fprintf(stdout, "done: %s v%d\n", tagName, version)
	fmt.Fprintf(stdout, "  skill:    %s/s/%s/latest/SKILL.md\n", base, tagName)
	fmt.Fprintf(stdout, "  manifest: %s/s/%s/latest/manifest.json\n", base, tagName)
	fmt.Fprintf(stderr, "install: hstack add %s\n", tagName)
	return nil
}

func writeJSON(w io.Writer, v any) error {
	raw, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(w, string(raw))
	return err
}

func humanBytes(n int) string {
	if n < 1024 {
		return fmt.Sprintf("%d B", n)
	}
	if n < 1024*1024 {
		return fmt.Sprintf("%.1f KiB", float64(n)/1024)
	}
	return fmt.Sprintf("%.2f MiB", float64(n)/(1024*1024))
}
