// Package homebrew renders and validates Homebrew formulae for TinaCloud CLI releases.
package homebrew

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"
	"text/template"
)

// ErrInvalidVersion indicates the release tag does not match vX.Y.Z.
var ErrInvalidVersion = errors.New("invalid release version")

// ErrInvalidChecksums indicates the checksums manifest is unreadable, malformed, or contains duplicate/non-bare entries.
var ErrInvalidChecksums = errors.New("invalid checksums manifest")

// ErrMissingArchive indicates one or more required platform tarballs are absent from checksums.txt.
var ErrMissingArchive = errors.New("missing required archive checksum")

var (
	versionPattern   = regexp.MustCompile(`\Av[0-9]+\.[0-9]+\.[0-9]+\z`)
	sha256Pattern    = regexp.MustCompile(`\A[0-9a-fA-F]{64}\z`)
	requiredArchives = []string{
		"tinacloud-darwin-aarch64.tar.gz",
		"tinacloud-darwin-x86_64.tar.gz",
		"tinacloud-linux-aarch64.tar.gz",
		"tinacloud-linux-x86_64.tar.gz",
	}
)

const formulaTemplate = `class Tinacloud < Formula
  desc "CLI tool to manage TinaCloud organizations and projects"
  homepage "https://github.com/tinacms/tinacloud-cli"
  version "{{.Version}}"
  license "Apache-2.0"

  on_macos do
    on_arm do
      url "https://github.com/tinacms/tinacloud-cli/releases/download/{{.Tag}}/tinacloud-darwin-aarch64.tar.gz"
      sha256 "{{.DarwinARM64}}"
    end

    on_intel do
      url "https://github.com/tinacms/tinacloud-cli/releases/download/{{.Tag}}/tinacloud-darwin-x86_64.tar.gz"
      sha256 "{{.DarwinAMD64}}"
    end
  end

  on_linux do
    on_arm do
      url "https://github.com/tinacms/tinacloud-cli/releases/download/{{.Tag}}/tinacloud-linux-aarch64.tar.gz"
      sha256 "{{.LinuxARM64}}"
    end

    on_intel do
      url "https://github.com/tinacms/tinacloud-cli/releases/download/{{.Tag}}/tinacloud-linux-x86_64.tar.gz"
      sha256 "{{.LinuxAMD64}}"
    end
  end

  def install
    bin.install "tinacloud"
    man1.install Dir["man/*.1"]
    generate_completions_from_executable(bin/"tinacloud", "completion")
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/tinacloud --version")
  end
end
`

var parsedFormulaTemplate = template.Must(template.New("formula").Parse(formulaTemplate))

type formulaData struct {
	Version     string
	Tag         string
	DarwinARM64 string
	DarwinAMD64 string
	LinuxARM64  string
	LinuxAMD64  string
}

// RenderFormula parses checksums from a release manifest and returns a Homebrew Ruby formula.
// It returns ErrInvalidVersion, ErrInvalidChecksums, or ErrMissingArchive when validation fails.
func RenderFormula(version string, checksums io.Reader) (string, error) {
	if !versionPattern.MatchString(version) {
		return "", fmt.Errorf("%w: %q (expected vX.Y.Z)", ErrInvalidVersion, version)
	}

	parsed, err := parseChecksums(checksums)
	if err != nil {
		return "", err
	}

	var missing []string
	for _, archive := range requiredArchives {
		if _, ok := parsed[archive]; !ok {
			missing = append(missing, archive)
		}
	}
	if len(missing) > 0 {
		return "", fmt.Errorf("%w: %s", ErrMissingArchive, strings.Join(missing, ", "))
	}

	data := formulaData{
		Version:     strings.TrimPrefix(version, "v"),
		Tag:         version,
		DarwinARM64: parsed["tinacloud-darwin-aarch64.tar.gz"],
		DarwinAMD64: parsed["tinacloud-darwin-x86_64.tar.gz"],
		LinuxARM64:  parsed["tinacloud-linux-aarch64.tar.gz"],
		LinuxAMD64:  parsed["tinacloud-linux-x86_64.tar.gz"],
	}

	var buf bytes.Buffer
	if err := parsedFormulaTemplate.Execute(&buf, data); err != nil {
		return "", fmt.Errorf("rendering formula: %w", err)
	}
	return buf.String(), nil
}

func parseChecksums(r io.Reader) (map[string]string, error) {
	if r == nil {
		return nil, fmt.Errorf("%w: reader is nil", ErrInvalidChecksums)
	}

	parsed := make(map[string]string)
	scanner := bufio.NewScanner(r)
	lineNum := 0
	for scanner.Scan() {
		lineNum++
		line := scanner.Text()
		if strings.TrimSpace(line) == "" {
			continue
		}

		fields := strings.Fields(line)
		if len(fields) != 2 {
			return nil, fmt.Errorf("%w: line %d must have two fields", ErrInvalidChecksums, lineNum)
		}

		digest, name := fields[0], fields[1]
		if !sha256Pattern.MatchString(digest) {
			return nil, fmt.Errorf("%w: line %d has invalid sha256 %q", ErrInvalidChecksums, lineNum, digest)
		}
		if !isBareFilename(name) {
			return nil, fmt.Errorf("%w: line %d has non-bare filename %q", ErrInvalidChecksums, lineNum, name)
		}
		if _, exists := parsed[name]; exists {
			return nil, fmt.Errorf("%w: line %d has duplicate entry for %q", ErrInvalidChecksums, lineNum, name)
		}
		parsed[name] = strings.ToLower(digest)
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("reading checksums: %w", err)
	}

	return parsed, nil
}

func isBareFilename(name string) bool {
	if name == "." || name == ".." {
		return false
	}
	if strings.HasPrefix(name, "*") {
		return false
	}
	return !strings.ContainsAny(name, `/\`)
}
