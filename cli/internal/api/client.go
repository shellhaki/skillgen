// Package api is a small client for the skillgen registry API.
// Shapes follow contracts/API.md as implemented by registry/
// (lean job views, {error:{code,message}} errors, cursor paging).
package api

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// UploadFile is one file inside an upload source.
type UploadFile struct {
	Path       string `json:"path"`
	SHA256     string `json:"sha256"`
	ContentB64 string `json:"content_b64"`
}

// JobSource describes where the runner gets the code.
type JobSource struct {
	Type  string       `json:"type"`
	Repo  string       `json:"repo,omitempty"`
	Ref   string       `json:"ref,omitempty"`
	Files []UploadFile `json:"files,omitempty"`
}

// SubmitRequest is the POST /v1/jobs body.
type SubmitRequest struct {
	Source      JobSource `json:"source"`
	Tag         string    `json:"tag,omitempty"`
	BaseVersion int       `json:"base_version,omitempty"`
}

// Job is the lean job view returned by get and list. Tag and Error are
// null when unset; Version and Manifest appear only on done jobs.
type Job struct {
	JobID    string         `json:"job_id"`
	Status   string         `json:"status"`
	Tag      *string        `json:"tag"`
	Error    *string        `json:"error"`
	Version  *int           `json:"version,omitempty"`
	Manifest map[string]any `json:"manifest,omitempty"`
}

// JobPage is one page of GET /v1/jobs.
type JobPage struct {
	Items      []Job   `json:"items"`
	NextCursor *string `json:"next_cursor"`
}

// APIError is a registry {error:{code,message}} failure.
type APIError struct {
	Status  int
	Code    string
	Message string
}

func (e *APIError) Error() string {
	if e.Code != "" {
		return fmt.Sprintf("registry %d %s: %s", e.Status, e.Code, e.Message)
	}
	return fmt.Sprintf("registry %d: %s", e.Status, e.Message)
}

// Client talks to one registry base URL, e.g. http://127.0.0.1:18714.
type Client struct {
	Base  string
	Token string
	HTTP  *http.Client
}

// New builds a client; an empty token sends no Authorization header.
func New(base, token string) *Client {
	return &Client{
		Base:  strings.TrimSuffix(base, "/"),
		Token: token,
		HTTP:  &http.Client{Timeout: 60 * time.Second},
	}
}

func (c *Client) request(ctx context.Context, method, path string, query url.Values, body any) (*http.Response, error) {
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return nil, fmt.Errorf("encoding request: %w", err)
		}
		reader = bytes.NewReader(raw)
	}
	target := c.Base + path
	if len(query) > 0 {
		target += "?" + query.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, method, target, reader)
	if err != nil {
		return nil, fmt.Errorf("building request: %w", err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if c.Token != "" {
		req.Header.Set("Authorization", "Bearer "+c.Token)
	}
	res, err := c.HTTP.Do(req)
	if err != nil {
		return nil, fmt.Errorf("requesting %s %s: %w", method, path, err)
	}
	return res, nil
}

func decode(res *http.Response, out any) error {
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, 8<<20))
	if err != nil {
		return fmt.Errorf("reading response: %w", err)
	}
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		var wrapped struct {
			Error struct {
				Code    string `json:"code"`
				Message string `json:"message"`
			} `json:"error"`
		}
		if json.Unmarshal(raw, &wrapped) == nil && wrapped.Error.Code != "" {
			return &APIError{Status: res.StatusCode, Code: wrapped.Error.Code, Message: wrapped.Error.Message}
		}
		return &APIError{Status: res.StatusCode, Message: strings.TrimSpace(string(raw))}
	}
	if out == nil {
		return nil
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return fmt.Errorf("decoding response: %w", err)
	}
	return nil
}

// SubmitJob posts a job and returns its id.
func (c *Client) SubmitJob(ctx context.Context, req SubmitRequest) (string, error) {
	res, err := c.request(ctx, http.MethodPost, "/v1/jobs", nil, req)
	if err != nil {
		return "", err
	}
	var out struct {
		JobID string `json:"job_id"`
	}
	if err := decode(res, &out); err != nil {
		return "", err
	}
	if out.JobID == "" {
		return "", fmt.Errorf("registry returned no job_id")
	}
	return out.JobID, nil
}

// GetJob fetches one job view. Public reads need no token.
func (c *Client) GetJob(ctx context.Context, id string) (*Job, error) {
	res, err := c.request(ctx, http.MethodGet, "/v1/jobs/"+id, nil, nil)
	if err != nil {
		return nil, err
	}
	var job Job
	if err := decode(res, &job); err != nil {
		return nil, err
	}
	return &job, nil
}

// ListJobs lists one page; empty filters mean unfiltered.
func (c *Client) ListJobs(ctx context.Context, tag, status, cursor string) (*JobPage, error) {
	query := url.Values{}
	if tag != "" {
		query.Set("tag", tag)
	}
	if status != "" {
		query.Set("status", status)
	}
	if cursor != "" {
		query.Set("cursor", cursor)
	}
	res, err := c.request(ctx, http.MethodGet, "/v1/jobs", query, nil)
	if err != nil {
		return nil, err
	}
	var page JobPage
	if err := decode(res, &page); err != nil {
		return nil, err
	}
	return &page, nil
}

// Health pings GET /health, the registry's only non-contract route.
func (c *Client) Health(ctx context.Context) error {
	res, err := c.request(ctx, http.MethodGet, "/health", nil, nil)
	if err != nil {
		return err
	}
	return decode(res, nil)
}
