package scripts_test

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

type installerEnv struct {
	homeDir        string
	tmpDir         string
	releaseBaseURL string
	pathEnv        string
	installPath    string
	manPath        string
	version        string
}

func hostArchiveName(t *testing.T) string {
	t.Helper()

	var osName string
	switch runtime.GOOS {
	case "darwin", "linux":
		osName = runtime.GOOS
	default:
		t.Skipf("unsupported OS for install.sh test: %s", runtime.GOOS)
	}

	var archName string
	switch runtime.GOARCH {
	case "amd64":
		archName = "x86_64"
	case "arm64":
		archName = "aarch64"
	default:
		t.Skipf("unsupported architecture for install.sh test: %s", runtime.GOARCH)
	}

	return fmt.Sprintf("tinacloud-%s-%s.tar.gz", osName, archName)
}

func buildReleaseArchive(t *testing.T, version string, manPages map[string]string) ([]byte, string) {
	t.Helper()

	var buf bytes.Buffer
	gw := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gw)

	binContent := []byte(fmt.Sprintf("#!/bin/sh\nif [ \"${1:-}\" = \"-v\" ]; then\n  printf 'tinacloud version %s\\n'\n  exit 0\nfi\nexit 0\n", version))
	if err := tw.WriteHeader(&tar.Header{
		Name: "tinacloud",
		Mode: 0o755,
		Size: int64(len(binContent)),
	}); err != nil {
		t.Fatalf("WriteHeader(tinacloud): %v", err)
	}
	if _, err := tw.Write(binContent); err != nil {
		t.Fatalf("Write(tinacloud): %v", err)
	}

	if len(manPages) > 0 {
		if err := tw.WriteHeader(&tar.Header{
			Name:     "man/",
			Typeflag: tar.TypeDir,
			Mode:     0o755,
		}); err != nil {
			t.Fatalf("WriteHeader(man/): %v", err)
		}
		for name, body := range manPages {
			content := []byte(body)
			if err := tw.WriteHeader(&tar.Header{
				Name: "man/" + name,
				Mode: 0o644,
				Size: int64(len(content)),
			}); err != nil {
				t.Fatalf("WriteHeader(man/%s): %v", name, err)
			}
			if _, err := tw.Write(content); err != nil {
				t.Fatalf("Write(man/%s): %v", name, err)
			}
		}
	}

	if err := tw.Close(); err != nil {
		t.Fatalf("tar.Close(): %v", err)
	}
	if err := gw.Close(); err != nil {
		t.Fatalf("gzip.Close(): %v", err)
	}

	data := buf.Bytes()
	sum := sha256.Sum256(data)
	return data, fmt.Sprintf("%x", sum)
}

