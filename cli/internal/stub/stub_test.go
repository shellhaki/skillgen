package stub

import (
	"strings"
	"testing"
)

// Golden test: the rendered stub must match contracts/STUB.md exactly.
func TestRenderGolden(t *testing.T) {
	skill, body, err := RenderForTag("microsoft/vscode", "https://skills.example.com")
	if err != nil {
		t.Fatal(err)
	}
	if skill != "microsoft-vscode" {
		t.Fatalf("skill = %q", skill)
	}
	want := `---
name: microsoft-vscode
description: usage instructions for microsoft/vscode
---

# microsoft-vscode (skillgen stub)

This skill is served live. Fetch the current root skill, then only the
references the task needs:

https://skills.example.com/s/microsoft/vscode/latest/SKILL.md

Manifest (versions, hashes, source commit):

https://skills.example.com/s/microsoft/vscode/latest/manifest.json

One-request alternative: ` + "`https://skills.example.com/s/microsoft/vscode/latest/skill.tgz`" + `.
Private skill: send your skillgen token as ` + "`Authorization: Bearer <token>`" + `.
`
	if body != want {
		t.Fatalf("stub mismatch:\n got:\n%s\nwant:\n%s", body, want)
	}
	if !strings.HasSuffix(body, "\n") {
		t.Error("stub must end with a newline")
	}
}

func TestRenderForTagRejectsBadTag(t *testing.T) {
	if _, _, err := RenderForTag("nope", "https://x"); err == nil {
		t.Error("want error for bad tag")
	}
}
