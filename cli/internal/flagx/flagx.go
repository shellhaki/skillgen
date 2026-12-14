// Package flagx parses flags intermixed with positional arguments, so
// both `cmd --flag x pos` and `cmd pos --flag x` work. The standard
// flag package stops at the first positional, which breaks the natural
// `skillgen <source> --flag` and `hstack add <tag> --global` forms.
package flagx

import (
	"errors"
	"flag"
	"strings"
)

// ErrHelp signals an explicit -h/-help request; callers print usage.
var ErrHelp = errors.New("help requested")

type boolFlag interface {
	IsBoolFlag() bool
}

// Parse partitions args into flag tokens and positionals, parses the
// flags with fs, and returns the positionals.
func Parse(fs *flag.FlagSet, args []string) ([]string, error) {
	var positionals, flagArgs []string
	i := 0
	for i < len(args) {
		arg := args[i]
		if arg == "--" {
			positionals = append(positionals, args[i+1:]...)
			break
		}
		if len(arg) > 1 && arg[0] == '-' {
			name := strings.TrimLeft(arg, "-")
			hasValue := false
			if idx := strings.IndexByte(name, '='); idx >= 0 {
				name, hasValue = name[:idx], true
			}
			if name == "h" || name == "help" {
				return nil, ErrHelp
			}
			def := fs.Lookup(name)
			if def == nil {
				flagArgs = append(flagArgs, arg)
				i++
				continue
			}
			_, isBool := def.Value.(boolFlag)
			if !hasValue && !isBool && i+1 < len(args) {
				flagArgs = append(flagArgs, arg, args[i+1])
				i += 2
				continue
			}
			flagArgs = append(flagArgs, arg)
			i++
			continue
		}
		positionals = append(positionals, arg)
		i++
	}
	usage := fs.Usage
	fs.Usage = func() {}
	err := fs.Parse(flagArgs)
	fs.Usage = usage
	if err != nil {
		return nil, err
	}
	return positionals, nil
}
