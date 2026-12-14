package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestSubmitAndGet(t *testing.T) {
	var gotAuth, gotBody string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/v1/jobs":
			var req SubmitRequest
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				t.Error(err)
			}
			gotBody = req.Source.Type + "/" + req.Tag
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"job_id":"job_1"}`))
		case r.Method == http.MethodGet && r.URL.Path == "/v1/jobs/job_1":
			_, _ = w.Write([]byte(`{"job_id":"job_1","status":"done","tag":"a/b","error":null,"version":3,"manifest":{"skill":"b"}}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()

	client := New(server.URL, "tok")
	id, err := client.SubmitJob(context.Background(), SubmitRequest{
		Source: JobSource{Type: "github-public", Repo: "a/b"},
		Tag:    "a/b",
	})
	if err != nil {
		t.Fatal(err)
	}
	if id != "job_1" || gotAuth != "Bearer tok" || gotBody != "github-public/a/b" {
		t.Errorf("submit = %s %s %s", id, gotAuth, gotBody)
	}
	job, err := client.GetJob(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	if job.Status != "done" || job.Version == nil || *job.Version != 3 {
		t.Errorf("job = %+v", job)
	}
	if job.Tag == nil || *job.Tag != "a/b" || job.Manifest["skill"] != "b" {
		t.Errorf("job = %+v", job)
	}
}

func TestListJobs(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("status") != "queued" || r.URL.Query().Get("tag") != "a/b" {
			t.Errorf("query = %s", r.URL.RawQuery)
		}
		_, _ = w.Write([]byte(`{"items":[{"job_id":"job_1","status":"queued","tag":null,"error":null}],"next_cursor":"c123"}`))
	}))
	defer server.Close()

	page, err := New(server.URL, "").ListJobs(context.Background(), "a/b", "queued", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Items) != 1 || page.Items[0].Tag != nil {
		t.Errorf("page = %+v", page)
	}
	if page.NextCursor == nil || *page.NextCursor != "c123" {
		t.Errorf("cursor = %+v", page.NextCursor)
	}
}

func TestAPIErrorMapping(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"error":{"code":"unauthorized","message":"bearer token required"}}`))
	}))
	defer server.Close()

	_, err := New(server.URL, "").SubmitJob(context.Background(), SubmitRequest{})
	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("err = %v, want APIError", err)
	}
	if apiErr.Status != 401 || apiErr.Code != "unauthorized" {
		t.Errorf("err = %+v", apiErr)
	}
}

func TestHealth(t *testing.T) {
	ok := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer ok.Close()
	if err := New(ok.URL, "").Health(context.Background()); err != nil {
		t.Errorf("health = %v", err)
	}
	if err := New("http://127.0.0.1:1", "").Health(context.Background()); err == nil {
		t.Error("want error for refused connection")
	}
}