func newReleaseServer(t *testing.T, files map[string][]byte) *httptest.Server {
	t.Helper()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, ok := files[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.WriteHeader(http.StatusOK)
		if _, err := w.Write(body); err != nil {
			t.Errorf("http response write failed for %s: %v", r.URL.Path, err)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func runInstaller(t *testing.T, cfg installerEnv) (string, error) {
	t.Helper()

	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()

	cmd := exec.CommandContext(ctx, "bash", "install.sh")
	cmd.Stdin = strings.NewReader("")
	env := []string{
		"HOME=" + cfg.homeDir,
		"TMPDIR=" + cfg.tmpDir,
		"RELEASE_BASE_URL=" + cfg.releaseBaseURL,
		"NO_COLOR=1",
		"TERM=dumb",
	}
	if cfg.pathEnv != "" {
		env = append(env, "PATH="+cfg.pathEnv)
	} else {
		env = append(env, "PATH="+os.Getenv("PATH"))
	}
	if cfg.installPath != "" {
		env = append(env, "INSTALL_PATH="+cfg.installPath)
	}
	if cfg.manPath != "" {
		env = append(env, "MAN_PATH="+cfg.manPath)
	}
	if cfg.version != "" {
		env = append(env, "VERSION="+cfg.version)
	}
	cmd.Env = env

	out, err := cmd.CombinedOutput()
	return string(out), err
}

func assertDirEmpty(t *testing.T, dir string) {
	t.Helper()

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("os.ReadDir(%q): %v", dir, err)
	}
	if len(entries) != 0 {
		var names []string
		for _, entry := range entries {
			names = append(names, entry.Name())
		}
		t.Errorf("directory %q not empty; remaining entries: %v", dir, names)
	}
}

func assertPathNotExist(t *testing.T, path string) {
	t.Helper()

	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("os.Stat(%q) = %v, want not-exist error", path, err)
	}
}

type restrictedPathOptions struct {
	includeSha256sum bool
	includeShasum    bool
}

func writeExecutableScript(t *testing.T, path, content string) {
	t.Helper()

	if err := os.WriteFile(path, []byte(content), 0o700); err != nil {
		t.Fatalf("os.WriteFile(%q): %v", path, err)
	}
}

func shellSingleQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

func makeRestrictedPath(t *testing.T, opts restrictedPathOptions) (string, string) {
	t.Helper()

	binDir := t.TempDir()
	traceFile := filepath.Join(t.TempDir(), "sha-trace.txt")

	baseTools := []string{
		"curl", "tar", "gzip", "uname", "mktemp",
		"mkdir", "mv", "rm", "chmod", "dirname", "basename", "tr", "readlink",
	}
	for _, tool := range baseTools {
		toolPath, err := exec.LookPath(tool)
		if err != nil {
			t.Fatalf("exec.LookPath(%q): %v", tool, err)
		}
		if err := os.Symlink(toolPath, filepath.Join(binDir, tool)); err != nil {
			t.Fatalf("os.Symlink(%q): %v", tool, err)
		}
	}

	if opts.includeSha256sum {
		var body string
		if realPath, err := exec.LookPath("sha256sum"); err == nil {
			body = fmt.Sprintf("#!/bin/sh\nprintf 'sha256sum %%s\\n' \"$*\" >> %s\nexec %s \"$@\"\n",
				shellSingleQuote(traceFile), shellSingleQuote(realPath))
		} else if shasumPath, err := exec.LookPath("shasum"); err == nil {
			body = fmt.Sprintf("#!/bin/sh\nprintf 'sha256sum %%s\\n' \"$*\" >> %s\nexec %s -a 256 \"$@\"\n",
				shellSingleQuote(traceFile), shellSingleQuote(shasumPath))
		} else {
			t.Fatal("neither sha256sum nor shasum found on host")
		}
		writeExecutableScript(t, filepath.Join(binDir, "sha256sum"), body)
	}

	if opts.includeShasum {
		var body string
		if realPath, err := exec.LookPath("shasum"); err == nil {
			body = fmt.Sprintf("#!/bin/sh\nprintf 'shasum %%s\\n' \"$*\" >> %s\nexec %s \"$@\"\n",
				shellSingleQuote(traceFile), shellSingleQuote(realPath))
		} else if sha256sumPath, err := exec.LookPath("sha256sum"); err == nil {
			body = fmt.Sprintf("#!/bin/sh\nprintf 'shasum %%s\\n' \"$*\" >> %s\nif [ \"${1:-}\" != \"-a\" ] || [ \"${2:-}\" != \"256\" ]; then\n  exit 2\nfi\nshift 2\nexec %s \"$@\"\n",
				shellSingleQuote(traceFile), shellSingleQuote(sha256sumPath))
		} else {
			t.Fatal("neither shasum nor sha256sum found on host")
		}
		writeExecutableScript(t, filepath.Join(binDir, "shasum"), body)
	}

	return binDir, traceFile
}

func TestInstallDefaultUserLocal(t *testing.T) {
	archiveName := hostArchiveName(t)
	manPages := map[string]string{
		"tinacloud.1":      ".TH TINACLOUD 1\n",
		"tinacloud-auth.1": ".TH TINACLOUD-AUTH 1\n",
	}
	archiveData, checksum := buildReleaseArchive(t, "v0.2.0", manPages)
	checksumsBody := fmt.Sprintf("%s  %s\n", checksum, archiveName)

	srv := newReleaseServer(t, map[string][]byte{
		"/v0.2.0/" + archiveName: archiveData,
		"/v0.2.0/checksums.txt":  []byte(checksumsBody),
	})

	homeDir := t.TempDir()
	tmpDir := t.TempDir()
	defaultBinDir := filepath.Join(homeDir, ".local", "bin")
	defaultManDir := filepath.Join(homeDir, ".local", "share", "man", "man1")

	out, err := runInstaller(t, installerEnv{
		homeDir:        homeDir,
		tmpDir:         tmpDir,
		releaseBaseURL: srv.URL,
		pathEnv:        defaultBinDir + string(os.PathListSeparator) + os.Getenv("PATH"),
	})
	if err != nil {
		t.Fatalf("runInstaller() error = %v\noutput:\n%s", err, out)
	}

	installedBin := filepath.Join(defaultBinDir, "tinacloud")
	if info, statErr := os.Stat(installedBin); statErr != nil {
		t.Fatalf("installed binary missing at %q: %v", installedBin, statErr)
	} else if info.Mode()&0o111 == 0 {
		t.Errorf("installed binary %q is not executable: mode %v", installedBin, info.Mode())
	}

	for name, wantBody := range manPages {
		manFile := filepath.Join(defaultManDir, name)
		gotBody, readErr := os.ReadFile(manFile)
		if readErr != nil {
			t.Errorf("reading installed man page %q: %v", manFile, readErr)
			continue
		}
		if string(gotBody) != wantBody {
			t.Errorf("man page %q = %q, want %q", manFile, string(gotBody), wantBody)
		}
	}

	assertDirEmpty(t, tmpDir)

	wantSubstrings := []string{
		"tinacloud version v0.2.0",
		installedBin,
		filepath.Join(defaultManDir, "tinacloud*.1"),
		fmt.Sprintf("rm -f %s %s", installedBin, filepath.Join(defaultManDir, "tinacloud*.1")),
		"tinacloud auth logout",
	}
	for _, want := range wantSubstrings {
		if !strings.Contains(out, want) {
			t.Errorf("installer output missing %q\noutput:\n%s", want, out)
		}
	}

	unwantedSubstrings := []string{
		"WARNING:",
		"not found in $PATH",
		"shadows",
		"sudo",
	}
	for _, unwanted := range unwantedSubstrings {
		if strings.Contains(out, unwanted) {
			t.Errorf("installer output unexpectedly contains %q\noutput:\n%s", unwanted, out)
		}
	}
}

func TestInstallChecksumFailClosed(t *testing.T) {
	archiveName := hostArchiveName(t)
	archiveData, validChecksum := buildReleaseArchive(t, "v0.2.0", map[string]string{
		"tinacloud.1": ".TH TINACLOUD 1\n",
	})
	otherArchive := "tinacloud-other-arch.tar.gz"
	wrongChecksum := strings.Repeat("0", 64)
	if wrongChecksum == validChecksum {
		wrongChecksum = strings.Repeat("1", 64)
	}

	tests := []struct {
		name          string
		checksumsBody *string
	}{
		{
			name:          "missing checksums.txt",
			checksumsBody: nil,
		},
		{
			name:          "missing archive entry",
			checksumsBody: new(fmt.Sprintf("%s  %s\n", validChecksum, otherArchive)),
		},
		{
			name:          "mismatched checksum",
			checksumsBody: new(fmt.Sprintf("%s  %s\n", wrongChecksum, archiveName)),
		},
		{
			name:          "malformed checksum",
			checksumsBody: new(fmt.Sprintf("not-a-valid-sha256  %s\n", archiveName)),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			files := map[string][]byte{
				"/v0.2.0/" + archiveName: archiveData,
			}
			if tt.checksumsBody != nil {
				files["/v0.2.0/checksums.txt"] = []byte(*tt.checksumsBody)
			}
			srv := newReleaseServer(t, files)

			homeDir := t.TempDir()
			tmpDir := t.TempDir()
			installDir := filepath.Join(homeDir, ".local", "bin")
			manDir := filepath.Join(homeDir, ".local", "share", "man", "man1")

			out, err := runInstaller(t, installerEnv{
				homeDir:        homeDir,
				tmpDir:         tmpDir,
				releaseBaseURL: srv.URL,
				installPath:    installDir,
				manPath:        manDir,
			})
			if err == nil {
				t.Fatalf("runInstaller() succeeded, want non-zero error\noutput:\n%s", out)
			}

			assertPathNotExist(t, installDir)
			assertPathNotExist(t, manDir)
			assertDirEmpty(t, tmpDir)
		})
	}
}

