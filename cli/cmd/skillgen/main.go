// Command skillgen submits skill generation jobs and polls their status.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"

	"github.com/shellhaki/skillgen/cli/internal/flagx"
)

var version = "dev"

type usageError struct{ err error }

func (e *usageError) Error() string { return e.err.Error() }

func usage(stderr io.Writer) {
	fmt.Fprint(stderr, `skillgen submits generation jobs and polls their status.

Usage:
  skillgen <owner/repo|directory> [flags]   submit a job, poll to done
  skillgen jobs [job-id] [flags]             list jobs or show one job
  skillgen login [--token TOKEN]              save a token to ~/.config/skillgen/token
  skillgen logout                             delete the saved token
  skillgen status                             show token and registry status
  skillgen version                            print the version

Flags:
`)
	fmt.Fprint(stderr, "  --registry URL   registry base URL (default $REGISTRY_BASE_URL or http://127.0.0.1:18714)\n")
	fmt.Fprint(stderr, "  --token TOKEN    bearer token (default $SKILLGEN_TOKEN or the saved token)\n")
	fmt.Fprint(stderr, "\nRun 'skillgen <command> --help' for command flags.\n")
}

func main() {
	os.Exit(run(context.Background(), os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

func run(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	ctx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stop()

	if len(args) == 0 {
		usage(stderr)
		return 2
	}
	var err error
	switch args[0] {
	case "jobs":
		err = runJobs(ctx, stdout, stderr, args[1:])
	case "login":
		err = runLogin(stdout, stderr, stdin, args[1:])
	case "logout":
		err = runLogout(stdout, stderr, args[1:])
	case "status":
		err = runStatus(ctx, stdout, stderr, args[1:])
	case "version":
		err = runVersion(stdout, stderr, args[1:])
	case "help", "-h", "--help":
		usage(stdout)
		return 0
	default:
		if args[0] == "-v" || args[0] == "--version" {
			fmt.Fprintln(stdout, "skillgen", version)
			return 0
		}
		err = runSubmit(ctx, stdout, stderr, args)
	}
	if err == nil {
		return 0
	}
	if errors.Is(err, errHelpShown) {
		return 0
	}
	var usage *usageError
	if errors.As(err, &usage) {
		fmt.Fprintln(stderr, "skillgen:", usage.err)
		return 2
	}
	fmt.Fprintln(stderr, "skillgen: error:", err)
	return 1
}

func newFlagSet(name string) *flag.FlagSet {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	return fs
}

var errHelpShown = errors.New("help shown")

func parseFlags(fs *flag.FlagSet, printUsage func(io.Writer), stdout io.Writer, args []string) ([]string, error) {
	pos, err := flagx.Parse(fs, args)
	if err == nil {
		return pos, nil
	}
	if errors.Is(err, flagx.ErrHelp) {
		printUsage(stdout)
		return nil, errHelpShown
	}
	return nil, &usageError{err: err}
}
