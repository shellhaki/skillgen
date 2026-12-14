// Package ember runs the Muse Ember tool-loop agent that turns a source
// snapshot into skill files. The loop only ever touches the repo through the
// sandbox boundary (a FileView), so the model never sees the runner host.
package ember

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"
	"time"
)

// FileView exposes repo files inside the sandbox boundary to the agent loop.
type FileView interface {
	// List returns repo-relative paths, sorted, optionally capped.
	List(ctx context.Context) ([]string, error)
	// Read returns one file's content (UTF-8 text expected).
	Read(ctx context.Context, path string) (string, error)
}

// Request is one generation task.
type Request struct {
	Tag         string
	SourceRepo  string
	SourceRef   string
	BaseVersion int
	Changed     []string // diff-only allowlist; empty = full scan
	PrevRoot    string   // previous SKILL.md for update jobs (may be "")
	Budgets     Budgets
}

// Budgets are per-run cost guards enforced inside the loop.
type Budgets struct {
	MaxInputTokens  int
	MaxOutputTokens int
	MaxToolSteps    int
}

// Result is the generated skill: path -> content, SKILL.md required.
type Result struct {
	Files        map[string]string
	InputTokens  int
	OutputTokens int
	ToolSteps    int
	Model        string
}

// Agent generates a skill from a sandbox file view.
type Agent interface {
	Generate(ctx context.Context, view FileView, req Request) (*Result, error)
}

// EstimateTokens approximates tokens as ~4 chars each (conservative,
// tokenizer-independent ceiling used only for budget enforcement).
func EstimateTokens(s string) int { return len(s)/4 + 1 }

// --- fixture agent (dry-run, tests) ---

// FixtureAgent generates a deterministic skill without network calls.
// Update jobs (Changed non-empty) only read allowlisted files plus the
// previous root, honouring the diff-only contract.
type FixtureAgent struct{ Model string }

// Generate implements Agent.
func (FixtureAgent) Generate(ctx context.Context, view FileView, req Request) (*Result, error) {
	names, err := view.List(ctx)
	if err != nil {
		return nil, err
	}
	allow := map[string]bool{}
	if len(req.Changed) > 0 {
		for _, c := range req.Changed {
			allow[c] = true
		}
	}
	inTok, steps := 0, 0
	var sample strings.Builder
	count := 0
	for _, n := range names {
		if len(allow) > 0 && !allow[n] {
			continue
		}
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		content, err := view.Read(ctx, n)
		if err != nil {
			continue // unreadable files are skipped, like binary blobs
		}
		steps++
		if steps > req.Budgets.MaxToolSteps && req.Budgets.MaxToolSteps > 0 {
			return nil, fmt.Errorf("ember fixture: tool-step budget exceeded")
		}
		inTok += EstimateTokens(content)
		if inTok > req.Budgets.MaxInputTokens && req.Budgets.MaxInputTokens > 0 {
			return nil, fmt.Errorf("ember fixture: input-token budget exceeded")
		}
		if count < 5 {
			fmt.Fprintf(&sample, "\n### %s\n\n```\n%s\n```\n", n, truncate(content, 800))
			count++
		}
	}
	scope := "full scan"
	if len(req.Changed) > 0 {
		scope = fmt.Sprintf("diff-only update of %d file(s) onto v%d", len(req.Changed), req.BaseVersion)
	}
	root := fmt.Sprintf(`# %s

> Fixture skill generated without model calls (dry-run). Source %s.
> Scope: %s.

## Overview

This is a deterministic placeholder so the runner pipeline (provision,
scan, generate, publish, destroy) can be exercised end to end with no
credentials. A live run replaces this file with Muse Ember output.

## Seen files

%s
`, req.Tag, describe(req), scope, sample.String())
	outTok := EstimateTokens(root)
	if req.Budgets.MaxOutputTokens > 0 && outTok > req.Budgets.MaxOutputTokens {
		return nil, fmt.Errorf("ember fixture: output-token budget exceeded")
	}
	return &Result{
		Files:        map[string]string{"SKILL.md": root},
		InputTokens:  inTok,
		OutputTokens: outTok,
		ToolSteps:    steps,
		Model:        "fixture/0",
	}, nil
}

func describe(r Request) string {
	if r.SourceRepo != "" {
		if r.SourceRef != "" {
			return r.SourceRepo + "@" + r.SourceRef
		}
		return r.SourceRepo
	}
	return "upload snapshot"
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "\n…(truncated)"
}

