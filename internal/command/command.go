package command

import (
	"flag"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
)

const undefinedFlagPrefix = "flag provided but not defined: "

type MisfireKind string

const (
	UnknownCommand     MisfireKind = "unknown-command"
	UnknownFlag        MisfireKind = "unknown-flag"
	UnexpectedArgument MisfireKind = "unexpected-argument"
)

type MisfireError struct {
	Kind  MisfireKind
	Path  []string
	Input string
}

func (e *MisfireError) Error() string {
	switch e.Kind {
	case UnknownFlag:
		return undefinedFlagPrefix + "-" + e.Input
	case UnexpectedArgument:
		return fmt.Sprintf("unexpected argument %q", e.Input)
	default:
		return fmt.Sprintf("unrecognized command %q", e.Input)
	}
}

func flagName(arg string) string {
	name, _, _ := strings.Cut(strings.TrimLeft(arg, "-"), "=")
	return name
}

type Command struct {
	Name            string
	Description     string
	LongDescription string
	Example         string
	RequiresInput   bool
	Flags           *flag.FlagSet
	SubCommands     []*Command
	Run             func(args []string) error
	OnHelp          func(path []string, explicit bool)
}

func (c *Command) Dispatch(args []string, path []string) error {
	return c.dispatch(args, path, c.OnHelp)
}

func (c *Command) dispatch(args []string, path []string, onHelp func(path []string, explicit bool)) error {
	if c.OnHelp != nil {
		onHelp = c.OnHelp
	}
	help := func(explicit bool) error {
		c.PrintUsage(os.Stdout, path)
		if onHelp != nil {
			onHelp(slices.Clone(path), explicit)
		}
		return nil
	}
	misfire := func(kind MisfireKind, input string) error {
		c.PrintUsage(os.Stderr, path)
		return &MisfireError{Kind: kind, Path: slices.Clone(path), Input: input}
	}

	if len(c.SubCommands) == 0 && helpRequested(args) {
		return help(true)
	}

	if c.Flags != nil {
		c.Flags.Usage = func() {}
		c.Flags.SetOutput(io.Discard)
		if err := c.Flags.Parse(args); err != nil {
			if err == flag.ErrHelp {
				return help(true)
			}
			if name, ok := strings.CutPrefix(err.Error(), undefinedFlagPrefix); ok {
				return misfire(UnknownFlag, flagName(name))
			}
			c.PrintUsage(os.Stderr, path)
			return err
		}
		args = c.Flags.Args()
	}

	if len(args) == 0 {
		if c.RequiresInput && c.Flags != nil && c.Flags.NFlag() == 0 {
			return help(false)
		}
		if c.Run == nil {
			return help(false)
		}
		return c.Run(args)
	}

	name, rest := args[0], args[1:]
	flagsUnparsed := c.Flags == nil

	if flagsUnparsed && isHelpFlag(name) {
		return help(true)
	}

	for _, sub := range c.SubCommands {
		if sub.Name == name {
			return sub.dispatch(rest, append(path, sub.Name), onHelp)
		}
	}

	if flag := flagName(name); flagsUnparsed && strings.HasPrefix(name, "-") && flag != "" {
		return misfire(UnknownFlag, flag)
	}
	if len(c.SubCommands) == 0 && c.Run != nil {
		return misfire(UnexpectedArgument, name)
	}
	return misfire(UnknownCommand, name)
}

func helpRequested(args []string) bool {
	for _, arg := range args {
		if arg == "--" {
			return false
		}
		if isHelpFlag(arg) {
			return true
		}
	}
	return false
}

func isHelpFlag(arg string) bool {
	switch arg {
	case "-h", "--h", "-help", "--help":
		return true
	}
	return false
}

func (c *Command) PrintUsage(w io.Writer, path []string) {
	fullPath := strings.Join(append([]string{"tinacloud"}, path...), " ")

	if c.Description != "" {
		fmt.Fprintf(w, "%s\n\n", c.Description)
	}
	fmt.Fprintf(w, "Usage:\n  %s", fullPath)
	if len(c.SubCommands) > 0 {
		fmt.Fprint(w, " [command]")
	}
	fmt.Fprintln(w)

	if c.LongDescription != "" {
		fmt.Fprintf(w, "\n%s\n", c.LongDescription)
	}
	if c.Example != "" {
		fmt.Fprintf(w, "\nExample:\n  %s\n", c.Example)
	}

	if len(c.SubCommands) > 0 {
		fmt.Fprint(w, "\nAvailable Commands:\n")
		maxLen := 0
		for _, s := range c.SubCommands {
			if len(s.Name) > maxLen {
				maxLen = len(s.Name)
			}
		}
		for _, s := range c.SubCommands {
			fmt.Fprintf(w, "  %-*s  %s\n", maxLen, s.Name, s.Description)
		}
	}

	if c.Flags != nil {
		fmt.Fprint(w, "\nFlags:\n")
		c.Flags.SetOutput(w)
		c.Flags.PrintDefaults()
	}
}
