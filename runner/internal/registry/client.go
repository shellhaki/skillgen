// Package registry is the runner's client for the skillgen registry API
// (contracts/API.md): claim jobs, hold the lease, publish results.
package registry

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// Source types from contracts/ARCHITECTURE.md.
const (
	SourceUpload        = "upload"
	SourceGithubPublic  = "github-public"
	SourceGithubPrivate = "github-private"
)

// UpFile is one file carried inline, either in an upload job source or in a
// completion payload.
type UpFile struct {
	Path       string `json:"path"`
	SHA256     string `json:"sha256,omitempty"`
	ContentB64 string `json:"content_b64,omitempty"`
}

// Source is a job's input snapshot. Token is reserved for the short-lived
// installation token github-private jobs will carry once the registry's
// GitHub App lands; the registry does not mint one yet.
type Source struct {
	Type  string   `json:"type"`
	Repo  string   `json:"repo,omitempty"`
	Ref   string   `json:"ref,omitempty"`
	Token string   `json:"token,omitempty"`
	Files []UpFile `json:"files,omitempty"`
}

// Job is one leased generation job as returned by GET /v1/jobs/next.
type Job struct {
	JobID       string   `json:"job_id"`
	Status      string   `json:"status,omitempty"`
	Tag         string   `json:"tag"`
	Source      Source   `json:"source"`
	BaseVersion int      `json:"base_version,omitempty"`
	Changed     []string `json:"changed_files,omitempty"`
}

// APIError is a contract-shaped registry error: {error: {code, message}}.
type APIError struct {
	Status  int
	Code    string
	Message string
}

func (e *APIError) Error() string {
	if e.Code != "" {
		return fmt.Sprintf("registry: %s (status %d: %s)", e.Code, e.Status, e.Message)
	}
	return fmt.Sprintf("registry: status %d: %s", e.Status, e.Message)
}

// Client talks to one registry. It is safe for concurrent use.
type Client struct {
	base  string
	token string
	http  *http.Client
}

// New builds a client for baseURL (e.g. http://127.0.0.1:18714) with the
// runner bearer token.
func New(baseURL, token string) *Client {
	return &Client{
		base:  strings.TrimSuffix(baseURL, "/"),
		token: token,
		http:  &http.Client{Timeout: 30 * time.Second},
	}
}

// NewWithHTTP is New with an injectable transport (tests).
func NewWithHTTP(baseURL, token string, hc *http.Client) *Client {
	c := New(baseURL, token)
	c.http = hc
	return c
}

func (c *Client) do(ctx context.Context, method, path string, body any) (*http.Response, error) {
	var r io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		r = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.base+path, r)
	if err != nil {
		return nil, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	return c.http.Do(req)
}

func decodeErr(resp *http.Response) *APIError {
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
	var shape struct {
		Error struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if json.Unmarshal(raw, &shape) == nil && shape.Error.Code != "" {
		return &APIError{Status: resp.StatusCode, Code: shape.Error.Code, Message: shape.Error.Message}
	}
	return &APIError{Status: resp.StatusCode, Message: strings.TrimSpace(string(raw))}
}

func decodeOK(resp *http.Response, out any) error {
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return decodeErr(resp)
	}
	if out == nil {
		io.Copy(io.Discard, resp.Body)
		return nil
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 32<<20))
	if err != nil {
		return err
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return fmt.Errorf("registry: decode %s: %w", resp.Request.URL.Path, err)
	}
	return nil
}

// NextJob claims one queued job, or returns (nil, nil) on an empty queue
// (204). The claim response carries the full source; GET views do not.
func (c *Client) NextJob(ctx context.Context) (*Job, error) {
	resp, err := c.do(ctx, http.MethodGet, "/v1/jobs/next", nil)
	if err != nil {
		return nil, fmt.Errorf("registry: jobs/next: %w", err)
	}
	if resp.StatusCode == http.StatusNoContent {
		resp.Body.Close()
		return nil, nil
	}
	var j Job
	if err := decodeOK(resp, &j); err != nil {
		return nil, err
	}
	return &j, nil
}

// Heartbeat renews the lease on a claimed job; phase is a local lifecycle
// hint (provisioning..publishing).
func (c *Client) Heartbeat(ctx context.Context, jobID, phase string) error {
	resp, err := c.do(ctx, http.MethodPost, "/v1/jobs/"+jobID+"/heartbeat", map[string]string{"phase": phase})
	if err != nil {
		return fmt.Errorf("registry: heartbeat: %w", err)
	}
	return decodeOK(resp, nil)
}

// Complete publishes one skill version. The manifest must embed
// latest+1 (see LatestVersion); on a 409 version-mismatch the caller
// re-reads latest and retries. Returns the assigned version.
func (c *Client) Complete(ctx context.Context, jobID string, manifest map[string]any, files []UpFile) (int, error) {
	resp, err := c.do(ctx, http.MethodPost, "/v1/jobs/"+jobID+"/complete",
		map[string]any{"manifest": manifest, "files": files})
	if err != nil {
		return 0, fmt.Errorf("registry: complete: %w", err)
	}
	var out struct {
		Version int `json:"version"`
	}
	if err := decodeOK(resp, &out); err != nil {
		return 0, err
	}
	return out.Version, nil
}

// Fail reports a job as failed with a human-readable reason.
func (c *Client) Fail(ctx context.Context, jobID, reason string) error {
	resp, err := c.do(ctx, http.MethodPost, "/v1/jobs/"+jobID+"/fail", map[string]string{"error": reason})
	if err != nil {
		return fmt.Errorf("registry: fail: %w", err)
	}
	return decodeOK(resp, nil)
}

type skillMeta struct {
	Versions []struct {
		Version int     `json:"version"`
		Commit  *string `json:"commit"`
	} `json:"versions"`
}

func (c *Client) skillVersions(ctx context.Context, tag string) ([]struct {
	Version int
	Commit  string
}, error) {
	resp, err := c.do(ctx, http.MethodGet, "/v1/skills/"+tag, nil)
	if err != nil {
		return nil, fmt.Errorf("registry: skills/%s: %w", tag, err)
	}
	if resp.StatusCode == http.StatusNotFound {
		resp.Body.Close()
		return nil, nil // unknown tag: no versions yet
	}
	var meta skillMeta
	if err := decodeOK(resp, &meta); err != nil {
		return nil, err
	}
	out := make([]struct {
		Version int
		Commit  string
	}, 0, len(meta.Versions))
	for _, v := range meta.Versions {
		row := struct {
			Version int
			Commit  string
		}{Version: v.Version}
		if v.Commit != nil {
			row.Commit = *v.Commit
		}
		out = append(out, row)
	}
	return out, nil
}

// LatestVersion returns the newest published version number for a tag, or 0
// when the tag has no versions yet.
func (c *Client) LatestVersion(ctx context.Context, tag string) (int, error) {
	versions, err := c.skillVersions(ctx, tag)
	if err != nil {
		return 0, err
	}
	latest := 0
	for _, v := range versions {
		if v.Version > latest {
			latest = v.Version
		}
	}
	return latest, nil
}

// LatestCommitFor returns the source commit pinned by the newest published
// version of a tag, for the runner's commit cache. Unknown tags and versions
// without a commit return ("", 0, nil): no cache hit.
func (c *Client) LatestCommitFor(ctx context.Context, tag string) (string, int, error) {
	versions, err := c.skillVersions(ctx, tag)
	if err != nil {
		return "", 0, err
	}
	commit, ver := "", 0
	for _, v := range versions {
		if v.Version > ver {
			ver, commit = v.Version, v.Commit
		}
	}
	return commit, ver, nil
}