// --- live agent (Meta Model API tool loop) ---

// LiveAgent calls the Meta Model API with a small file toolset. The loop
// runs until the model emits the skill files tool call, the budgets run
// out, or the context is cancelled.
type LiveAgent struct {
	BaseURL string
	APIKey  string
	Model   string
	HTTP    *http.Client
}

// NewLive builds a live agent; httpClient may be nil for the default.
func NewLive(baseURL, apiKey, model string, httpClient *http.Client) *LiveAgent {
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 120 * time.Second}
	}
	return &LiveAgent{BaseURL: baseURL, APIKey: apiKey, Model: model, HTTP: httpClient}
}

type chatMsg struct {
	Role       string         `json:"role"`
	Content    string         `json:"content,omitempty"`
	ToolCalls  []chatToolCall `json:"tool_calls,omitempty"`
	ToolCallID string         `json:"tool_call_id,omitempty"`
}

type chatToolCall struct {
	ID       string `json:"id"`
	Type     string `json:"type"`
	Function struct {
		Name      string `json:"name"`
		Arguments string `json:"arguments"`
	} `json:"function"`
}

type chatReq struct {
	Model       string     `json:"model"`
	Messages    []chatMsg  `json:"messages"`
	Tools       []chatTool `json:"tools"`
	ToolChoice  string     `json:"tool_choice,omitempty"`
	MaxTokens   int        `json:"max_tokens,omitempty"`
	Temperature float64    `json:"temperature"`
}

type chatTool struct {
	Type     string `json:"type"`
	Function struct {
		Name        string `json:"name"`
		Description string `json:"description"`
		Parameters  any    `json:"parameters"`
	} `json:"function"`
}

type chatResp struct {
	Choices []struct {
		Message chatMsg `json:"message"`
	} `json:"choices"`
	Usage struct {
		InputTokens  int `json:"prompt_tokens"`
		OutputTokens int `json:"completion_tokens"`
	} `json:"usage"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error,omitempty"`
}

func liveTools() []chatTool {
	mk := func(name, desc string, params any) chatTool {
		var t chatTool
		t.Type = "function"
		t.Function.Name = name
		t.Function.Description = desc
		t.Function.Parameters = params
		return t
	}
	obj := func(props map[string]any, req []string) map[string]any {
		return map[string]any{"type": "object", "properties": props, "required": req}
	}
	str := map[string]any{"type": "string"}
	return []chatTool{
		mk("list_files", "List repo-relative file paths in the sandbox.",
			obj(map[string]any{}, nil)),
		mk("read_file", "Read one repo file as text.",
			obj(map[string]any{"path": str}, []string{"path"})),
		mk("write_skill", "Publish the finished skill files (SKILL.md required).",
			obj(map[string]any{
				"files": map[string]any{
					"type":                 "object",
					"description":          "path -> markdown content",
					"additionalProperties": str,
				},
			}, []string{"files"})),
	}
}

