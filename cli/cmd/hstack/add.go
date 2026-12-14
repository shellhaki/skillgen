package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/shellhaki/skillgen/cli/internal/agents"
	"github.com/shellhaki/skillgen/cli/internal/config"
	"github.com/shellhaki/skillgen/cli/internal/flagx"
	"github.com/shellhaki/skillgen/cli/internal/stub"
)

func runAdd(stdout, stderr io.Writer, cwd string, args []string) error {
	return runAddWithEnv(stdout, stderr, cwd, agents.DefaultEnv(), args)
}

func runAddWithEnv(stdout, stderr io.Writer, cwd string, env agents.Env, args []string) error {
	fs := flag.NewFlagSet("add", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var global bool
	var agentID, delivery string
	fs.BoolVar(&global, "global", false, "install once for all projects")
	fs.BoolVar(&global, "g", false, "install once for all projects")
	fs.StringVar(&agentID, "agent", "auto", "agent harness: auto or "+strings.Join(agents.SortedIDs(), ", "))
	fs.StringVar(&delivery, "delivery-base-url", "", "delivery base URL")
	printUsage := func(w io.Writer) {
		fmt.Fprint(w, "Usage: hstack add <tag> [--global] [--agent ID]\n\nFlags:\n")
		fs.SetOutput(w)
		fs.PrintDefaults()
	}
	fs.Usage = func() { printUsage(stderr) }
	pos, err := flagx.Parse(fs, args)
	if err != nil {
		if errors.Is(err, flagx.ErrHelp) {
			printUsage(stdout)
			return nil
		}
		return &usageErr{err: err}
	}
	if len(pos) != 1 {
		return &usageErr{err: fmt.Errorf("want exactly one <tag> argument")}
	}

	skill, body, err := stub.RenderForTag(pos[0], config.DeliveryBase(delivery))
	if err != nil {
		return &usageErr{err: err}
	}

	var agent *agents.Agent
	if agentID == "auto" {
		var root string
		agent, root = agents.Detect(cwd, env)
		cwd = root
	} else {
		agent, err = agents.ByID(agentID)
		if err != nil {
			return &usageErr{err: err}
		}
	}
	dir := agent.InstallDir(global, cwd, env, skill)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("creating %s: %w", dir, err)
	}
	path := filepath.Join(dir, stub.FileName)
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		return fmt.Errorf("writing %s: %w", path, err)
	}
	scope := "project-local"
	if global {
		scope = "global"
	}
	fmt.Fprintf(stdout, "installed %s stub (%s) at %s\n", skill, scope, path)
	return nil
}
