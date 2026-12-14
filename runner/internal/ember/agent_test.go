package ember

import (
	"context"
	"strings"
	"testing"
)

type mapView struct{ files map[string]string }

func (v mapView) List(ctx context.Context) ([]string, error) {
	var out []string
	for n := range v.files {
		out = append(out, n)
	}
	return out, nil
}

func (v mapView) Read(ctx context.Context, path string) (string, error) {
	return v.files[path], nil
}

func TestFixtureFullScan(t *testing.T) {
	view := mapView{map[string]string{
		"README.md": "# hi",
		"a.go":      "package a",
	}}
	res, err := FixtureAgent{}.Generate(context.Background(), view, Request{
		Tag: "local/x", Budgets: Budgets{MaxInputTokens: 10000, MaxOutputTokens: 10000, MaxToolSteps: 10},
	})
	if err != nil {
		t.Fatal(err)
	}
	root := res.Files["SKILL.md"]
	if !strings.Contains(root, "full scan") {
		t.Fatalf("expected full-scan scope, got:\n%s", root)
	}
	if res.ToolSteps != 2 {
		t.Fatalf("steps = %d, want 2", res.ToolSteps)
	}
}

func TestFixtureDiffOnly(t *testing.T) {
	view := mapView{map[string]string{
		"a.go": "package a",
		"b.go": "package b",
		"c.go": "package c",
	}}
	res, err := FixtureAgent{}.Generate(context.Background(), view, Request{
		Tag: "local/x", BaseVersion: 3, Changed: []string{"b.go"},
		Budgets: Budgets{MaxInputTokens: 10000, MaxOutputTokens: 10000, MaxToolSteps: 10},
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.ToolSteps != 1 {
		t.Fatalf("diff-only read %d files, want 1", res.ToolSteps)
	}
	if !strings.Contains(res.Files["SKILL.md"], "diff-only") {
		t.Fatalf("expected diff-only scope:\n%s", res.Files["SKILL.md"])
	}
}

func TestFixtureBudgetsEnforced(t *testing.T) {
	view := mapView{map[string]string{"big": strings.Repeat("x", 100_000)}}
	_, err := FixtureAgent{}.Generate(context.Background(), view, Request{
		Tag:     "local/x",
		Budgets: Budgets{MaxInputTokens: 10, MaxOutputTokens: 10000, MaxToolSteps: 10},
	})
	if err == nil || !strings.Contains(err.Error(), "input-token") {
		t.Fatalf("expected input-token error, got %v", err)
	}
	_, err = FixtureAgent{}.Generate(context.Background(), view, Request{
		Tag:     "local/x",
		Budgets: Budgets{MaxInputTokens: 100000, MaxOutputTokens: 100000, MaxToolSteps: 0},
	})
	if err != nil {
		t.Fatalf("zero MaxToolSteps should mean unbounded, got %v", err)
	}
}
