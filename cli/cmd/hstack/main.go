// Command hstack installs skillgen skill stubs for agent harnesses.
package main

import (
	"errors"
	"fmt"
	"io"
	"os"
)

var version = "dev"

func usage(w io.Writer) {
	fmt.Fprint(w, `hstack installs skill stubs for agent harnesses.

Usage:
  hstack add <tag> [flags]   install or refresh a skill stub
  hstack version              print the version

Run 'hstack add --help' for install flags.
`)
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		usage(stderr)
		return 2
	}
	var err error
	switch args[0] {
	case "add":
		cwd, _ := os.Getwd()
		err = runAdd(stdout, stderr, cwd, args[1:])
	case "version":
		if len(args) != 1 {
			err = errors.New("version takes no arguments")
			break
		}
		fmt.Fprintln(stdout, "hstack", version)
	case "help", "-h", "--help":
		usage(stdout)
		return 0
	case "-v", "--version":
		fmt.Fprintln(stdout, "hstack", version)
		return 0
	default:
		err = fmt.Errorf("unknown command %q", args[0])
	}
	if err == nil {
		return 0
	}
	var usage *usageErr
	if errors.As(err, &usage) {
		fmt.Fprintln(stderr, "hstack:", usage.err)
		return 2
	}
	fmt.Fprintln(stderr, "hstack: error:", err)
	return 1
}

type usageErr struct{ err error }

func (e *usageErr) Error() string { return e.err.Error() }
