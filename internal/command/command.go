package command

import (
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
)

type Command struct {
	Name            string
	Description     string
	LongDescription string
	Example         string
	RequiresInput   bool
	Flags           *flag.FlagSet
	SubCommands     []*Command
	Run             func(args []string) error
}

// UnrecognizedCommandError contains suggestions for an unknown command.
type UnrecognizedCommandError struct {
	command     string
	Suggestions []string
}

func (e *UnrecognizedCommandError) Error() string {
	return fmt.Sprintf("unrecognized command %q", e.command)
}

func (c *Command) Dispatch(args []string, path []string) error {
	if len(c.SubCommands) == 0 && helpRequested(args) {
		c.PrintUsage(os.Stdout, path)
		return nil
	}

	if c.Flags != nil {
		c.Flags.Usage = func() {}
		c.Flags.SetOutput(io.Discard)
		if err := c.Flags.Parse(args); err != nil {
			if err == flag.ErrHelp {
				c.PrintUsage(os.Stdout, path)
				return nil
			}
			c.PrintUsage(os.Stderr, path)
			return err
		}
		args = c.Flags.Args()
	}

	if len(args) == 0 {
		if c.RequiresInput && c.Flags != nil && c.Flags.NFlag() == 0 {
			c.PrintUsage(os.Stdout, path)
			return nil
		}
		if c.Run == nil {
			c.PrintUsage(os.Stdout, path)
			return nil
		}
		return c.Run(args)
	}

	command, rest := args[0], args[1:]

	if command == "-h" || command == "--help" {
		c.PrintUsage(os.Stdout, path)
		return nil
	}

	for _, sub := range c.SubCommands {
		if sub.Name == command {
			return sub.Dispatch(rest, append(path, sub.Name))
		}
	}

	if len(c.SubCommands) == 0 && c.Run != nil {
		if len(args) > 0 {
			c.PrintUsage(os.Stderr, path)
			return fmt.Errorf("unexpected argument %q", args[0])
		}
		return c.Run(args)
	}

	c.PrintUsage(os.Stderr, path)

	var suggestions []string

	// Allow up to two edits.
	best := 2

	// Use at most one edit for short commands to avoid unrelated suggestions.
	if len(command) < 4 {
		best = 1
	}

	for _, sub := range c.SubCommands {
		distance := editDistance(command, sub.Name)
		if distance < best {
			best = distance
			suggestions = nil
		}

		if distance == best {
			suggestions = append(suggestions, sub.Name)
		}
	}

	return &UnrecognizedCommandError{command: command, Suggestions: suggestions}
}

// Optimal string alignment.
// https://cacr.uwaterloo.ca/techreports/2013/cacr2013-10.pdf#page=15
func editDistance(a, b string) int {
	if len(a)-len(b) > 2 || len(b)-len(a) > 2 {
		return 3
	}

	d := make([][]int, len(a)+1)
	for i := range d {
		d[i] = make([]int, len(b)+1)
		d[i][0] = i
	}

	for j := range d[0] {
		d[0][j] = j
	}

	for i := 1; i <= len(a); i++ {
		for j := 1; j <= len(b); j++ {
			cost := 0

			if a[i-1] != b[j-1] {
				cost = 1
			}

			d[i][j] = min(d[i-1][j]+1, d[i][j-1]+1, d[i-1][j-1]+cost)
			if i > 1 && j > 1 && a[i-1] == b[j-2] && a[i-2] == b[j-1] {
				d[i][j] = min(d[i][j], d[i-2][j-2]+1)
			}
		}
	}

	return d[len(a)][len(b)]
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
