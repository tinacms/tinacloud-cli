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

const releaseDownloadBaseURL = "https://github.com/tinacms/tinacloud-cli/releases/download"

var (
	versionPattern = regexp.MustCompile(`\Av[0-9]+\.[0-9]+\.[0-9]+\z`)
	sha256Pattern  = regexp.MustCompile(`\A[0-9a-fA-F]{64}\z`)
)

type archiveSlot int

const (
	slotDarwinARM64 archiveSlot = iota
	slotDarwinAMD64
	slotLinuxARM64
	slotLinuxAMD64
	archiveSlotCount
)

func archiveFilenames() [archiveSlotCount]string {
	return [archiveSlotCount]string{
		slotDarwinARM64: "tinacloud-darwin-aarch64.tar.gz",
		slotDarwinAMD64: "tinacloud-darwin-x86_64.tar.gz",
		slotLinuxARM64:  "tinacloud-linux-aarch64.tar.gz",
		slotLinuxAMD64:  "tinacloud-linux-x86_64.tar.gz",
	}
}

const formulaTemplate = `class Tinacloud < Formula
  desc "CLI tool to manage TinaCloud organizations and projects"
  homepage "https://github.com/tinacms/tinacloud-cli"
  version "{{.Version}}"
  license "Apache-2.0"

  on_macos do
    on_arm do
      url "{{.DarwinARM64.URL}}"
      sha256 "{{.DarwinARM64.SHA256}}"
    end

    on_intel do
      url "{{.DarwinAMD64.URL}}"
      sha256 "{{.DarwinAMD64.SHA256}}"
    end
  end

  on_linux do
    on_arm do
      url "{{.LinuxARM64.URL}}"
      sha256 "{{.LinuxARM64.SHA256}}"
    end

    on_intel do
      url "{{.LinuxAMD64.URL}}"
      sha256 "{{.LinuxAMD64.SHA256}}"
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

type formulaArchive struct {
	URL    string
	SHA256 string
}

type formulaData struct {
	Version     string
	DarwinARM64 formulaArchive
	DarwinAMD64 formulaArchive
	LinuxARM64  formulaArchive
	LinuxAMD64  formulaArchive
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

	var (
		missing  []string
		archives [archiveSlotCount]formulaArchive
	)
	for slot, filename := range archiveFilenames() {
		digest, ok := parsed[filename]
		if !ok {
			missing = append(missing, filename)
			continue
		}
		archives[slot] = formulaArchive{
			URL:    fmt.Sprintf("%s/%s/%s", releaseDownloadBaseURL, version, filename),
			SHA256: digest,
		}
	}
	if len(missing) > 0 {
		return "", fmt.Errorf("%w: %s", ErrMissingArchive, strings.Join(missing, ", "))
	}

	data := formulaData{
		Version:     strings.TrimPrefix(version, "v"),
		DarwinARM64: archives[slotDarwinARM64],
		DarwinAMD64: archives[slotDarwinAMD64],
		LinuxARM64:  archives[slotLinuxARM64],
		LinuxAMD64:  archives[slotLinuxAMD64],
	}

	var buf bytes.Buffer
	if err = parsedFormulaTemplate.Execute(&buf, data); err != nil {
		return "", fmt.Errorf("rendering formula: %v", err)
	}
	return buf.String(), nil
}

func parseChecksums(r io.Reader) (map[string]string, error) {
	if r == nil {
		return nil, fmt.Errorf("%w: reader is nil", ErrInvalidChecksums)
	}

	parsed := make(map[string]string)
	scanner := bufio.NewScanner(r)
	var lineNum int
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
		return nil, fmt.Errorf("%w: reading checksums: %v", ErrInvalidChecksums, err)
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
