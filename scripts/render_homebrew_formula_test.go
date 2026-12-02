package scripts_test

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

const (
	darwinARM64Digest = "1111111111111111111111111111111111111111111111111111111111111111"
	darwinAMD64Digest = "2222222222222222222222222222222222222222222222222222222222222222"
	linuxARM64Digest  = "3333333333333333333333333333333333333333333333333333333333333333"
	linuxAMD64Digest  = "4444444444444444444444444444444444444444444444444444444444444444"
)

// validChecksums matches the release workflow's checksums.txt: sorted, bare
// filenames, and Windows archives that the formula ignores.
const validChecksums = darwinARM64Digest + "  tinacloud-darwin-aarch64.tar.gz\n" +
	darwinAMD64Digest + "  tinacloud-darwin-x86_64.tar.gz\n" +
	linuxARM64Digest + "  tinacloud-linux-aarch64.tar.gz\n" +
	linuxAMD64Digest + "  tinacloud-linux-x86_64.tar.gz\n" +
	"5555555555555555555555555555555555555555555555555555555555555555  tinacloud-windows-aarch64.zip\n" +
	"6666666666666666666666666666666666666666666666666666666666666666  tinacloud-windows-x86_64.zip\n"

// wantFormula is written out by hand so that the test does not share the
// template with the script under test.
const wantFormula = `class Tinacloud < Formula
  desc "CLI tool to manage TinaCloud organizations and projects"
  homepage "https://github.com/tinacms/tinacloud-cli"
  version "1.2.3"
  license "Apache-2.0"

  on_macos do
    on_arm do
      url "https://github.com/tinacms/tinacloud-cli/releases/download/v1.2.3/tinacloud-darwin-aarch64.tar.gz"
      sha256 "1111111111111111111111111111111111111111111111111111111111111111"
    end

    on_intel do
      url "https://github.com/tinacms/tinacloud-cli/releases/download/v1.2.3/tinacloud-darwin-x86_64.tar.gz"
      sha256 "2222222222222222222222222222222222222222222222222222222222222222"
    end
  end

  on_linux do
    on_arm do
      url "https://github.com/tinacms/tinacloud-cli/releases/download/v1.2.3/tinacloud-linux-aarch64.tar.gz"
      sha256 "3333333333333333333333333333333333333333333333333333333333333333"
    end

    on_intel do
      url "https://github.com/tinacms/tinacloud-cli/releases/download/v1.2.3/tinacloud-linux-x86_64.tar.gz"
      sha256 "4444444444444444444444444444444444444444444444444444444444444444"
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

type renderResult struct {
	stdout   string
	stderr   string
	exitCode int
}

// runRenderFormula runs render-homebrew-formula.sh with args and the given
// stdin. A non-zero exit is part of the result, not a test failure.
func runRenderFormula(t *testing.T, stdin string, args ...string) renderResult {
	t.Helper()

	if runtime.GOOS == "windows" {
		t.Skip("render-homebrew-formula.sh needs a POSIX shell")
	}
	if _, err := exec.LookPath("bash"); err != nil {
		t.Skipf("bash not found: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	cmdArgs := append([]string{"render-homebrew-formula.sh"}, args...)
	cmd := exec.CommandContext(ctx, "bash", cmdArgs...)
	cmd.Stdin = strings.NewReader(stdin)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	err := cmd.Run()
	result := renderResult{stdout: stdout.String(), stderr: stderr.String()}
	if err != nil {
		var exitErr *exec.ExitError
		if !errors.As(err, &exitErr) {
			t.Fatalf("running render-homebrew-formula.sh %v: %v", args, err)
		}
		result.exitCode = exitErr.ExitCode()
	}
	return result
}

func writeChecksums(t *testing.T, contents string) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), "checksums.txt")
	if err := os.WriteFile(path, []byte(contents), 0o600); err != nil {
		t.Fatalf("os.WriteFile(%q) error = %v, want nil", path, err)
	}
	return path
}

func TestRenderFormulaFromFile(t *testing.T) {
	path := writeChecksums(t, validChecksums)

	got := runRenderFormula(t, "", "--version", "v1.2.3", "--checksums", path)

	if got.exitCode != 0 {
		t.Fatalf("render-homebrew-formula.sh exit code = %d, want 0; stderr:\n%s", got.exitCode, got.stderr)
	}
	if got.stdout != wantFormula {
		t.Errorf("render-homebrew-formula.sh output =\n%s\nwant:\n%s", got.stdout, wantFormula)
	}

	if _, err := exec.LookPath("ruby"); err != nil {
		t.Logf("ruby not found, skipping syntax check: %v", err)
		return
	}
	formulaPath := filepath.Join(t.TempDir(), "tinacloud.rb")
	if err := os.WriteFile(formulaPath, []byte(got.stdout), 0o600); err != nil {
		t.Fatalf("os.WriteFile(%q) error = %v, want nil", formulaPath, err)
	}
	out, err := exec.Command("ruby", "-c", formulaPath).CombinedOutput()
	if err != nil {
		t.Errorf("ruby -c %s error = %v, want nil; output:\n%s", formulaPath, err, out)
	}
}

func TestRenderFormulaFromStdin(t *testing.T) {
	got := runRenderFormula(t, validChecksums, "--version", "v1.2.3", "--checksums", "-")

	if got.exitCode != 0 {
		t.Fatalf("render-homebrew-formula.sh exit code = %d, want 0; stderr:\n%s", got.exitCode, got.stderr)
	}
	if got.stdout != wantFormula {
		t.Errorf("render-homebrew-formula.sh output =\n%s\nwant:\n%s", got.stdout, wantFormula)
	}
}

func TestRenderFormulaLowercasesDigests(t *testing.T) {
	upper := strings.Replace(validChecksums, darwinARM64Digest, strings.Repeat("A", 64), 1)
	want := strings.Replace(wantFormula, darwinARM64Digest, strings.Repeat("a", 64), 1)

	got := runRenderFormula(t, upper, "--version", "v1.2.3", "--checksums", "-")

	if got.exitCode != 0 {
		t.Fatalf("render-homebrew-formula.sh exit code = %d, want 0; stderr:\n%s", got.exitCode, got.stderr)
	}
	if got.stdout != want {
		t.Errorf("render-homebrew-formula.sh output =\n%s\nwant:\n%s", got.stdout, want)
	}
}

func TestRenderFormulaFailsClosed(t *testing.T) {
	missingFile := filepath.Join(t.TempDir(), "missing-checksums.txt")

	tests := []struct {
		name       string
		args       []string
		stdin      string
		wantStderr string
	}{
		{
			name:       "missing version",
			args:       []string{"--checksums", "-"},
			stdin:      validChecksums,
			wantStderr: "missing required --version flag",
		},
		{
			name:       "version without v prefix",
			args:       []string{"--version", "1.2.3", "--checksums", "-"},
			stdin:      validChecksums,
			wantStderr: "invalid release version",
		},
		{
			name:       "prerelease version",
			args:       []string{"--version", "v1.2.3-rc.1", "--checksums", "-"},
			stdin:      validChecksums,
			wantStderr: "invalid release version",
		},
		{
			name:       "missing checksums flag",
			args:       []string{"--version", "v1.2.3"},
			wantStderr: "missing required --checksums flag",
		},
		{
			name:       "missing checksums file",
			args:       []string{"--version", "v1.2.3", "--checksums", missingFile},
			wantStderr: "checksums file not found or unreadable",
		},
		{
			name: "missing archive",
			args: []string{"--version", "v1.2.3", "--checksums", "-"},
			stdin: strings.Replace(validChecksums,
				linuxAMD64Digest+"  tinacloud-linux-x86_64.tar.gz\n", "", 1),
			wantStderr: "missing required archive checksum: tinacloud-linux-x86_64.tar.gz",
		},
		{
			name:       "empty manifest",
			args:       []string{"--version", "v1.2.3", "--checksums", "-"},
			stdin:      "",
			wantStderr: "missing required archive checksum",
		},
		{
			name:       "short sha256",
			args:       []string{"--version", "v1.2.3", "--checksums", "-"},
			stdin:      strings.Replace(validChecksums, darwinAMD64Digest, "abc123", 1),
			wantStderr: "invalid sha256",
		},
		{
			name:       "non-hex sha256",
			args:       []string{"--version", "v1.2.3", "--checksums", "-"},
			stdin:      strings.Replace(validChecksums, darwinAMD64Digest, strings.Repeat("g", 64), 1),
			wantStderr: "invalid sha256",
		},
		{
			name: "build directory prefix",
			args: []string{"--version", "v1.2.3", "--checksums", "-"},
			stdin: strings.Replace(validChecksums,
				"  tinacloud-linux-aarch64.tar.gz", "  build/tinacloud-linux-aarch64.tar.gz", 1),
			wantStderr: "non-bare filename",
		},
		{
			name: "dot slash prefix",
			args: []string{"--version", "v1.2.3", "--checksums", "-"},
			stdin: strings.Replace(validChecksums,
				"  tinacloud-linux-aarch64.tar.gz", "  ./tinacloud-linux-aarch64.tar.gz", 1),
			wantStderr: "non-bare filename",
		},
		{
			name: "binary mode marker",
			args: []string{"--version", "v1.2.3", "--checksums", "-"},
			stdin: strings.Replace(validChecksums,
				"  tinacloud-linux-aarch64.tar.gz", " *tinacloud-linux-aarch64.tar.gz", 1),
			wantStderr: "non-bare filename",
		},
		{
			name:       "duplicate archive",
			args:       []string{"--version", "v1.2.3", "--checksums", "-"},
			stdin:      validChecksums + darwinARM64Digest + "  tinacloud-darwin-aarch64.tar.gz\n",
			wantStderr: "duplicate entry",
		},
		{
			name:       "extra field",
			args:       []string{"--version", "v1.2.3", "--checksums", "-"},
			stdin:      validChecksums + linuxAMD64Digest + "  tinacloud-linux-x86_64.tar.gz extra\n",
			wantStderr: "must have two fields",
		},
		{
			name:       "unknown argument",
			args:       []string{"--version", "v1.2.3", "--checksums", "-", "--output", "x"},
			stdin:      validChecksums,
			wantStderr: "unknown argument: --output",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := runRenderFormula(t, tc.stdin, tc.args...)

			if got.exitCode == 0 {
				t.Fatalf("render-homebrew-formula.sh %v exit code = 0, want non-zero", tc.args)
			}
			if !strings.Contains(got.stderr, tc.wantStderr) {
				t.Errorf("render-homebrew-formula.sh %v stderr = %q, want substring %q", tc.args, got.stderr, tc.wantStderr)
			}
			if got.stdout != "" {
				t.Errorf("render-homebrew-formula.sh %v stdout = %q, want empty", tc.args, got.stdout)
			}
		})
	}
}
