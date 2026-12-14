package registry

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestNextJobClaimAndEmpty(t *testing.T) {
	var authed []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		authed = append(authed, r.Header.Get("Authorization"))
		if r.URL.Path != "/v1/jobs/next" {
			t.Errorf("path = %s", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"job_id": "job_1",
			"status": "claimed",
			"tag":    "acme/demo",
			"source": map[string]any{
				"type": "github-public", "repo": "acme/demo", "ref": "abc123",
			},
			"base_version":  2,
			"changed_files": []string{"a.go"},
		})
	}))
	defer srv.Close()

	c := New(srv.URL, "sekrit")
	j, err := c.NextJob(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if j.JobID != "job_1" || j.Tag != "acme/demo" || j.Source.Repo != "acme/demo" || j.Source.Ref != "abc123" {
		t.Fatalf("job = %+v", j)
	}
	if j.BaseVersion != 2 || len(j.Changed) != 1 || j.Changed[0] != "a.go" {
		t.Fatalf("base/changed = %d/%v", j.BaseVersion, j.Changed)
	}
	if len(authed) != 1 || authed[0] != "Bearer sekrit" {
		t.Fatalf("auth headers = %v", authed)
	}

	empty := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	defer empty.Close()
	j, err = New(empty.URL, "x").NextJob(context.Background())
	if err != nil || j != nil {
		t.Fatalf("empty queue = (%v, %v), want (nil, nil)", j, err)
	}
}

func TestClientErrorShape(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusConflict)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"error": map[string]any{"code": "version-mismatch", "message": "next is 3"},
		})
	}))
	defer srv.Close()
	_, err := New(srv.URL, "x").Complete(context.Background(), "job_1", map[string]any{}, nil)
	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("error type = %T, want *APIError", err)
	}
	if apiErr.Code != "version-mismatch" || apiErr.Status != 409 {
		t.Fatalf("api error = %+v", apiErr)
	}
}

func TestHeartbeatFailAndCompleteShapes(t *testing.T) {
	var got struct {
		method, path string
		body         map[string]any
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got.method, got.path = r.Method, r.URL.Path
		_ = json.NewDecoder(r.Body).Decode(&got.body)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true,"version":7}`))
	}))
	defer srv.Close()
	ctx := context.Background()
	c := New(srv.URL, "x")
	if err := c.Heartbeat(ctx, "job_9", "generating"); err != nil {
		t.Fatal(err)
	}
	if got.path != "/v1/jobs/job_9/heartbeat" || got.body["phase"] != "generating" {
		t.Fatalf("heartbeat = %s %v", got.path, got.body)
	}
	ver, err := c.Complete(ctx, "job_9", map[string]any{"tag": "a/b"}, []UpFile{{Path: "SKILL.md", ContentB64: "eA=="}})
	if err != nil {
		t.Fatal(err)
	}
	if ver != 7 {
		t.Fatalf("version = %d, want 7", ver)
	}
	if got.path != "/v1/jobs/job_9/complete" {
		t.Fatalf("complete path = %s", got.path)
	}
	if err := c.Fail(ctx, "job_9", "boom"); err != nil {
		t.Fatal(err)
	}
	if got.path != "/v1/jobs/job_9/fail" || got.body["error"] != "boom" {
		t.Fatalf("fail = %s %v", got.path, got.body)
	}
}

func TestLatestVersionAndCommit(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/v1/skills/nope/none" {
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"error":{"code":"skill-not-found","message":"?"}}`))
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"tag": "acme/demo",
			"versions": []map[string]any{
				{"version": 1, "commit": "aaa"},
				{"version": 2, "commit": "bbb"},
			},
		})
	}))
	defer srv.Close()
	ctx := context.Background()
	c := New(srv.URL, "x")
	v, err := c.LatestVersion(ctx, "acme/demo")
	if err != nil || v != 2 {
		t.Fatalf("latest = (%d, %v)", v, err)
	}
	commit, ver, err := c.LatestCommitFor(ctx, "acme/demo")
	if err != nil || commit != "bbb" || ver != 2 {
		t.Fatalf("commit = (%q, %d, %v)", commit, ver, err)
	}
	v, err = c.LatestVersion(ctx, "nope/none")
	if err != nil || v != 0 {
		t.Fatalf("unknown tag latest = (%d, %v), want (0, nil)", v, err)
	}
	commit, ver, err = c.LatestCommitFor(ctx, "nope/none")
	if err != nil || commit != "" || ver != 0 {
		t.Fatalf("unknown tag commit = (%q, %d, %v)", commit, ver, err)
	}
}
