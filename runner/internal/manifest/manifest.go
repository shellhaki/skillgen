// Package manifest builds manifest.json and skill.tgz per
// contracts/MANIFEST.md: exact sha256 hashes, deterministic bundles
// (sorted entries, fixed mtime), and version-pinned link rewriting.
//
// Two hashes cannot be literally self-consistent, and this package is
// explicit about both:
//
//   - manifest.json lists itself: its entry hash covers the manifest bytes
//     with that entry's own sha256 field blanked. Verify re-applies the
//     same rule, so the check is exact.
//   - skill.tgz contains manifest.json, so no in-manifest hash can equal
//     the hash of the bundle that embeds it. The in-manifest bundle entry
//     is the builder's preliminary value (hash of the bundle built from the
//     pre-bundle manifest); the registry treats it as a listing entry and
//     stores the uploaded bundle bytes verbatim as authoritative
//     (registry/README.md "Bundle-hash exception").
package manifest

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"
)

// fixedMtime makes bundles deterministic: identical inputs hash identically.
var fixedMtime = time.Unix(0, 0).UTC()

// FileEntry is one files[] row.
type FileEntry struct {
	Path   string `json:"path"`
	Size   int64  `json:"size"`
	SHA256 string `json:"sha256"`
}

// Manifest mirrors contracts/MANIFEST.md manifest.json.
type Manifest struct {
	Skill        string      `json:"skill"`
	Tag          string      `json:"tag"`
	Version      int         `json:"version"`
	SourceRepo   string      `json:"source_repo,omitempty"`
	SourceCommit string      `json:"source_commit,omitempty"`
	GeneratedAt  string      `json:"generated_at"`
	Generator    Generator   `json:"generator"`
	Entry        string      `json:"entry"`
	Bundle       string      `json:"bundle"`
	Files        []FileEntry `json:"files"`
}

// Generator records what produced the skill.
type Generator struct {
	Model  string `json:"model"`
	Runner string `json:"runner"`
}

// Input gathers everything needed to build one skill version.
type Input struct {
	Skill        string
	Tag          string
	Version      int // 0 = draft; the registry assigns the real version
	SourceRepo   string
	SourceCommit string
	GeneratedAt  time.Time
	Model        string
	Runner       string
	// SkillFiles are the agent-produced files (SKILL.md + references).
	SkillFiles map[string]string
}

// Output is the built skill: manifest bytes plus every publishable file.
type Output struct {
	ManifestJSON []byte
	Manifest     Manifest
	// Files maps publish path -> bytes, including manifest.json and skill.tgz.
	Files map[string][]byte
}

