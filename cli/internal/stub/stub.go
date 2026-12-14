// Package stub renders the installed skill stub.
// The format is frozen by contracts/STUB.md: frontmatter plus live URLs,
// never skill content.
package stub

import (
	"fmt"

	"github.com/shellhaki/skillgen/cli/internal/tag"
)

// Description returns the broad, stable routing description for a tag.
func Description(tagName string) string {
	return fmt.Sprintf("usage instructions for %s", tagName)
}

// Render builds the stub SKILL.md for an installed skill. The tag must
// already be normalized; the delivery base has no trailing slash.
func Render(skill, tagName, deliveryBase string) string {
	root := deliveryBase + "/s/" + tagName + "/latest/SKILL.md"
	manifest := deliveryBase + "/s/" + tagName + "/latest/manifest.json"
	bundle := deliveryBase + "/s/" + tagName + "/latest/skill.tgz"
	return fmt.Sprintf(`---
name: %s
description: %s
---

# %s (skillgen stub)

This skill is served live. Fetch the current root skill, then only the
references the task needs:

%s

Manifest (versions, hashes, source commit):

%s

One-request alternative: `+"`%s`"+`.
Private skill: send your skillgen token as `+"`Authorization: Bearer <token>`"+`.
`, skill, Description(tagName), skill, root, manifest, bundle)
}

// FileName is the stub file name inside the skill folder.
const FileName = "SKILL.md"

// RenderForTag validates the tag, derives the skill name, and renders.
func RenderForTag(rawTag, deliveryBase string) (skill, body string, err error) {
	normalized, err := tag.Normalize(rawTag)
	if err != nil {
		return "", "", err
	}
	skill, err = tag.SkillName(normalized)
	if err != nil {
		return "", "", err
	}
	return skill, Render(skill, normalized, deliveryBase), nil
}
