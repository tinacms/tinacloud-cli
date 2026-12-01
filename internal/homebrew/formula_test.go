package homebrew_test

import (
	"errors"
	"io"
	"os/exec"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"tina.io/tinacloud-cli/internal/homebrew"
)

const validTestChecksums = "" +
	"1111111111111111111111111111111111111111111111111111111111111111  tinacloud-darwin-aarch64.tar.gz\n" +
	"2222222222222222222222222222222222222222222222222222222222222222  tinacloud-darwin-x86_64.tar.gz\n" +
	"3333333333333333333333333333333333333333333333333333333333333333  tinacloud-linux-aarch64.tar.gz\n" +
	"4444444444444444444444444444444444444444444444444444444444444444  tinacloud-linux-x86_64.tar.gz\n"

func TestRenderFormulaValid(t *testing.T) {
	tests := []struct {
		name      string
		version   string
		checksums string
		want      string
	}{
		{
			name:    "standard release checksums with extra windows archives",
			version: "v0.2.0",
			checksums: "" +
				"1111111111111111111111111111111111111111111111111111111111111111  tinacloud-darwin-aarch64.tar.gz\n" +
				"2222222222222222222222222222222222222222222222222222222222222222  tinacloud-darwin-x86_64.tar.gz\n" +
				"3333333333333333333333333333333333333333333333333333333333333333  tinacloud-linux-aarch64.tar.gz\n" +
				"4444444444444444444444444444444444444444444444444444444444444444  tinacloud-linux-x86_64.tar.gz\n" +
				"5555555555555555555555555555555555555555555555555555555555555555  tinacloud-windows-aarch64.zip\n" +
				"6666666666666666666666666666666666666666666666666666666666666666  tinacloud-windows-x86_64.zip\n\n",
			want: `class Tinacloud < Formula
  desc "CLI tool to manage TinaCloud organizations and projects"
  homepage "https://github.com/tinacms/tinacloud-cli"
  version "0.2.0"
  license "Apache-2.0"

  on_macos do
    on_arm do
      url "https://github.com/tinacms/tinacloud-cli/releases/download/v0.2.0/tinacloud-darwin-aarch64.tar.gz"
      sha256 "1111111111111111111111111111111111111111111111111111111111111111"
    end

    on_intel do
      url "https://github.com/tinacms/tinacloud-cli/releases/download/v0.2.0/tinacloud-darwin-x86_64.tar.gz"
      sha256 "2222222222222222222222222222222222222222222222222222222222222222"
    end
  end

  on_linux do
    on_arm do
      url "https://github.com/tinacms/tinacloud-cli/releases/download/v0.2.0/tinacloud-linux-aarch64.tar.gz"
      sha256 "3333333333333333333333333333333333333333333333333333333333333333"
    end

    on_intel do
      url "https://github.com/tinacms/tinacloud-cli/releases/download/v0.2.0/tinacloud-linux-x86_64.tar.gz"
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
`,
		},
		{
			name:    "uppercase hex digests normalized to lowercase with CRLF and no trailing newline",
			version: "v1.12.3",
			checksums: "" +
				"AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA tinacloud-linux-x86_64.tar.gz\r\n" +
				"BBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBB tinacloud-linux-aarch64.tar.gz\r\n" +
				"CCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCC tinacloud-darwin-x86_64.tar.gz\r\n" +
				"DDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDD tinacloud-darwin-aarch64.tar.gz",
			want: `class Tinacloud < Formula
  desc "CLI tool to manage TinaCloud organizations and projects"
  homepage "https://github.com/tinacms/tinacloud-cli"
  version "1.12.3"
  license "Apache-2.0"

  on_macos do
    on_arm do
      url "https://github.com/tinacms/tinacloud-cli/releases/download/v1.12.3/tinacloud-darwin-aarch64.tar.gz"
      sha256 "dddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddd"
    end

    on_intel do
      url "https://github.com/tinacms/tinacloud-cli/releases/download/v1.12.3/tinacloud-darwin-x86_64.tar.gz"
      sha256 "cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc"
    end
  end

  on_linux do
    on_arm do
      url "https://github.com/tinacms/tinacloud-cli/releases/download/v1.12.3/tinacloud-linux-aarch64.tar.gz"
      sha256 "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
    end

    on_intel do
      url "https://github.com/tinacms/tinacloud-cli/releases/download/v1.12.3/tinacloud-linux-x86_64.tar.gz"
      sha256 "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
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
`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := homebrew.RenderFormula(tt.version, strings.NewReader(tt.checksums))
			if err != nil {
				t.Fatalf("RenderFormula(%q, ...) returned unexpected error: %v", tt.version, err)
			}
			if diff := cmp.Diff(tt.want, got); diff != "" {
				t.Errorf("RenderFormula(%q, ...) mismatch (-want +got):\n%s", tt.version, diff)
			}
		})
	}
}