// SHA256Hex hashes exact bytes to lowercase hex.
func SHA256Hex(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func skillName(tag string) string {
	if i := strings.LastIndex(tag, "/"); i >= 0 {
		return tag[i+1:]
	}
	return tag
}

// Build assembles manifest.json and the deterministic skill.tgz.
func Build(in Input) (*Output, error) {
	if _, ok := in.SkillFiles["SKILL.md"]; !ok {
		return nil, fmt.Errorf("manifest: SKILL.md is required")
	}
	if in.Tag == "" {
		return nil, fmt.Errorf("manifest: tag is required")
	}
	skill := in.Skill
	if skill == "" {
		skill = skillName(in.Tag)
	}
	genAt := in.GeneratedAt.UTC().Format(time.RFC3339)
	runner := in.Runner
	if runner == "" {
		runner = "skillgen-runner/0.1.0"
	}
	// Exact entries for the agent-produced files.
	names := make([]string, 0, len(in.SkillFiles))
	for n := range in.SkillFiles {
		names = append(names, n)
	}
	sort.Strings(names)
	entries := make([]FileEntry, 0, len(names)+2)
	for _, n := range names {
		b := []byte(in.SkillFiles[n])
		entries = append(entries, FileEntry{Path: n, Size: int64(len(b)), SHA256: SHA256Hex(b)})
	}
	m := Manifest{
		Skill: skill, Tag: in.Tag, Version: in.Version,
		SourceRepo: in.SourceRepo, SourceCommit: in.SourceCommit,
		GeneratedAt: genAt,
		Generator:   Generator{Model: in.Model, Runner: runner},
		Entry:       "SKILL.md", Bundle: "skill.tgz",
	}
	// Placeholder bundle entry; finalized below (see package comment).
	m.Files = append(entries,
		FileEntry{Path: "manifest.json"},
		FileEntry{Path: "skill.tgz"})
	// Bundle pass first: the self hash covers the whole manifest including the
	// bundle entry, so the preliminary bundle hash must be in place before
	// the self hash is computed. tgz1 embeds a placeholder manifest; only its
	// hash is kept (see package comment).
	blank, _ := json.Marshal(m)
	tgz1, err := buildTGZ(in.SkillFiles, blank)
	if err != nil {
		return nil, err
	}
	bi := indexOf(m.Files, "skill.tgz")
	m.Files[bi].Size = int64(len(tgz1))
	m.Files[bi].SHA256 = SHA256Hex(tgz1)
	// Self-hash pass over the canonical blanked form (self size+hash zeroed,
	// so neither disturbs the hash once set).
	blankFinal, _ := json.Marshal(canonicalBlank(m))
	mi := indexOf(m.Files, "manifest.json")
	m.Files[mi].SHA256 = SHA256Hex(blankFinal)
	// Stabilize the self size field: writing the length changes the length
	// when the digit count shifts, so iterate to a fixed point.
	var storedFinal []byte
	for range 5 {
		storedFinal, _ = json.MarshalIndent(m, "", "  ")
		storedFinal = append(storedFinal, '\n')
		if m.Files[mi].Size == int64(len(storedFinal)) {
			break
		}
		m.Files[mi].Size = int64(len(storedFinal))
	}
	storedFinal, _ = json.MarshalIndent(m, "", "  ")
	storedFinal = append(storedFinal, '\n')
	// Final bundle embeds the final manifest bytes.
	tgzFinal, err := buildTGZ(in.SkillFiles, storedFinal)
	if err != nil {
		return nil, err
	}
	files := map[string][]byte{
		"manifest.json": storedFinal,
		"skill.tgz":     tgzFinal,
	}
	for n, c := range in.SkillFiles {
		files[n] = []byte(c)
	}
	return &Output{ManifestJSON: storedFinal, Manifest: m, Files: files}, nil
}

func indexOf(entries []FileEntry, path string) int {
	for i := range entries {
		if entries[i].Path == path {
			return i
		}
	}
	return -1
}

// canonicalBlank returns the manifest with its self entry zeroed, the form
// the self hash covers.
func canonicalBlank(m Manifest) Manifest {
	out := m
	out.Files = append([]FileEntry(nil), m.Files...)
	if i := indexOf(out.Files, "manifest.json"); i >= 0 {
		out.Files[i].SHA256 = ""
		out.Files[i].Size = 0
	}
	return out
}

// Verify checks every files[] hash against content, applying the documented
// self-hash rule for manifest.json and skipping the preliminary bundle entry
// (verified out-of-band against the shipped bytes instead).
func Verify(m Manifest, files map[string][]byte) error {
	for _, e := range m.Files {
		b, ok := files[e.Path]
		if !ok {
			return fmt.Errorf("manifest: missing file %q", e.Path)
		}
		if e.Path == "skill.tgz" {
			continue // preliminary value; see package comment
		}
		if e.Path == "manifest.json" {
			if int64(len(b)) != e.Size {
				return fmt.Errorf("manifest: manifest.json size %d != %d", len(b), e.Size)
			}
			blank, _ := json.Marshal(canonicalBlank(m))
			if SHA256Hex(blank) != e.SHA256 {
				return fmt.Errorf("manifest: manifest.json self-hash mismatch")
			}
			continue
		}
		if int64(len(b)) != e.Size {
			return fmt.Errorf("manifest: %q size %d != %d", e.Path, len(b), e.Size)
		}
		if SHA256Hex(b) != e.SHA256 {
			return fmt.Errorf("manifest: %q hash mismatch", e.Path)
		}
	}
	return nil
}

// buildTGZ tars the skill deterministically: sorted names, fixed mtime,
// fixed uid/gid/mode, then gzip.
func buildTGZ(skillFiles map[string]string, manifestJSON []byte) ([]byte, error) {
	names := make([]string, 0, len(skillFiles)+1)
	for n := range skillFiles {
		names = append(names, n)
	}
	names = append(names, "manifest.json")
	sort.Strings(names)
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for _, n := range names {
		var body []byte
		if n == "manifest.json" {
			body = manifestJSON
		} else {
			body = []byte(skillFiles[n])
		}
		if err := tw.WriteHeader(&tar.Header{
			Typeflag: tar.TypeReg,
			Name:     n,
			Size:     int64(len(body)),
			Mode:     0o644,
			ModTime:  fixedMtime,
			Uid:      0,
			Gid:      0,
			Uname:    "",
			Gname:    "",
			Format:   tar.FormatPAX,
		}); err != nil {
			return nil, err
		}
		if _, err := tw.Write(body); err != nil {
			return nil, err
		}
	}
	if err := tw.Close(); err != nil {
		return nil, err
	}
	if err := gz.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

var mdLink = regexp.MustCompile(`\]\(([^)]+)\)`)

// RewriteLinksToVersioned pins relative markdown links in every skill file to
// absolute versioned delivery URLs so one read never mixes versions
// (contracts/MANIFEST.md "Version pinning"). Absolute URLs and anchors pass
// through untouched.
func RewriteLinksToVersioned(files map[string]string, deliveryBase, tag string, version int) map[string]string {
	if version <= 0 {
		return files // draft manifests keep relative links; publish pins them
	}
	prefix := fmt.Sprintf("%s/s/%s/v:%d/",
		strings.TrimSuffix(deliveryBase, "/"), tag, version)
	out := make(map[string]string, len(files))
	for name, content := range files {
		out[name] = mdLink.ReplaceAllStringFunc(content, func(match string) string {
			sub := mdLink.FindStringSubmatch(match)
			if len(sub) != 2 {
				return match
			}
			target := sub[1]
			if strings.HasPrefix(target, "http://") ||
				strings.HasPrefix(target, "https://") ||
				strings.HasPrefix(target, "#") ||
				strings.HasPrefix(target, "mailto:") {
				return match
			}
			return "](" + prefix + strings.TrimPrefix(target, "./") + ")"
		})
	}
	return out
}
