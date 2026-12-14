package manifest

import (
	"strings"
	"testing"
	"time"
)

func testInput() Input {
	return Input{
		Tag:          "acme/demo",
		SourceRepo:   "acme/demo",
		SourceCommit: "abc123",
		GeneratedAt:  time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC),
		Model:        "muse-ember-1.1",
		SkillFiles: map[string]string{
			"SKILL.md":       "# demo\n\nSee [ref](refs/a.md).\n",
			"refs/a.md":      "# a\n",
			"refs/nested.md": "# nested\n",
		},
	}
}

func TestBuildAndVerify(t *testing.T) {
	out, err := Build(testInput())
	if err != nil {
		t.Fatal(err)
	}
	if out.Manifest.Skill != "demo" {
		t.Fatalf("skill name = %q, want demo", out.Manifest.Skill)
	}
	if out.Manifest.Entry != "SKILL.md" || out.Manifest.Bundle != "skill.tgz" {
		t.Fatalf("entry/bundle = %q/%q", out.Manifest.Entry, out.Manifest.Bundle)
	}
	if got := len(out.Manifest.Files); got != 5 { // 3 skill + manifest + bundle
		t.Fatalf("files[] = %d rows, want 5", got)
	}
	for _, e := range out.Manifest.Files {
		if e.SHA256 == "" || len(e.SHA256) != 64 {
			t.Fatalf("entry %q has bad sha %q", e.Path, e.SHA256)
		}
	}
	if err := Verify(out.Manifest, out.Files); err != nil {
		t.Fatalf("Verify(self): %v", err)
	}
	// Tamper with one byte: verification must fail.
	bad := map[string][]byte{}
	for k, v := range out.Files {
		cp := append([]byte(nil), v...)
		bad[k] = cp
	}
	bad["refs/a.md"][0] ^= 0xff
	if err := Verify(out.Manifest, bad); err == nil {
		t.Fatal("Verify(tampered) passed, want failure")
	}
}

func TestBuildDeterministic(t *testing.T) {
	a, err := Build(testInput())
	if err != nil {
		t.Fatal(err)
	}
	b, err := Build(testInput())
	if err != nil {
		t.Fatal(err)
	}
	if SHA256Hex(a.Files["skill.tgz"]) != SHA256Hex(b.Files["skill.tgz"]) {
		t.Fatal("identical inputs produced different bundles")
	}
	if string(a.ManifestJSON) != string(b.ManifestJSON) {
		t.Fatal("identical inputs produced different manifests")
	}
}

func TestBuildRequiresSkillMD(t *testing.T) {
	in := testInput()
	delete(in.SkillFiles, "SKILL.md")
	if _, err := Build(in); err == nil {
		t.Fatal("expected error for missing SKILL.md")
	}
	in = testInput()
	in.Tag = ""
	if _, err := Build(in); err == nil {
		t.Fatal("expected error for missing tag")
	}
}

func TestRewriteLinksToVersioned(t *testing.T) {
	files := map[string]string{
		"SKILL.md": "# d\n\nSee [a](refs/a.md) and [b](./refs/b.md).\n\nAbs [x](https://example.com/y) anchor [z](#top) mail [m](mailto:a@b.c) stay.\n",
	}
	got := RewriteLinksToVersioned(files, "https://cdn.skillgen.dev", "acme/demo", 7)
	root := got["SKILL.md"]
	if !strings.Contains(root, "https://cdn.skillgen.dev/s/acme/demo/v:7/refs/a.md") {
		t.Fatalf("relative link not pinned:\n%s", root)
	}
	if !strings.Contains(root, "https://cdn.skillgen.dev/s/acme/demo/v:7/refs/b.md") {
		t.Fatalf("./ link not pinned:\n%s", root)
	}
	for _, keep := range []string{"https://example.com/y", "(#top)", "mailto:a@b.c"} {
		if !strings.Contains(root, keep) {
			t.Fatalf("expected passthrough of %q:\n%s", keep, root)
		}
	}
	// Drafts (version 0) keep relative links.
	draft := RewriteLinksToVersioned(files, "https://cdn.skillgen.dev", "acme/demo", 0)
	if !strings.Contains(draft["SKILL.md"], "(refs/a.md)") {
		t.Fatalf("draft should keep relative links:\n%s", draft["SKILL.md"])
	}
}