func TestInstallSHA256Tools(t *testing.T) {
	archiveName := hostArchiveName(t)
	archiveData, checksum := buildReleaseArchive(t, "v0.2.0", map[string]string{
		"tinacloud.1": ".TH TINACLOUD 1\n",
	})

	t.Run("prefers sha256sum when available", func(t *testing.T) {
		srv := newReleaseServer(t, map[string][]byte{
			"/v0.2.0/" + archiveName: archiveData,
			"/v0.2.0/checksums.txt":  []byte(fmt.Sprintf("%s  %s\n", checksum, archiveName)),
		})
		homeDir := t.TempDir()
		tmpDir := t.TempDir()
		installDir := filepath.Join(homeDir, ".local", "bin")
		manDir := filepath.Join(homeDir, ".local", "share", "man", "man1")
		binDir, traceFile := makeRestrictedPath(t, restrictedPathOptions{
			includeSha256sum: true,
			includeShasum:    true,
		})

		out, err := runInstaller(t, installerEnv{
			homeDir:        homeDir,
			tmpDir:         tmpDir,
			releaseBaseURL: srv.URL,
			pathEnv:        installDir + string(os.PathListSeparator) + binDir,
			installPath:    installDir,
			manPath:        manDir,
		})
		if err != nil {
			t.Fatalf("runInstaller() error = %v\noutput:\n%s", err, out)
		}

		trace, readErr := os.ReadFile(traceFile)
		if readErr != nil {
			t.Fatalf("os.ReadFile(%q): %v", traceFile, readErr)
		}
		if !strings.Contains(string(trace), "sha256sum ") {
			t.Errorf("trace %q did not record sha256sum invocation", string(trace))
		}
		if strings.Contains(string(trace), "shasum ") {
			t.Errorf("trace %q unexpectedly recorded shasum invocation", string(trace))
		}
	})

	t.Run("falls back to shasum -a 256 when sha256sum is absent", func(t *testing.T) {
		checksumsBody := fmt.Sprintf("%s *%s\r\n", strings.ToUpper(checksum), archiveName)
		srv := newReleaseServer(t, map[string][]byte{
			"/v0.2.0/" + archiveName: archiveData,
			"/v0.2.0/checksums.txt":  []byte(checksumsBody),
		})
		homeDir := t.TempDir()
		tmpDir := t.TempDir()
		installDir := filepath.Join(homeDir, ".local", "bin")
		manDir := filepath.Join(homeDir, ".local", "share", "man", "man1")
		binDir, traceFile := makeRestrictedPath(t, restrictedPathOptions{
			includeSha256sum: false,
			includeShasum:    true,
		})

		out, err := runInstaller(t, installerEnv{
			homeDir:        homeDir,
			tmpDir:         tmpDir,
			releaseBaseURL: srv.URL,
			pathEnv:        installDir + string(os.PathListSeparator) + binDir,
			installPath:    installDir,
			manPath:        manDir,
		})
		if err != nil {
			t.Fatalf("runInstaller() error = %v\noutput:\n%s", err, out)
		}

		trace, readErr := os.ReadFile(traceFile)
		if readErr != nil {
			t.Fatalf("os.ReadFile(%q): %v", traceFile, readErr)
		}
		if !strings.Contains(string(trace), "shasum -a 256 ") {
			t.Errorf("trace %q did not record shasum -a 256 invocation", string(trace))
		}
	})

	t.Run("fails closed when neither sha256sum nor shasum is present", func(t *testing.T) {
		srv := newReleaseServer(t, map[string][]byte{
			"/v0.2.0/" + archiveName: archiveData,
			"/v0.2.0/checksums.txt":  []byte(fmt.Sprintf("%s  %s\n", checksum, archiveName)),
		})
		homeDir := t.TempDir()
		tmpDir := t.TempDir()
		installDir := filepath.Join(homeDir, ".local", "bin")
		manDir := filepath.Join(homeDir, ".local", "share", "man", "man1")
		binDir, _ := makeRestrictedPath(t, restrictedPathOptions{
			includeSha256sum: false,
			includeShasum:    false,
		})

		out, err := runInstaller(t, installerEnv{
			homeDir:        homeDir,
			tmpDir:         tmpDir,
			releaseBaseURL: srv.URL,
			pathEnv:        binDir,
			installPath:    installDir,
			manPath:        manDir,
		})
		if err == nil {
			t.Fatalf("runInstaller() succeeded without SHA256 tool, want error\noutput:\n%s", out)
		}
		if !strings.Contains(out, "sha256sum") || !strings.Contains(out, "shasum") {
			t.Errorf("error output %q should mention both sha256sum and shasum", out)
		}

		assertPathNotExist(t, installDir)
		assertPathNotExist(t, manDir)
		assertDirEmpty(t, tmpDir)
	})
}

