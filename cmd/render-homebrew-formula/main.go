// The render-homebrew-formula command renders a Homebrew Ruby formula from release checksums.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"tina.io/tinacloud-cli/internal/homebrew"
)

func main() {
	if err := run(os.Args[1:], os.Stdin, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(args []string, stdin io.Reader, stdout io.Writer) (err error) {
	fs := flag.NewFlagSet("render-homebrew-formula", flag.ContinueOnError)
	fs.SetOutput(io.Discard)

	version := fs.String("version", "", "release version tag (vX.Y.Z)")
	checksumsPath := fs.String("checksums", "", "path to checksums.txt or - for stdin")

	if parseErr := fs.Parse(args); parseErr != nil {
		return fmt.Errorf("parsing flags: %v", parseErr)
	}
	if fs.NArg() > 0 {
		return fmt.Errorf("unexpected positional arguments: %s", strings.Join(fs.Args(), " "))
	}
	if *version == "" {
		return errors.New("missing required --version flag")
	}
	if *checksumsPath == "" {
		return errors.New("missing required --checksums flag")
	}

	reader := stdin
	if *checksumsPath != "-" {
		absPath, absErr := filepath.Abs(*checksumsPath)
		if absErr != nil {
			return fmt.Errorf("resolving checksums path: %v", absErr)
		}
		f, openErr := os.OpenInRoot(filepath.Dir(absPath), filepath.Base(absPath))
		if openErr != nil {
			return fmt.Errorf("opening checksums file: %v", openErr)
		}
		defer func() {
			if closeErr := f.Close(); closeErr != nil && err == nil {
				err = fmt.Errorf("closing checksums file: %v", closeErr)
			}
		}()
		reader = f
	}

	formula, renderErr := homebrew.RenderFormula(*version, reader)
	if renderErr != nil {
		return renderErr
	}
	if _, writeErr := io.WriteString(stdout, formula); writeErr != nil {
		return fmt.Errorf("writing formula: %v", writeErr)
	}
	return nil
}
