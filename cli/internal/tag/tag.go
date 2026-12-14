// Package tag validates skill tags and derives skill names from them.
// Rules mirror the registry's validate.ts so bad tags fail before submit.
package tag

import (
	"fmt"
	"regexp"
	"strings"
)

var tagRe = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]*/[a-z0-9][a-z0-9._-]*$`)

// Normalize lowercases and validates an <owner>/<repo> tag.
func Normalize(raw string) (string, error) {
	tag := strings.ToLower(strings.TrimSpace(raw))
	if !tagRe.MatchString(tag) {
		return "", fmt.Errorf("invalid skill tag %q; want <owner>/<repo> lowercase", raw)
	}
	if len(tag) > 200 {
		return "", fmt.Errorf("skill tag too long")
	}
	return tag, nil
}

// SlugifyLocal builds a local/<name> tag from a directory name,
// mirroring the registry's slug rules.
func SlugifyLocal(raw string) (string, error) {
	var b strings.Builder
	for _, r := range strings.ToLower(strings.TrimSpace(raw)) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9', r == '.', r == '_', r == '-':
			b.WriteRune(r)
		default:
			b.WriteRune('-')
		}
	}
	slug := strings.Trim(b.String(), "-")
	for strings.Contains(slug, "--") {
		slug = strings.ReplaceAll(slug, "--", "-")
	}
	if slug == "" {
		return "", fmt.Errorf("local skill name is empty after slugify")
	}
	return "local/" + slug, nil
}

// SkillName derives the Agent Skills folder/name for a tag: the tag with
// the slash as a hyphen, restricted to lowercase alphanumerics and single
// hyphens, at most 64 chars, matching the folder the stub installs into.
func SkillName(tag string) (string, error) {
	normalized, err := Normalize(tag)
	if err != nil {
		return "", err
	}
	name := strings.ReplaceAll(normalized, "/", "-")
	name = strings.ReplaceAll(name, ".", "-")
	name = strings.ReplaceAll(name, "_", "-")
	for strings.Contains(name, "--") {
		name = strings.ReplaceAll(name, "--", "-")
	}
	name = strings.Trim(name, "-")
	if len(name) > 64 {
		name = strings.Trim(strings.TrimSpace(name[:64]), "-")
	}
	if name == "" {
		return "", fmt.Errorf("skill name for tag %q is empty", tag)
	}
	return name, nil
}