func TestInstallUnwritablePathsNoSudo(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("skipping permission test when running as root")
	}

	archiveName := hostArchiveName(t)
	archiveData, checksum := buildReleaseArchive(t, "v0.2.0", map[string]string{
		"tinacloud.1": ".TH TINACLOUD 1\n",
	})

	tests := []struct {
		name      string
		wantVar   string
		setupDirs func(t *testing.T, homeDir string) (installDir, manDir string)
	}{
		{
			name:    "unwritable existing INSTALL_PATH",
			wantVar: "INSTALL_PATH",
			setupDirs: func(t *testing.T, homeDir string) (string, string) {
				t.Helper()
				installDir := filepath.Join(homeDir, "locked-bin")
				if err := os.MkdirAll(installDir, 0o750); err != nil {
					t.Fatalf("os.MkdirAll(%q): %v", installDir, err)
				}
				if err := os.Chmod(installDir, 0o555); err != nil {
					t.Fatalf("os.Chmod(%q): %v", installDir, err)
				}
				t.Cleanup(func() {
					_ = os.Chmod(installDir, 0o750)
				})
				manDir := filepath.Join(homeDir, "writable-man")
				return installDir, manDir
			},
		},
		{
			name:    "unwritable parent of non-existent nested INSTALL_PATH",
			wantVar: "INSTALL_PATH",
			setupDirs: func(t *testing.T, homeDir string) (string, string) {
				t.Helper()
				lockedParent := filepath.Join(homeDir, "locked-parent")
				if err := os.MkdirAll(lockedParent, 0o750); err != nil {
					t.Fatalf("os.MkdirAll(%q): %v", lockedParent, err)
				}
				if err := os.Chmod(lockedParent, 0o555); err != nil {
					t.Fatalf("os.Chmod(%q): %v", lockedParent, err)
				}
				t.Cleanup(func() {
					_ = os.Chmod(lockedParent, 0o750)
				})
				return filepath.Join(lockedParent, "nested", "bin"), filepath.Join(homeDir, "writable-man")
			},
		},
		{
			name:    "unwritable parent of non-existent nested MAN_PATH",
			wantVar: "MAN_PATH",
			setupDirs: func(t *testing.T, homeDir string) (string, string) {
				t.Helper()
				lockedParent := filepath.Join(homeDir, "locked-man-parent")
				if err := os.MkdirAll(lockedParent, 0o750); err != nil {
					t.Fatalf("os.MkdirAll(%q): %v", lockedParent, err)
				}
				if err := os.Chmod(lockedParent, 0o555); err != nil {
					t.Fatalf("os.Chmod(%q): %v", lockedParent, err)
				}
				t.Cleanup(func() {
					_ = os.Chmod(lockedParent, 0o750)
				})
				return filepath.Join(homeDir, "writable-bin"), filepath.Join(lockedParent, "share", "man", "man1")
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var requestCount atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				requestCount.Add(1)
				switch r.URL.Path {
				case "/v0.2.0/" + archiveName:
					w.WriteHeader(http.StatusOK)
					_, _ = w.Write(archiveData)
				case "/v0.2.0/checksums.txt":
					w.WriteHeader(http.StatusOK)
					_, _ = fmt.Fprintf(w, "%s  %s\n", checksum, archiveName)
				default:
					http.NotFound(w, r)
				}
			}))
			t.Cleanup(srv.Close)

			homeDir := t.TempDir()
			tmpDir := t.TempDir()
			installDir, manDir := tt.setupDirs(t, homeDir)

			sudoTrapDir := t.TempDir()
			sudoSentinel := filepath.Join(t.TempDir(), "sudo-was-invoked")
			sudoTrapScript := fmt.Sprintf("#!/bin/sh\n: > %s\nexit 99\n", shellSingleQuote(sudoSentinel))
			writeExecutableScript(t, filepath.Join(sudoTrapDir, "sudo"), sudoTrapScript)

			out, err := runInstaller(t, installerEnv{
				homeDir:        homeDir,
				tmpDir:         tmpDir,
				releaseBaseURL: srv.URL,
				pathEnv:        sudoTrapDir + string(os.PathListSeparator) + os.Getenv("PATH"),
				installPath:    installDir,
				manPath:        manDir,
			})
			if err == nil {
				t.Fatalf("runInstaller() succeeded on unwritable path, want non-zero error\noutput:\n%s", out)
			}

			assertPathNotExist(t, sudoSentinel)
			if got := requestCount.Load(); got != 0 {
				t.Errorf("expected upfront writability check before downloads, got %d HTTP requests", got)
			}
			if !strings.Contains(out, tt.wantVar) {
				t.Errorf("error output missing guidance variable %q\noutput:\n%s", tt.wantVar, out)
			}
			if !strings.Contains(out, "not writable") || !strings.Contains(out, "releases") {
				t.Errorf("error output missing clear writable-path/manual-install guidance\noutput:\n%s", out)
			}
			assertDirEmpty(t, tmpDir)
			if tt.wantVar == "MAN_PATH" {
				assertPathNotExist(t, installDir)
			}
		})
	}
}

