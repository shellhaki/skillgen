package job

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"log"
	"strings"
	"testing"
	"time"

	"github.com/shellhaki/skillgen/runner/internal/boxd"
	"github.com/shellhaki/skillgen/runner/internal/ember"
	"github.com/shellhaki/skillgen/runner/internal/manifest"
	"github.com/shellhaki/skillgen/runner/internal/registry"
)

// stubRegistry records terminal calls for assertions.
type stubRegistry struct {
	completed  []string
	manifests  []map[string]any
	files      [][]registry.UpFile
	failed     map[string]string
	heartbeats int
	// latest is the newest published version LatestVersion reports.
	// autoBump advances it on every read (simulates a racing publish).
	// conflictOnce makes the first Complete fail with version-mismatch.
	latest       int
	autoBump     bool
	conflictOnce bool
}

func (s *stubRegistry) Heartbeat(ctx context.Context, jobID, phase string) error {
	s.heartbeats++
	return nil
}

func (s *stubRegistry) LatestVersion(ctx context.Context, tag string) (int, error) {
	v := s.latest
	if s.autoBump {
		s.latest++
	}
	return v, nil
}

func (s *stubRegistry) Complete(ctx context.Context, jobID string, m map[string]any, files []registry.UpFile) (int, error) {
	if s.conflictOnce {
		s.conflictOnce = false
		return 0, &registry.APIError{Status: 409, Code: "version-mismatch", Message: "next version moved"}
	}
	s.completed = append(s.completed, jobID)
	s.manifests = append(s.manifests, m)
	s.files = append(s.files, files)
	if v, ok := m["version"].(float64); ok {
		return int(v), nil
	}
	return s.latest + 1, nil
}

func (s *stubRegistry) Fail(ctx context.Context, jobID, reason string) error {
	if s.failed == nil {
		s.failed = map[string]string{}
	}
	s.failed[jobID] = reason
	return nil
}

func b64(s string) string { return base64.StdEncoding.EncodeToString([]byte(s)) }

func uploadJob() *registry.Job {
	return &registry.Job{
		JobID: "test-job-1",
		Tag:   "local/e2e",
		Source: registry.Source{Type: registry.SourceUpload, Files: []registry.UpFile{
			{Path: "README.md", ContentB64: b64("# e2e\n")},
			{Path: "lib.go", ContentB64: b64("package e2e\n")},
		}},
	}
}

func testDeps(reg Completer, sb boxd.Provider) Deps {
	return Deps{
		Registry:       reg,
		Sandboxes:      sb,
		Agent:          ember.FixtureAgent{},
		DeliveryBase:   "",
		JobPrefix:      "testjob",
		HeartbeatEvery: 5 * time.Millisecond,
		RunnerVersion:  "skillgen-runner/test",
		MaxIn:          100000,
		MaxOut:         100000,
		MaxSteps:       50,
		Log:            log.New(io.Discard, "", 0),
		Now:            func() time.Time { return time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC) },
	}
}

func TestRunUploadJobEndToEnd(t *testing.T) {
	fake, err := boxd.NewFake()
	if err != nil {
		t.Fatal(err)
	}
	defer fake.Cleanup()
	reg := &stubRegistry{}
	out, err := Run(context.Background(), testDeps(reg, fake), uploadJob())
	if err != nil {
		t.Fatalf("Run: %v (fail reason: %s)", err, reg.failed["test-job-1"])
	}
	if len(reg.completed) != 1 || len(reg.failed) != 0 {
		t.Fatalf("completed=%v failed=%v", reg.completed, reg.failed)
	}
	m := reg.manifests[0]
	if m["tag"] != "local/e2e" || m["entry"] != "SKILL.md" {
		t.Fatalf("manifest = %v", m)
	}
	// The completion payload must carry SKILL.md, manifest.json, skill.tgz.
	var paths []string
	for _, f := range reg.files[0] {
		paths = append(paths, f.Path)
		if f.SHA256 == "" || f.ContentB64 == "" {
			t.Fatalf("file %q missing hash/content", f.Path)
		}
	}
	for _, want := range []string{"SKILL.md", "manifest.json", "skill.tgz"} {
		found := false
		for _, p := range paths {
			if p == want {
				found = true
			}
		}
		if !found {
			t.Fatalf("payload paths %v omit %s", paths, want)
		}
	}
	// Manifest bytes in the payload must verify against shipped file bytes.
	raw, _ := base64.StdEncoding.DecodeString(findB64(t, reg.files[0], "manifest.json"))
	var mm manifest.Manifest
	if err := json.Unmarshal(raw, &mm); err != nil {
		t.Fatal(err)
	}
	files := map[string][]byte{}
	for _, f := range reg.files[0] {
		b, _ := base64.StdEncoding.DecodeString(f.ContentB64)
		files[f.Path] = b
	}
	if err := manifest.Verify(mm, files); err != nil {
		t.Fatalf("payload manifest does not verify: %v", err)
	}
	if out.BundleSHA256 != manifest.SHA256Hex(files["skill.tgz"]) {
		t.Fatal("outcome bundle hash does not match shipped bundle")
	}
	// Sandbox must be destroyed exactly once.
	if fake.Destroyed["testjob-test-job-1"] != 1 {
		t.Fatalf("destroyed = %v", fake.Destroyed)
	}
	if fake.Exists("testjob-test-job-1") {
		t.Fatal("sandbox still exists after Run")
	}
	if out.Files != len(reg.files[0]) {
		t.Fatalf("outcome files = %d, payload = %d", out.Files, len(reg.files[0]))
	}
}

