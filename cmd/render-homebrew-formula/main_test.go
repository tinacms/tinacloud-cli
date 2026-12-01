package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"tina.io/tinacloud-cli/internal/homebrew"
)

const testChecksums = "" +
	"1111111111111111111111111111111111111111111111111111111111111111  tinacloud-darwin-aarch64.tar.gz\n" +
	"2222222222222222222222222222222222222222222222222222222222222222  tinacloud-darwin-x86_64.tar.gz\n" +
	"3333333333333333333333333333333333333333333333333333333333333333  tinacloud-linux-aarch64.tar.gz\n" +
	"4444444444444444444444444444444444444444444444444444444444444444  tinacloud-linux-x86_64.tar.gz\n"

func writeTempChecksums(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "checksums.txt")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("writing temp checksums file: %v", err)
	}
	return path
}

func TestRunValid(t *testing.T) {
	wantFormula, renderErr := homebrew.RenderFormula("v0.2.0", strings.NewReader(testChecksums))
	if renderErr != nil {
		t.Fatalf("homebrew.RenderFormula(\"v0.2.0\", ...) returned unexpected error: %v", renderErr)
	}

	absFile := writeTempChecksums(t, testChecksums)

	relDir := t.TempDir()
	if writeErr := os.WriteFile(filepath.Join(relDir, "checksums.txt"), []byte(testChecksums), 0o600); writeErr != nil {
		t.Fatalf("writing relative checksums file: %v", writeErr)
	}

	tests := []struct {
		name  string
		chdir string
		args  []string
		stdin string
		want  string
	}{
		{
			name: "absolute checksums file",
			args: []string{"--version", "v0.2.0", "--checksums", absFile},
			want: wantFormula,
		},
		{
			name:  "relative checksums file",
			chdir: relDir,
			args:  []string{"--version", "v0.2.0", "--checksums", "checksums.txt"},
			want:  wantFormula,
		},
		{
			name:  "stdin checksums",
			args:  []string{"--version", "v0.2.0", "--checksums", "-"},
			stdin: testChecksums,
			want:  wantFormula,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.chdir != "" {
				t.Chdir(tt.chdir)
			}

			var stdout bytes.Buffer
			if err := run(tt.args, strings.NewReader(tt.stdin), &stdout); err != nil {
				t.Fatalf("run(%v, ...) returned unexpected error: %v", tt.args, err)
			}
			if diff := cmp.Diff(tt.want, stdout.String()); diff != "" {
				t.Errorf("run(%v, ...) stdout mismatch (-want +got):\n%s", tt.args, diff)
			}
		})
	}
}

func TestRunErrors(t *testing.T) {
	validFile := writeTempChecksums(t, testChecksums)
	badFile := writeTempChecksums(t, "not-a-valid-checksum-line\n")
	missingFile := filepath.Join(t.TempDir(), "does-not-exist.txt")
	dirPath := t.TempDir()

	tests := []struct {
		name  string
		args  []string
		stdin string
	}{
		{
			name: "missing version flag",
			args: []string{"--checksums", validFile},
		},
		{
			name: "missing checksums flag",
			args: []string{"--version", "v0.2.0"},
		},
		{
			name: "unknown flag",
			args: []string{"--unknown", "--version", "v0.2.0", "--checksums", validFile},
		},
		{
			name: "extra positional argument",
			args: []string{"--version", "v0.2.0", "--checksums", validFile, "extra"},
		},
		{
			name: "non-existent checksums path",
			args: []string{"--version", "v0.2.0", "--checksums", missingFile},
		},
		{
			name: "directory passed as checksums path",
			args: []string{"--version", "v0.2.0", "--checksums", dirPath},
		},
		{
			name: "invalid semver",
			args: []string{"--version", "0.2.0", "--checksums", validFile},
		},
		{
			name: "malformed checksums file",
			args: []string{"--version", "v0.2.0", "--checksums", badFile},
		},
		{
			name:  "malformed checksums stdin",
			args:  []string{"--version", "v0.2.0", "--checksums", "-"},
			stdin: "bad-line\n",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var stdout bytes.Buffer
			err := run(tt.args, strings.NewReader(tt.stdin), &stdout)
			if err == nil {
				t.Errorf("run(%v, ...) succeeded unexpectedly, want error", tt.args)
			}
			if stdout.Len() != 0 {
				t.Errorf("run(%v, ...) wrote stdout %q on error, want empty output", tt.args, stdout.String())
			}
		})
	}
}