func TestInstallMissingFromPATH(t *testing.T) {
	archiveName := hostArchiveName(t)
	archiveData, checksum := buildReleaseArchive(t, "v0.2.0", map[string]string{
		"tinacloud.1": ".TH TINACLOUD 1\n",
	})
	srv := newReleaseServer(t, map[string][]byte{
		"/v0.2.0/" + archiveName: archiveData,
		"/v0.2.0/checksums.txt":  []byte(fmt.Sprintf("%s  %s\n", checksum, archiveName)),
	})

	homeDir := t.TempDir()
	tmpDir := t.TempDir()
	installDir := filepath.Join(homeDir, ".local", "bin")
	manDir := filepath.Join(homeDir, ".local", "share", "man", "man1")
	prefixTrapDir := installDir + "2"
	if err := os.MkdirAll(prefixTrapDir, 0o750); err != nil {
		t.Fatalf("os.MkdirAll(%q): %v", prefixTrapDir, err)
	}
	restrictedBinDir, _ := makeRestrictedPath(t, restrictedPathOptions{
		includeSha256sum: true,
		includeShasum:    true,
	})

	out, err := runInstaller(t, installerEnv{
		homeDir:        homeDir,
		tmpDir:         tmpDir,
		releaseBaseURL: srv.URL,
		pathEnv:        prefixTrapDir + string(os.PathListSeparator) + restrictedBinDir,
		installPath:    installDir,
		manPath:        manDir,
	})
	if err != nil {
		t.Fatalf("runInstaller() error = %v\noutput:\n%s", err, out)
	}

	if !strings.Contains(out, "tinacloud version v0.2.0") {
		t.Errorf("output missing direct binary verification\noutput:\n%s", out)
	}
	if !strings.Contains(out, "WARNING:") || !strings.Contains(out, fmt.Sprintf("export PATH=%q", installDir+":$PATH")) {
		t.Errorf("output missing PATH guidance for %q\noutput:\n%s", installDir, out)
	}
	if strings.Contains(out, "shadows") {
		t.Errorf("output unexpectedly contains shadowing warning\noutput:\n%s", out)
	}
}