func TestRenderFormulaInvalidVersion(t *testing.T) {
	tests := []struct {
		name    string
		version string
	}{
		{name: "empty", version: ""},
		{name: "missing leading v", version: "0.2.0"},
		{name: "uppercase V", version: "V0.2.0"},
		{name: "missing patch", version: "v0.2"},
		{name: "four segments", version: "v0.2.0.1"},
		{name: "prerelease suffix", version: "v0.2.0-rc.1"},
		{name: "build metadata", version: "v0.2.0+build.1"},
		{name: "non-numeric segment", version: "v0.2.x"},
		{name: "leading whitespace", version: " v0.2.0"},
		{name: "trailing newline", version: "v0.2.0\n"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := homebrew.RenderFormula(tt.version, strings.NewReader(validTestChecksums))
			if !errors.Is(err, homebrew.ErrInvalidVersion) {
				t.Errorf("RenderFormula(%q, ...) error = %v, want errors.Is(_, %v)", tt.version, err, homebrew.ErrInvalidVersion)
			}
			if got != "" {
				t.Errorf("RenderFormula(%q, ...) output = %q, want empty string", tt.version, got)
			}
		})
	}
}

func TestRenderFormulaMissingArchive(t *testing.T) {
	tests := []struct {
		name        string
		checksums   string
		wantMissing []string
	}{
		{
			name:      "empty checksums",
			checksums: "",
			wantMissing: []string{
				"tinacloud-darwin-aarch64.tar.gz",
				"tinacloud-darwin-x86_64.tar.gz",
				"tinacloud-linux-aarch64.tar.gz",
				"tinacloud-linux-x86_64.tar.gz",
			},
		},
		{
			name: "missing darwin aarch64",
			checksums: "" +
				"2222222222222222222222222222222222222222222222222222222222222222  tinacloud-darwin-x86_64.tar.gz\n" +
				"3333333333333333333333333333333333333333333333333333333333333333  tinacloud-linux-aarch64.tar.gz\n" +
				"4444444444444444444444444444444444444444444444444444444444444444  tinacloud-linux-x86_64.tar.gz\n",
			wantMissing: []string{"tinacloud-darwin-aarch64.tar.gz"},
		},
		{
			name: "missing darwin x86_64",
			checksums: "" +
				"1111111111111111111111111111111111111111111111111111111111111111  tinacloud-darwin-aarch64.tar.gz\n" +
				"3333333333333333333333333333333333333333333333333333333333333333  tinacloud-linux-aarch64.tar.gz\n" +
				"4444444444444444444444444444444444444444444444444444444444444444  tinacloud-linux-x86_64.tar.gz\n",
			wantMissing: []string{"tinacloud-darwin-x86_64.tar.gz"},
		},
		{
			name: "missing linux aarch64",
			checksums: "" +
				"1111111111111111111111111111111111111111111111111111111111111111  tinacloud-darwin-aarch64.tar.gz\n" +
				"2222222222222222222222222222222222222222222222222222222222222222  tinacloud-darwin-x86_64.tar.gz\n" +
				"4444444444444444444444444444444444444444444444444444444444444444  tinacloud-linux-x86_64.tar.gz\n",
			wantMissing: []string{"tinacloud-linux-aarch64.tar.gz"},
		},
		{
			name: "missing linux x86_64",
			checksums: "" +
				"1111111111111111111111111111111111111111111111111111111111111111  tinacloud-darwin-aarch64.tar.gz\n" +
				"2222222222222222222222222222222222222222222222222222222222222222  tinacloud-darwin-x86_64.tar.gz\n" +
				"3333333333333333333333333333333333333333333333333333333333333333  tinacloud-linux-aarch64.tar.gz\n",
			wantMissing: []string{"tinacloud-linux-x86_64.tar.gz"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := homebrew.RenderFormula("v0.2.0", strings.NewReader(tt.checksums))
			if !errors.Is(err, homebrew.ErrMissingArchive) {
				t.Fatalf("RenderFormula(\"v0.2.0\", ...) error = %v, want errors.Is(_, %v)", err, homebrew.ErrMissingArchive)
			}
			for _, archive := range tt.wantMissing {
				if !strings.Contains(err.Error(), archive) {
					t.Errorf("RenderFormula(\"v0.2.0\", ...) error = %q, want substring %q", err.Error(), archive)
				}
			}
			if got != "" {
				t.Errorf("RenderFormula(\"v0.2.0\", ...) output = %q, want empty string", got)
			}
		})
	}
}

type failingReader struct {
	err error
}

func (r failingReader) Read([]byte) (int, error) {
	return 0, r.err
}

