// Package upload snapshots a local directory into an upload source.
// Caps mirror contracts/API.md: 500 files / 2 MiB total.
package upload

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Contract caps for upload sources.
const (
	MaxFiles = 500
	MaxBytes = 2 * 1024 * 1024
)

// IgnoreDirs skips version control, dependencies, build output, editor
// state, and other trees that are never skill source.
var IgnoreDirs = map[string]bool{
	".git": true, ".hg": true, ".svn": true, ".bzr": true,
	"node_modules": true, "vendor": true, ".dev": true,
	"target": true, "dist": true, "build": true, "out": true,
	".next": true, ".nuxt": true, ".turbo": true, ".parcel-cache": true,
	"__pycache__": true, ".venv": true, "venv": true, ".tox": true,
	"coverage": true, ".nyc_output": true,
	".idea": true, ".vscode": true,
}

// File is one snapshotted file with slash-separated relative path.
type File struct {
	Path    string
	SHA256  string
	Content []byte
}

func ignoredFile(name string) bool {
	if name == ".DS_Store" || name == "Thumbs.db" {
		return true
	}
	// Never sweep up secrets: .env files stay out of every snapshot.
	return name == ".env" || strings.HasPrefix(name, ".env.")
}

// Snapshot walks root and returns its files, sorted by path.
func Snapshot(root string) ([]File, error) {
	info, err := os.Stat(root)
	if err != nil {
		return nil, fmt.Errorf("reading %s: %w", root, err)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("%s is not a directory", root)
	}
	var files []File
	var total int
	err = filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		name := entry.Name()
		if entry.IsDir() {
			if path != root && IgnoreDirs[name] {
				return filepath.SkipDir
			}
			return nil
		}
		if entry.Type()&fs.ModeSymlink != 0 || !entry.Type().IsRegular() {
			return nil
		}
		if ignoredFile(name) {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		content, err := os.ReadFile(path)
		if err != nil {
			return fmt.Errorf("reading %s: %w", rel, err)
		}
		sum := sha256.Sum256(content)
		files = append(files, File{
			Path:    filepath.ToSlash(rel),
			SHA256:  hex.EncodeToString(sum[:]),
			Content: content,
		})
		total += len(content)
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("walking %s: %w", root, err)
	}
	sort.Slice(files, func(i, j int) bool { return files[i].Path < files[j].Path })
	if len(files) > MaxFiles {
		return nil, fmt.Errorf("directory holds %d files; upload capped at %d files", len(files), MaxFiles)
	}
	if total > MaxBytes {
		return nil, fmt.Errorf("directory holds %d bytes; upload capped at %d bytes total", total, MaxBytes)
	}
	if len(files) == 0 {
		return nil, fmt.Errorf("directory holds no uploadable files")
	}
	return files, nil
}