func TestInstallShadowingBinary(t *testing.T) {
	archiveName := hostArchiveName(t)
	archiveData, checksum := buildReleaseArchive(t, "v0.2.0", map[string]string{
		"tinacloud.1": ".TH TINACLOUD 1\n",
	})

	t.Run("warns when earlier binary on PATH shadows installed binary", func(t *testing.T) {
		srv := newReleaseServer(t, map[string][]byte{
			"/v0.2.0/" + archiveName: archiveData,
			"/v0.2.0/checksums.txt":  []byte(fmt.Sprintf("%s  %s\n", checksum, archiveName)),
		})

		homeDir := t.TempDir()
		tmpDir := t.TempDir()
		installDir := filepath.Join(homeDir, ".local", "bin")
		manDir := filepath.Join(homeDir, ".local", "share", "man", "man1")

		oldBinDir := t.TempDir()
		oldBin := filepath.Join(oldBinDir, "tinacloud")
		writeExecutableScript(t, oldBin, "#!/bin/sh\nprintf 'tinacloud version v0.1.0\\n'\n")

		restrictedBinDir, _ := makeRestrictedPath(t, restrictedPathOptions{
			includeSha256sum: true,
			includeShasum:    true,
		})

		out, err := runInstaller(t, installerEnv{
			homeDir:        homeDir,
			tmpDir:         tmpDir,
			releaseBaseURL: srv.URL,
			pathEnv:        oldBinDir + string(os.PathListSeparator) + installDir + string(os.PathListSeparator) + restrictedBinDir,
			installPath:    installDir,
			manPath:        manDir,
		})
		if err != nil {
			t.Fatalf("runInstaller() error = %v\noutput:\n%s", err, out)
		}

		if !strings.Contains(out, "tinacloud version v0.2.0") {
			t.Errorf("output did not verify newly installed v0.2.0 binary\noutput:\n%s", out)
		}
		if strings.Contains(out, "tinacloud version v0.1.0") {
			t.Errorf("installer verified stale shadowing v0.1.0 binary instead of new install\noutput:\n%s", out)
		}
		if !strings.Contains(out, "WARNING:") || !strings.Contains(out, "shadows") {
			t.Errorf("output missing shadowing binary warning\noutput:\n%s", out)
		}
		if !strings.Contains(out, "rm "+oldBin) {
			t.Errorf("output missing exact removal command %q\noutput:\n%s", "rm "+oldBin, out)
		}
		if strings.Contains(out, "is not in your PATH") {
			t.Errorf("output unexpectedly warned about missing PATH\noutput:\n%s", out)
		}
	})

	t.Run("does not warn when PATH and INSTALL_PATH resolve to same symlink target", func(t *testing.T) {
		srv := newReleaseServer(t, map[string][]byte{
			"/v0.2.0/" + archiveName: archiveData,
			"/v0.2.0/checksums.txt":  []byte(fmt.Sprintf("%s  %s\n", checksum, archiveName)),
		})

		baseDir := t.TempDir()
		realBinDir := filepath.Join(baseDir, "real-bin")
		if err := os.MkdirAll(realBinDir, 0o750); err != nil {
			t.Fatalf("os.MkdirAll(%q): %v", realBinDir, err)
		}
		linkBinDir := filepath.Join(baseDir, "link-bin")
		if err := os.Symlink(realBinDir, linkBinDir); err != nil {
			t.Fatalf("os.Symlink(%q, %q): %v", realBinDir, linkBinDir, err)
		}

		homeDir := t.TempDir()
		tmpDir := t.TempDir()
		manDir := filepath.Join(homeDir, ".local", "share", "man", "man1")
		restrictedBinDir, _ := makeRestrictedPath(t, restrictedPathOptions{
			includeSha256sum: true,
			includeShasum:    true,
		})

		out, err := runInstaller(t, installerEnv{
			homeDir:        homeDir,
			tmpDir:         tmpDir,
			releaseBaseURL: srv.URL,
			pathEnv:        realBinDir + string(os.PathListSeparator) + restrictedBinDir,
			installPath:    linkBinDir,
			manPath:        manDir,
		})
		if err != nil {
			t.Fatalf("runInstaller() error = %v\noutput:\n%s", err, out)
		}

		if strings.Contains(out, "WARNING:") || strings.Contains(out, "shadows") || strings.Contains(out, "export PATH=") {
			t.Errorf("symlink-equivalent PATH and INSTALL_PATH triggered unexpected warning\noutput:\n%s", out)
		}
	})
}