func TestRunEmptyUploadFailsAndDestroys(t *testing.T) {
	fake, err := boxd.NewFake()
	if err != nil {
		t.Fatal(err)
	}
	defer fake.Cleanup()
	reg := &stubRegistry{}
	j := uploadJob()
	j.Source.Files = nil
	if _, err := Run(context.Background(), testDeps(reg, fake), j); err == nil {
		t.Fatal("expected failure for empty upload")
	}
	if _, ok := reg.failed["test-job-1"]; !ok {
		t.Fatal("expected Fail report to registry")
	}
	if fake.Destroyed["testjob-test-job-1"] != 1 {
		t.Fatalf("sandbox must still be destroyed on failure: %v", fake.Destroyed)
	}
}

func TestRunUnknownSourceFails(t *testing.T) {
	fake, err := boxd.NewFake()
	if err != nil {
		t.Fatal(err)
	}
	defer fake.Cleanup()
	reg := &stubRegistry{}
	j := uploadJob()
	j.Source.Type = "carrier-pigeon"
	_, err = Run(context.Background(), testDeps(reg, fake), j)
	if err == nil || !strings.Contains(err.Error(), "unknown source") {
		t.Fatalf("expected unknown-source error, got %v", err)
	}
}

func TestRunPublishesLatestPlusOne(t *testing.T) {
	fake, err := boxd.NewFake()
	if err != nil {
		t.Fatal(err)
	}
	defer fake.Cleanup()
	reg := &stubRegistry{latest: 4}
	if _, err := Run(context.Background(), testDeps(reg, fake), uploadJob()); err != nil {
		t.Fatal(err)
	}
	if len(reg.manifests) != 1 {
		t.Fatalf("completes = %d, want 1", len(reg.manifests))
	}
	if v := reg.manifests[0]["version"]; v != float64(5) {
		t.Fatalf("manifest version = %v, want 5 (latest 4 + 1)", v)
	}
}

func TestRunRetriesVersionConflictOnce(t *testing.T) {
	fake, err := boxd.NewFake()
	if err != nil {
		t.Fatal(err)
	}
	defer fake.Cleanup()
	// A racing publish lands between our latest-read and complete: the
	// first read sees 1, the retry re-read sees 2, the rebuild ships v3.
	reg := &stubRegistry{latest: 1, autoBump: true, conflictOnce: true}
	if _, err := Run(context.Background(), testDeps(reg, fake), uploadJob()); err != nil {
		t.Fatal(err)
	}
	if len(reg.manifests) != 1 {
		t.Fatalf("successful completes = %d, want 1", len(reg.manifests))
	}
	if v := reg.manifests[0]["version"]; v != float64(3) {
		t.Fatalf("retry manifest version = %v, want 3", v)
	}
	if len(reg.failed) != 0 {
		t.Fatalf("failed = %v, want none", reg.failed)
	}
}

// linkAgent emits a root with a relative reference link.
type linkAgent struct{}

func (linkAgent) Generate(ctx context.Context, view ember.FileView, req ember.Request) (*ember.Result, error) {
	return &ember.Result{
		Files: map[string]string{
			"SKILL.md":  "# t\n\nSee [ref](refs/a.md) and [web](https://example.com/x).\n",
			"refs/a.md": "# a\n",
		},
		Model: "test/0",
	}, nil
}

func TestRunPinsLinksWhenDeliveryBaseSet(t *testing.T) {
	fake, err := boxd.NewFake()
	if err != nil {
		t.Fatal(err)
	}
	defer fake.Cleanup()
	reg := &stubRegistry{latest: 6}
	deps := testDeps(reg, fake)
	deps.DeliveryBase = "https://cdn.example.test"
	deps.Agent = linkAgent{}
	if _, err := Run(context.Background(), deps, uploadJob()); err != nil {
		t.Fatal(err)
	}
	raw, _ := base64.StdEncoding.DecodeString(findB64(t, reg.files[0], "SKILL.md"))
	if !strings.Contains(string(raw), "](https://cdn.example.test/s/local/e2e/v:7/refs/a.md)") {
		t.Fatalf("relative link was not pinned to v7:\n%s", raw)
	}
	if !strings.Contains(string(raw), "](https://example.com/x)") {
		t.Fatalf("absolute link was rewritten:\n%s", raw)
	}
}

func findB64(t *testing.T, files []registry.UpFile, path string) string {
	t.Helper()
	for _, f := range files {
		if f.Path == path {
			return f.ContentB64
		}
	}
	t.Fatalf("no file %q in payload", path)
	return ""
}