func TestRenderFormulaInvalidChecksums(t *testing.T) {
	otherThree := "" +
		"2222222222222222222222222222222222222222222222222222222222222222  tinacloud-darwin-x86_64.tar.gz\n" +
		"3333333333333333333333333333333333333333333333333333333333333333  tinacloud-linux-aarch64.tar.gz\n" +
		"4444444444444444444444444444444444444444444444444444444444444444  tinacloud-linux-x86_64.tar.gz\n"

	tests := []struct {
		name      string
		nilReader bool
		readErr   error
		checksums string
	}{
		{
			name:      "nil reader",
			nilReader: true,
		},
		{
			name:    "failing reader",
			readErr: errors.New("read failed"),
		},
		{
			name:      "short sha256 63 chars",
			checksums: strings.Repeat("1", 63) + "  tinacloud-darwin-aarch64.tar.gz\n" + otherThree,
		},
		{
			name:      "long sha256 65 chars",
			checksums: strings.Repeat("1", 65) + "  tinacloud-darwin-aarch64.tar.gz\n" + otherThree,
		},
		{
			name:      "non-hex character in sha256",
			checksums: strings.Repeat("1", 63) + "g  tinacloud-darwin-aarch64.tar.gz\n" + otherThree,
		},
		{
			name:      "single field line missing filename",
			checksums: strings.Repeat("1", 64) + "\n" + otherThree,
		},
		{
			name:      "three field line extra column",
			checksums: strings.Repeat("1", 64) + "  tinacloud-darwin-aarch64.tar.gz extra\n" + otherThree,
		},
		{
			name:      "dot-slash path prefix",
			checksums: strings.Repeat("1", 64) + "  ./tinacloud-darwin-aarch64.tar.gz\n" + otherThree,
		},
		{
			name:      "relative directory prefix",
			checksums: strings.Repeat("1", 64) + "  build/tinacloud-darwin-aarch64.tar.gz\n" + otherThree,
		},
		{
			name:      "parent traversal prefix",
			checksums: strings.Repeat("1", 64) + "  ../tinacloud-darwin-aarch64.tar.gz\n" + otherThree,
		},
		{
			name:      "absolute path prefix",
			checksums: strings.Repeat("1", 64) + "  /tmp/tinacloud-darwin-aarch64.tar.gz\n" + otherThree,
		},
		{
			name:      "backslash path prefix",
			checksums: strings.Repeat("1", 64) + `  build\tinacloud-darwin-aarch64.tar.gz` + "\n" + otherThree,
		},
		{
			name:      "binary mode asterisk prefix",
			checksums: strings.Repeat("1", 64) + " *tinacloud-darwin-aarch64.tar.gz\n" + otherThree,
		},
		{
			name:      "path prefix on extra archive",
			checksums: validTestChecksums + strings.Repeat("5", 64) + "  build/tinacloud-windows-x86_64.zip\n",
		},
		{
			name:      "duplicate required archive same digest",
			checksums: validTestChecksums + strings.Repeat("1", 64) + "  tinacloud-darwin-aarch64.tar.gz\n",
		},
		{
			name:      "duplicate required archive conflicting digest",
			checksums: validTestChecksums + strings.Repeat("9", 64) + "  tinacloud-darwin-aarch64.tar.gz\n",
		},
		{
			name: "duplicate extra archive",
			checksums: validTestChecksums +
				strings.Repeat("5", 64) + "  tinacloud-windows-x86_64.zip\n" +
				strings.Repeat("6", 64) + "  tinacloud-windows-x86_64.zip\n",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var r io.Reader
			switch {
			case tt.nilReader:
				r = nil
			case tt.readErr != nil:
				r = failingReader{err: tt.readErr}
			default:
				r = strings.NewReader(tt.checksums)
			}
			got, err := homebrew.RenderFormula("v0.2.0", r)
			if !errors.Is(err, homebrew.ErrInvalidChecksums) {
				t.Errorf("RenderFormula(\"v0.2.0\", ...) error = %v, want errors.Is(_, %v)", err, homebrew.ErrInvalidChecksums)
			}
			if got != "" {
				t.Errorf("RenderFormula(\"v0.2.0\", ...) output = %q, want empty string", got)
			}
		})
	}
}

func TestRenderFormulaRubySyntax(t *testing.T) {
	if _, err := exec.LookPath("ruby"); err != nil {
		t.Skip("ruby not installed; skipping Ruby syntax check")
	}

	formula, err := homebrew.RenderFormula("v0.2.0", strings.NewReader(validTestChecksums))
	if err != nil {
		t.Fatalf("RenderFormula(\"v0.2.0\", ...) returned unexpected error: %v", err)
	}

	cmd := exec.CommandContext(t.Context(), "ruby", "-c", "-")
	cmd.Stdin = strings.NewReader(formula)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("ruby -c - failed: %v\noutput:\n%s", err, string(out))
	}
}