func TestInstallCustomPathsAndUninstallCommand(t *testing.T) {
	archiveName := hostArchiveName(t)
	manPages := map[string]string{
		"tinacloud.1":                ".TH TINACLOUD 1\n",
		"tinacloud-project-create.1": ".TH TINACLOUD-PROJECT-CREATE 1\n",
	}
	archiveData, checksum := buildReleaseArchive(t, "v1.2.3", manPages)
	srv := newReleaseServer(t, map[string][]byte{
		"/v1.2.3/" + archiveName: archiveData,
		"/v1.2.3/checksums.txt":  []byte(fmt.Sprintf("%s  %s\n", checksum, archiveName)),
	})

	t.Run("custom version and paths with reinstall without sleep", func(t *testing.T) {
		homeDir := t.TempDir()
		tmpDir := t.TempDir()
		installDir := filepath.Join(homeDir, "custom", "bin")
		manDir := filepath.Join(homeDir, "custom", "man1")
		if err := os.MkdirAll(installDir, 0o750); err != nil {
			t.Fatalf("os.MkdirAll(%q): %v", installDir, err)
		}
		installedBin := filepath.Join(installDir, "tinacloud")
		writeExecutableScript(t, installedBin, "#!/bin/sh\nprintf 'tinacloud version v0.1.0\\n'\n")

		restrictedBinDir, _ := makeRestrictedPath(t, restrictedPathOptions{
			includeSha256sum: true,
			includeShasum:    true,
		})

		start := time.Now()
		out, err := runInstaller(t, installerEnv{
			homeDir:        homeDir,
			tmpDir:         tmpDir,
			releaseBaseURL: srv.URL,
			pathEnv:        installDir + string(os.PathListSeparator) + restrictedBinDir,
			installPath:    installDir,
			manPath:        manDir,
			version:        "v1.2.3",
		})
		elapsed := time.Since(start)
		if err != nil {
			t.Fatalf("runInstaller() error = %v\noutput:\n%s", err, out)
		}
		if elapsed >= 2*time.Second {
			t.Errorf("reinstall took %v, want < 2s (no artificial sleep)", elapsed)
		}
		if !strings.Contains(out, "tinacloud version v1.2.3") {
			t.Errorf("output missing upgraded version v1.2.3\noutput:\n%s", out)
		}
		if strings.Contains(out, "Downloading again") || strings.Contains(out, "shadows") {
			t.Errorf("reinstall output contained unexpected banner or shadow warning\noutput:\n%s", out)
		}

		wantUninstall := fmt.Sprintf("rm -f %s %s/tinacloud*.1", installedBin, manDir)
		if !strings.Contains(out, wantUninstall) {
			t.Errorf("output missing tailored uninstall command %q\noutput:\n%s", wantUninstall, out)
		}

		matches, globErr := filepath.Glob(filepath.Join(manDir, "tinacloud*.1"))
		if globErr != nil {
			t.Fatalf("filepath.Glob(): %v", globErr)
		}
		if len(matches) != len(manPages) {
			t.Errorf("glob matched %d man pages (%v), want %d", len(matches), matches, len(manPages))
		}
		assertDirEmpty(t, tmpDir)
	})

	t.Run("quotes paths with spaces in uninstall and shadowing commands", func(t *testing.T) {
		baseDir := t.TempDir()
		homeDir := t.TempDir()
		tmpDir := t.TempDir()
		installDir := filepath.Join(baseDir, "my bin", "bin")
		manDir := filepath.Join(baseDir, "my man", "man1")
		oldBinDir := filepath.Join(baseDir, "old bin")
		if err := os.MkdirAll(oldBinDir, 0o750); err != nil {
			t.Fatalf("os.MkdirAll(%q): %v", oldBinDir, err)
		}
		oldBin := filepath.Join(oldBinDir, "tinacloud")
		writeExecutableScript(t, oldBin, "#!/bin/sh\nprintf 'tinacloud version v0.1.0\\n'\n")

		restrictedBinDir, _ := makeRestrictedPath(t, restrictedPathOptions{
			includeSha256sum: true,
			includeShasum:    true,
		})

		out, err := runInstaller(t, installerEnv{
			homeDir:        homeDir,
			tmpDir:         tmpDir,
			releaseBaseURL: srv.URL,
			pathEnv:        oldBinDir + string(os.PathListSeparator) + installDir + string(os.PathListSeparator) + restrictedBinDir,
			installPath:    installDir,
			manPath:        manDir,
			version:        "v1.2.3",
		})
		if err != nil {
			t.Fatalf("runInstaller() error = %v\noutput:\n%s", err, out)
		}

		installedBin := filepath.Join(installDir, "tinacloud")
		wantShadowRm := "rm " + shellSingleQuote(oldBin)
		if !strings.Contains(out, wantShadowRm) {
			t.Errorf("output missing quoted shadow removal command %q\noutput:\n%s", wantShadowRm, out)
		}

		wantUninstall := fmt.Sprintf("rm -f %s %s/tinacloud*.1", shellSingleQuote(installedBin), shellSingleQuote(manDir))
		if !strings.Contains(out, wantUninstall) {
			t.Errorf("output missing quoted uninstall command %q\noutput:\n%s", wantUninstall, out)
		}
		assertDirEmpty(t, tmpDir)
	})
}