// Generate implements Agent via the chat-completions tool loop.
func (a *LiveAgent) Generate(ctx context.Context, view FileView, req Request) (*Result, error) {
	system := "You turn a codebase into a concise agent skill. " +
		"Use list_files/read_file to study the repo inside the sandbox, then call " +
		"write_skill once with the finished files. SKILL.md is required at the root; " +
		"keep references as relative links (the publisher rewrites them to versioned URLs). " +
		"Never invent APIs you did not read."
	user := fmt.Sprintf("Skill tag: %s\nSource: %s\n", req.Tag, describe(req))
	if len(req.Changed) > 0 {
		user += fmt.Sprintf("This is a diff-only update onto v%d. Only these files changed:\n- %s\n"+
			"Review only those files (plus the previous root below) and carry everything else forward.\n",
			req.BaseVersion, strings.Join(req.Changed, "\n- "))
		if req.PrevRoot != "" {
			user += "\nPrevious SKILL.md:\n" + truncate(req.PrevRoot, 6000) + "\n"
		}
	}
	msgs := []chatMsg{{Role: "system", Content: system}, {Role: "user", Content: user}}
	inTok, outTok, steps := 0, 0, 0
	maxSteps := req.Budgets.MaxToolSteps
	if maxSteps <= 0 {
		maxSteps = 120
	}
	for {
		if steps >= maxSteps {
			return nil, fmt.Errorf("ember: tool-step budget (%d) exceeded", maxSteps)
		}
		resp, err := a.chat(ctx, msgs, req.Budgets.MaxOutputTokens)
		if err != nil {
			return nil, err
		}
		if len(resp.Choices) == 0 {
			return nil, fmt.Errorf("ember: empty model response")
		}
		m := resp.Choices[0].Message
		inTok += resp.Usage.InputTokens
		outTok += resp.Usage.OutputTokens
		if req.Budgets.MaxInputTokens > 0 && inTok > req.Budgets.MaxInputTokens {
			return nil, fmt.Errorf("ember: input-token budget (%d) exceeded", req.Budgets.MaxInputTokens)
		}
		if req.Budgets.MaxOutputTokens > 0 && outTok > req.Budgets.MaxOutputTokens {
			return nil, fmt.Errorf("ember: output-token budget (%d) exceeded", req.Budgets.MaxOutputTokens)
		}
		msgs = append(msgs, m)
		if len(m.ToolCalls) == 0 {
			return nil, fmt.Errorf("ember: model stopped without write_skill; last text: %s", truncate(m.Content, 300))
		}
		done := false
		var files map[string]string
		for _, tc := range m.ToolCalls {
			steps++
			out, finish, f, err := a.execTool(ctx, view, req, tc)
			if err != nil {
				return nil, err
			}
			msgs = append(msgs, chatMsg{Role: "tool", ToolCallID: tc.ID, Content: out})
			if finish {
				done, files = true, f
			}
		}
		if done {
			if _, ok := files["SKILL.md"]; !ok {
				return nil, fmt.Errorf("ember: write_skill omitted required SKILL.md")
			}
			return &Result{Files: files, InputTokens: inTok, OutputTokens: outTok, ToolSteps: steps, Model: a.Model}, nil
		}
	}
}

func (a *LiveAgent) execTool(ctx context.Context, view FileView, req Request, tc chatToolCall) (string, bool, map[string]string, error) {
	switch tc.Function.Name {
	case "list_files":
		names, err := view.List(ctx)
		if err != nil {
			return "", false, nil, err
		}
		if len(req.Changed) > 0 {
			allow := map[string]bool{}
			for _, c := range req.Changed {
				allow[c] = true
			}
			var filt []string
			for _, n := range names {
				if allow[n] {
					filt = append(filt, n)
				}
			}
			names = filt
		}
		sort.Strings(names)
		if len(names) > 2000 {
			names = names[:2000]
		}
		return strings.Join(names, "\n"), false, nil, nil
	case "read_file":
		var args struct {
			Path string `json:"path"`
		}
		if err := json.Unmarshal([]byte(tc.Function.Arguments), &args); err != nil {
			return "invalid arguments", false, nil, nil
		}
		if len(req.Changed) > 0 {
			ok := false
			for _, c := range req.Changed {
				if c == args.Path {
					ok = true
					break
				}
			}
			if !ok {
				return "denied: diff-only job, file not in changed list", false, nil, nil
			}
		}
		content, err := view.Read(ctx, args.Path)
		if err != nil {
			return "read error: " + err.Error(), false, nil, nil
		}
		return truncate(content, 12_000), false, nil, nil
	case "write_skill":
		var args struct {
			Files map[string]string `json:"files"`
		}
		if err := json.Unmarshal([]byte(tc.Function.Arguments), &args); err != nil {
			return "invalid arguments", false, nil, nil
		}
		if len(args.Files) == 0 || len(args.Files) > 100 {
			return "write 1..100 files", false, nil, nil
		}
		return "accepted", true, args.Files, nil
	default:
		return "unknown tool", false, nil, nil
	}
}

func (a *LiveAgent) chat(ctx context.Context, msgs []chatMsg, maxOut int) (*chatResp, error) {
	body, _ := json.Marshal(chatReq{
		Model: a.Model, Messages: msgs, Tools: liveTools(),
		MaxTokens: maxOut, Temperature: 0.2,
	})
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost,
		strings.TrimSuffix(a.BaseURL, "/")+"/chat/completions", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+a.APIKey)
	resp, err := a.HTTP.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("ember: request: %w", err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("ember: status %d: %s", resp.StatusCode, truncate(string(data), 500))
	}
	var cr chatResp
	if err := json.Unmarshal(data, &cr); err != nil {
		return nil, fmt.Errorf("ember: decode: %w", err)
	}
	if cr.Error != nil {
		return nil, fmt.Errorf("ember: api error: %s", cr.Error.Message)
	}
	return &cr, nil
}
