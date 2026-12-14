// Package agents owns the per-harness skill install paths and the
// detection order used by `hstack add`. Paths were researched against
// vendor docs in December 2026; the table lives in cli/README.md.
package agents

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Env carries the home-derived locations detection needs.
type Env struct {
	Home      string
	CodexHome string // $CODEX_HOME/skills, else ~/.codex/skills
	XDGConfig string // $XDG_CONFIG_HOME, else ~/.config
}

// DefaultEnv reads the process environment.
func DefaultEnv() Env {
	home, _ := os.UserHomeDir()
	codex := os.Getenv("CODEX_HOME")
	if codex == "" && home != "" {
		codex = filepath.Join(home, ".codex")
	}
	xdg := os.Getenv("XDG_CONFIG_HOME")
	if xdg == "" && home != "" {
		xdg = filepath.Join(home, ".config")
	}
	return Env{Home: home, CodexHome: codex, XDGConfig: xdg}
}

// Agent is one harness hstack can install a stub for.
type Agent struct {
	ID string
	// Markers are project files/dirs (relative to a candidate root) that
	// select this agent during auto-detection.
	Markers []string
	// ProjectSubdir is the skills dir relative to the project root.
	ProjectSubdir string
	// GlobalSubdir is the skills dir relative to home, unless GlobalEnv
	// names an env-derived base that replaces it.
	GlobalSubdir string
	// GlobalEnv selects the env-derived global base: "codex", "xdg", or "".
	GlobalEnv string
}

// All lists every known agent in detection priority order.
func All() []Agent {
	return []Agent{
		{ID: "claude", Markers: []string{".claude"}, ProjectSubdir: ".claude/skills", GlobalSubdir: ".claude/skills"},
		{ID: "cursor", Markers: []string{".cursor", ".muserules"}, ProjectSubdir: ".cursor/skills", GlobalSubdir: ".cursor/skills"},
		{ID: "codex", Markers: []string{".codex"}, ProjectSubdir: ".agents/skills", GlobalEnv: "codex"},
		{ID: "opencode", Markers: []string{".opencode", "opencode.json", "opencode.jsonc"}, ProjectSubdir: ".opencode/skills", GlobalEnv: "xdg-opencode"},
		{ID: "gemini", Markers: []string{".gemini"}, ProjectSubdir: ".gemini/skills", GlobalSubdir: ".gemini/skills"},
		{ID: "copilot", Markers: []string{".github"}, ProjectSubdir: ".github/skills", GlobalSubdir: ".copilot/skills"},
		{ID: "agents", Markers: []string{".agents"}, ProjectSubdir: ".agents/skills", GlobalSubdir: ".agents/skills"},
	}
}

// IDs returns the valid --agent values plus auto.
func IDs() []string {
	ids := []string{"auto"}
	for _, a := range All() {
		ids = append(ids, a.ID)
	}
	return ids
}

// ByID finds an agent by id.
func ByID(id string) (*Agent, error) {
	for _, a := range All() {
		if a.ID == id {
			agent := a
			return &agent, nil
		}
	}
	return nil, fmt.Errorf("unknown agent %q; want one of %s", id, strings.Join(IDs(), ", "))
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// Detect picks the agent for cwd: the nearest ancestor level holding a
// marker wins, markers in priority order within a level; then home-level
// config signals; else the neutral agents fallback with root cwd.
func Detect(cwd string, env Env) (*Agent, string) {
	agents := All()
	dir, err := filepath.Abs(cwd)
	if err != nil {
		dir = cwd
	}
	for {
		for i := range agents {
			for _, marker := range agents[i].Markers {
				if exists(filepath.Join(dir, marker)) {
					agent := agents[i]
					return &agent, dir
				}
			}
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	if env.Home != "" {
		for i := range agents {
			if homeSignal(agents[i], env) {
				agent := agents[i]
				return &agent, cwd
			}
		}
	}
	agent := agents[len(agents)-1] // agents fallback
	return &agent, cwd
}

func homeSignal(a Agent, env Env) bool {
	switch a.ID {
	case "codex":
		return env.CodexHome != "" && exists(filepath.Join(env.CodexHome, "skills"))
	case "opencode":
		return env.XDGConfig != "" && exists(filepath.Join(env.XDGConfig, "opencode"))
	case "cursor":
		return exists(filepath.Join(env.Home, ".cursor"))
	case "claude":
		return exists(filepath.Join(env.Home, ".claude"))
	case "gemini":
		return exists(filepath.Join(env.Home, ".gemini"))
	case "copilot":
		return exists(filepath.Join(env.Home, ".copilot"))
	case "agents":
		return exists(filepath.Join(env.Home, ".agents", "skills"))
	}
	return false
}

// InstallDir returns the skill folder for an install: project-local under
// root, or global under home. The skill name is the folder name.
func (a *Agent) InstallDir(global bool, root string, env Env, skill string) string {
	if !global {
		return filepath.Join(root, filepath.FromSlash(a.ProjectSubdir), skill)
	}
	switch a.GlobalEnv {
	case "codex":
		return filepath.Join(env.CodexHome, "skills", skill)
	case "xdg-opencode":
		return filepath.Join(env.XDGConfig, "opencode", "skills", skill)
	default:
		return filepath.Join(env.Home, filepath.FromSlash(a.GlobalSubdir), skill)
	}
}

// SortedIDs lists agent ids alphabetically for help text.
func SortedIDs() []string {
	ids := IDs()[1:]
	sort.Strings(ids)
	return ids
}
