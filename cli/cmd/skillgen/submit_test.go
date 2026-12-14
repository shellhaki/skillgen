package main

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/shellhaki/skillgen/cli/internal/api"
)

func TestParseRepoArg(t *testing.T) {
	repo, ref := parseRepoArg("Meta/React")
	if repo != "meta/react" || ref != "" {
		t.Errorf("got %q %q", repo, ref)
	}
	repo, ref = parseRepoArg("https://github.com/meta/react/tree/v1.2.3")
	if repo != "meta/react" || ref != "v1.2.3" {
		t.Errorf("got %q %q", repo, ref)
	}
	repo, ref = parseRepoArg("https://github.com/meta/react.git")
	if repo != "meta/react" || ref != "" {
		t.Errorf("got %q %q", repo, ref)
	}
}

func TestBuildSourceUpload(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "a.txt"), []byte("hi"), 0o644); err != nil {
		t.Fatal(err)
	}
	source, defaultTag, progress, err := buildSource(root, submitOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if source.Type != "upload" || len(source.Files) != 1 {
		t.Errorf("source = %+v", source)
	}
	if !strings.HasPrefix(defaultTag, "local/") {
		t.Errorf("defaultTag = %q", defaultTag)
	}
	if !strings.Contains(progress, "1 files") {
		t.Errorf("progress = %q", progress)
	}
}

func TestBuildSourceGitHub(t *testing.T) {
	source, defaultTag, _, err := buildSource("meta/react", submitOptions{ref: "v1"})
	if err != nil {
		t.Fatal(err)
	}
	if source.Type != "github-public" || source.Repo != "meta/react" || source.Ref != "v1" {
		t.Errorf("source = %+v", source)
	}
	if defaultTag != "meta/react" {
		t.Errorf("defaultTag = %q", defaultTag)
	}
	source, _, _, err = buildSource("meta/react", submitOptions{private: true})
	if err != nil || source.Type != "github-private" {
		t.Errorf("source = %+v %v", source, err)
	}
	if _, _, _, err := buildSource("not-a-repo", submitOptions{}); err == nil {
		t.Error("want error for bare word")
	}
}

func TestPollJobToDone(t *testing.T) {
	statuses := []string{"queued", "generating", "done"}
	var calls int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		status := statuses[calls]
		if calls < len(statuses)-1 {
			calls++
		}
		_, _ = w.Write([]byte(`{"job_id":"job_1","status":"` + status + `","tag":"a/b","error":null,"version":1}`))
	}))
	defer server.Close()

	var stderr bytes.Buffer
	var sleeps int
	job, err := pollJob(context.Background(), api.New(server.URL, ""), "job_1", false, &stderr, func(time.Duration) { sleeps++ })
	if err != nil {
		t.Fatal(err)
	}
	if job.Status != "done" || sleeps != 2 {
		t.Errorf("job = %+v sleeps = %d", job, sleeps)
	}
	if !strings.Contains(stderr.String(), "status: generating") {
		t.Errorf("stderr = %q", stderr.String())
	}
}

func TestPollJobFailed(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"job_id":"job_1","status":"failed","tag":null,"error":"boom"}`))
	}))
	defer server.Close()

	job, err := pollJob(context.Background(), api.New(server.URL, ""), "job_1", true, &bytes.Buffer{}, func(time.Duration) {})
	if err != nil {
		t.Fatal(err)
	}
	if job.Status != "failed" {
		t.Errorf("job = %+v", job)
	}
	var stdout, stderr bytes.Buffer
	if err := printResult(&stdout, &stderr, server.URL, job, false); err == nil {
		t.Error("printResult should report failed jobs as errors")
	}
}

func TestPollJobCancelled(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"job_id":"job_1","status":"queued","tag":null,"error":null}`))
	}))
	defer server.Close()

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := pollJob(ctx, api.New(server.URL, ""), "job_1", true, &bytes.Buffer{}, func(time.Duration) {}); err == nil {
		t.Error("want error for cancelled context")
	}
}

func TestRunLoginLogoutStatus(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("SKILLGEN_TOKEN", "")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer server.Close()
	t.Setenv("REGISTRY_BASE_URL", server.URL)

	var stdout, stderr bytes.Buffer
	if code := run(context.Background(), []string{"login", "--token", "tok"}, &bytes.Buffer{}, &stdout, &stderr); code != 0 {
		t.Fatalf("login code = %d: %s", code, stderr.String())
	}
	stdout.Reset()
	if code := run(context.Background(), []string{"status"}, &bytes.Buffer{}, &stdout, &stderr); code != 0 {
		t.Fatalf("status code = %d: %s %s", code, stdout.String(), stderr.String())
	}
	if !strings.Contains(stdout.String(), "token:    present (from file)") {
		t.Errorf("stdout = %q", stdout.String())
	}
	stdout.Reset()
	if code := run(context.Background(), []string{"logout"}, &bytes.Buffer{}, &stdout, &stderr); code != 0 {
		t.Fatalf("logout code = %d", code)
	}
	stdout.Reset()
	if code := run(context.Background(), []string{"status"}, &bytes.Buffer{}, &stdout, &stderr); code != 0 {
		t.Fatalf("status code = %d", code)
	}
	if !strings.Contains(stdout.String(), "token:    none") {
		t.Errorf("stdout = %q", stdout.String())
	}
}

func TestRunJobsList(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("SKILLGEN_TOKEN", "")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"items":[{"job_id":"job_1","status":"queued","tag":"a/b","error":null}],"next_cursor":null}`))
	}))
	defer server.Close()
	t.Setenv("REGISTRY_BASE_URL", server.URL)

	var stdout, stderr bytes.Buffer
	if code := run(context.Background(), []string{"jobs"}, &bytes.Buffer{}, &stdout, &stderr); code != 0 {
		t.Fatalf("jobs code = %d: %s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "job_1") {
		t.Errorf("stdout = %q", stdout.String())
	}
}

func TestRunHelpExitsZero(t *testing.T) {
	for _, args := range [][]string{{"jobs", "--help"}, {"login", "extra", "--help"}} {
		var stdout, stderr bytes.Buffer
		if code := run(context.Background(), args, &bytes.Buffer{}, &stdout, &stderr); code != 0 {
			t.Errorf("args %v code = %d, want 0", args, code)
		}
		if !strings.Contains(stdout.String(), "Usage:") {
			t.Errorf("args %v stdout = %q", args, stdout.String())
		}
	}
}

func TestRunUsageErrors(t *testing.T) {
	for _, args := range [][]string{{}, {"jobs", "a", "b"}, {"not-a-repo"}} {
		var stdout, stderr bytes.Buffer
		if code := run(context.Background(), args, &bytes.Buffer{}, &stdout, &stderr); code != 2 {
			t.Errorf("args %v code = %d, want 2", args, code)
		}
	}
}
