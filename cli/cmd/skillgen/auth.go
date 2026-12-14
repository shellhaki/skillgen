package main

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"strings"

	"github.com/shellhaki/skillgen/cli/internal/api"
	"github.com/shellhaki/skillgen/cli/internal/config"
)

func runLogin(stdout, stderr io.Writer, stdin io.Reader, args []string) error {
	fs := newFlagSet("login")
	var tokenFlag string
	fs.StringVar(&tokenFlag, "token", "", "token to save (else read from stdin)")
	printUsage := func(w io.Writer) {
		fmt.Fprint(w, "Usage: skillgen login [--token TOKEN]\n\nFlags:\n")
		fs.SetOutput(w)
		fs.PrintDefaults()
	}
	fs.Usage = func() { printUsage(stderr) }
	pos, err := parseFlags(fs, printUsage, stdout, args)
	if err != nil {
		return err
	}
	if len(pos) != 0 {
		return &usageError{err: fmt.Errorf("login takes no arguments")}
	}
	token := strings.TrimSpace(tokenFlag)
	if token == "" {
		fmt.Fprint(stderr, "Enter skillgen token: ")
		line, err := bufio.NewReader(stdin).ReadString('\n')
		if err != nil && len(line) == 0 {
			return fmt.Errorf("reading token: %w", err)
		}
		token = strings.TrimSpace(line)
	}
	if err := config.SaveToken(token); err != nil {
		return err
	}
	path, _ := config.TokenPath()
	fmt.Fprintf(stdout, "logged in (token saved to %s)\n", path)
	return nil
}

func runLogout(stdout, stderr io.Writer, args []string) error {
	fs := newFlagSet("logout")
	printUsage := func(w io.Writer) {
		fmt.Fprint(w, "Usage: skillgen logout\n")
	}
	fs.Usage = func() { printUsage(stderr) }
	pos, err := parseFlags(fs, printUsage, stdout, args)
	if err != nil {
		return err
	}
	if len(pos) != 0 {
		return &usageError{err: fmt.Errorf("logout takes no arguments")}
	}
	if err := config.DeleteToken(); err != nil {
		return err
	}
	fmt.Fprintln(stdout, "logged out")
	return nil
}

func runStatus(ctx context.Context, stdout, stderr io.Writer, args []string) error {
	fs := newFlagSet("status")
	var registry string
	fs.StringVar(&registry, "registry", "", "registry base URL")
	printUsage := func(w io.Writer) {
		fmt.Fprint(w, "Usage: skillgen status [flags]\n\nFlags:\n")
		fs.SetOutput(w)
		fs.PrintDefaults()
	}
	fs.Usage = func() { printUsage(stderr) }
	pos, err := parseFlags(fs, printUsage, stdout, args)
	if err != nil {
		return err
	}
	if len(pos) != 0 {
		return &usageError{err: fmt.Errorf("status takes no arguments")}
	}
	base := config.RegistryBase(registry)
	fmt.Fprintf(stdout, "registry: %s\n", base)
	_, source, err := config.LoadToken("")
	if err != nil {
		return err
	}
	switch source {
	case "":
		fmt.Fprintln(stdout, "token:    none (run 'skillgen login')")
	default:
		fmt.Fprintf(stdout, "token:    present (from %s)\n", source)
	}
	if err := api.New(base, "").Health(ctx); err != nil {
		fmt.Fprintln(stdout, "health:   unreachable")
		return fmt.Errorf("registry health check: %w", err)
	}
	fmt.Fprintln(stdout, "health:   ok")
	return nil
}

func runVersion(stdout, stderr io.Writer, args []string) error {
	fs := newFlagSet("version")
	printUsage := func(w io.Writer) {
		fmt.Fprint(w, "Usage: skillgen version\n")
	}
	fs.Usage = func() { printUsage(stderr) }
	_, err := parseFlags(fs, printUsage, stdout, args)
	if err != nil {
		return err
	}
	fmt.Fprintln(stdout, "skillgen", version)
	return nil
}
