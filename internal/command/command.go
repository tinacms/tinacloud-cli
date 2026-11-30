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
	Kind    MisfireKind
	Path    []string
	Input   string
	message string
}

func (e *MisfireError) Error() string {
	return e.message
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
	help := func(explicit bool) error {
		c.PrintUsage(os.Stdout, path)
		if onHelp != nil {
			onHelp(slices.Clone(path), explicit)
		}
		return nil
	}
	misfire := func(kind MisfireKind, input, message string) error {
		c.PrintUsage(os.Stderr, path)
		return &MisfireError{Kind: kind, Path: slices.Clone(path), Input: input, message: message}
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
				return misfire(UnknownFlag, name, err.Error())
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

	if name == "-h" || name == "--help" {
		return help(true)
	}

	for _, sub := range c.SubCommands {
		if sub.Name == name {
			return sub.dispatch(rest, append(path, sub.Name), onHelp)
		}
	}

	if len(c.SubCommands) == 0 && c.Run != nil {
		return misfire(UnexpectedArgument, name, fmt.Sprintf("unexpected argument %q", name))
	}

	kind := UnknownCommand
	if strings.HasPrefix(name, "-") {
		kind = UnknownFlag
	}
	return misfire(kind, name, fmt.Sprintf("unrecognized command %q", name))
}

func helpRequested(args []string) bool {
	for _, arg := range args {
		if arg == "-h" || arg == "--help" {
			return true
		}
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
