package scripts_test

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"errors"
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

func defaultInstallVersion(t *testing.T) string {
	t.Helper()

	data, err := os.ReadFile("install.sh")
	if err != nil {
		t.Fatalf("os.ReadFile(%q) error = %v, want nil", "install.sh", err)
	}
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSuffix(line, "\r")
		after, hasPrefix := strings.CutPrefix(line, `DEFAULT_VERSION="`)
		if !hasPrefix {
			continue
		}
		if version, hasSuffix := strings.CutSuffix(after, `"`); hasSuffix && version != "" {
			return version
		}
	}
	t.Fatal(`install.sh does not define DEFAULT_VERSION="<version>"`)
	return ""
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
			t.Errorf("w.Write(%q) error = %v, want nil", r.URL.Path, err)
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

func checkDirEmpty(dir string) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return fmt.Errorf("os.ReadDir(%q) error = %v, want nil", dir, err)
	}
	if len(entries) != 0 {
		var names []string
		for _, entry := range entries {
			names = append(names, entry.Name())
		}
		return fmt.Errorf("os.ReadDir(%q) = %v, want empty", dir, names)
	}
	return nil
}

func checkPathNotExist(path string) error {
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("os.Stat(%q) error = %v, want %v", path, err, os.ErrNotExist)
	}
	return nil
}

func makeReadOnlyDir(t *testing.T, path string) {
	t.Helper()

	if err := os.MkdirAll(path, 0o750); err != nil {
		t.Fatalf("os.MkdirAll(%q, 0o750) error = %v, want nil", path, err)
	}
	if err := os.Chmod(path, 0o555); err != nil {
		t.Fatalf("os.Chmod(%q, 0o555) error = %v, want nil", path, err)
	}
	t.Cleanup(func() {
		if err := os.Chmod(path, 0o750); err != nil && !errors.Is(err, os.ErrNotExist) {
			t.Errorf("cleanup os.Chmod(%q, 0o750) error = %v, want nil", path, err)
		}
	})
}

type restrictedPathOptions struct {
	includeSha256sum bool
	includeShasum    bool
}

func writeExecutableScript(t *testing.T, path, content string) {
	t.Helper()

	if err := os.WriteFile(path, []byte(content), 0o700); err != nil {
		t.Fatalf("os.WriteFile(%q) error = %v, want nil", path, err)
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
			t.Fatalf("exec.LookPath(%q) error = %v, want nil", tool, err)
		}
		linkPath := filepath.Join(binDir, tool)
		if err = os.Symlink(toolPath, linkPath); err != nil {
			t.Fatalf("os.Symlink(%q, %q) error = %v, want nil", toolPath, linkPath, err)
		}
	}

	if opts.includeSha256sum {
		var body string
		if realPath, err := exec.LookPath("sha256sum"); err == nil {
			body = fmt.Sprintf("#!/bin/sh\nprintf 'sha256sum %%s\\n' \"$*\" >> %s\nexec %s \"$@\"\n",
				shellSingleQuote(traceFile), shellSingleQuote(realPath))
		} else {
			shasumPath, fallbackErr := exec.LookPath("shasum")
			if fallbackErr != nil {
				t.Fatal("neither sha256sum nor shasum found on host")
			}
			body = fmt.Sprintf("#!/bin/sh\nprintf 'sha256sum %%s\\n' \"$*\" >> %s\nexec %s -a 256 \"$@\"\n",
				shellSingleQuote(traceFile), shellSingleQuote(shasumPath))
		}
		writeExecutableScript(t, filepath.Join(binDir, "sha256sum"), body)
	}

	if opts.includeShasum {
		var body string
		if realPath, err := exec.LookPath("shasum"); err == nil {
			body = fmt.Sprintf("#!/bin/sh\nprintf 'shasum %%s\\n' \"$*\" >> %s\nexec %s \"$@\"\n",
				shellSingleQuote(traceFile), shellSingleQuote(realPath))
		} else {
			sha256sumPath, fallbackErr := exec.LookPath("sha256sum")
			if fallbackErr != nil {
				t.Fatal("neither shasum nor sha256sum found on host")
			}
			body = fmt.Sprintf("#!/bin/sh\nprintf 'shasum %%s\\n' \"$*\" >> %s\nif [ \"${1:-}\" != \"-a\" ] || [ \"${2:-}\" != \"256\" ]; then\n  exit 2\nfi\nshift 2\nexec %s \"$@\"\n",
				shellSingleQuote(traceFile), shellSingleQuote(sha256sumPath))
		}
		writeExecutableScript(t, filepath.Join(binDir, "shasum"), body)
	}

	return binDir, traceFile
}

func TestInstallDefaultUserLocal(t *testing.T) {
	defaultVersion := defaultInstallVersion(t)
	archiveName := hostArchiveName(t)
	manPages := map[string]string{
		"tinacloud.1":      ".TH TINACLOUD 1\n",
		"tinacloud-auth.1": ".TH TINACLOUD-AUTH 1\n",
	}
	archiveData, checksum := buildReleaseArchive(t, defaultVersion, manPages)
	checksumsBody := fmt.Sprintf("%s  %s\n", checksum, archiveName)

	srv := newReleaseServer(t, map[string][]byte{
		"/" + defaultVersion + "/" + archiveName: archiveData,
		"/" + defaultVersion + "/checksums.txt":  []byte(checksumsBody),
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
		t.Fatalf("runInstaller(home=%q) error = %v, want nil\noutput:\n%s", homeDir, err, out)
	}

	installedBin := filepath.Join(defaultBinDir, "tinacloud")
	if info, statErr := os.Stat(installedBin); statErr != nil {
		t.Fatalf("os.Stat(%q) error = %v, want nil", installedBin, statErr)
	} else if info.Mode()&0o111 == 0 {
		t.Errorf("os.Stat(%q).Mode() = %v, want executable mode (0o111 bits set)", installedBin, info.Mode())
	}

	for name, wantBody := range manPages {
		manFile := filepath.Join(defaultManDir, name)
		gotBody, readErr := os.ReadFile(manFile)
		if readErr != nil {
			t.Errorf("os.ReadFile(%q) error = %v, want nil", manFile, readErr)
			continue
		}
		if string(gotBody) != wantBody {
			t.Errorf("os.ReadFile(%q) = %q, want %q", manFile, string(gotBody), wantBody)
		}
	}

	if checkErr := checkDirEmpty(tmpDir); checkErr != nil {
		t.Error(checkErr)
	}

	wantSubstrings := []string{
		"tinacloud version " + defaultVersion,
		installedBin,
		filepath.Join(defaultManDir, "tinacloud*.1"),
		fmt.Sprintf("rm -f %s %s", installedBin, filepath.Join(defaultManDir, "tinacloud*.1")),
		"tinacloud auth logout",
	}
	for _, want := range wantSubstrings {
		if !strings.Contains(out, want) {
			t.Errorf("runInstaller(home=%q) output:\n%s\nwant substring %q", homeDir, out, want)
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
			t.Errorf("runInstaller(home=%q) output:\n%s\ndid not want substring %q", homeDir, out, unwanted)
		}
	}
}

func TestInstallChecksumFailClosed(t *testing.T) {
	defaultVersion := defaultInstallVersion(t)
	archiveName := hostArchiveName(t)
	archiveData, validChecksum := buildReleaseArchive(t, defaultVersion, map[string]string{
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
				"/" + defaultVersion + "/" + archiveName: archiveData,
			}
			if tt.checksumsBody != nil {
				files["/"+defaultVersion+"/checksums.txt"] = []byte(*tt.checksumsBody)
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
				t.Fatalf("runInstaller(%q) error = nil, want non-zero error\noutput:\n%s", tt.name, out)
			}
			if tt.checksumsBody == nil && (!strings.Contains(out, "v0.3.0 and earlier") || !strings.Contains(out, "download and install it manually")) {
				t.Errorf("runInstaller(%q) output = %q, want guidance for releases without checksums", tt.name, out)
			}

			if checkErr := checkPathNotExist(installDir); checkErr != nil {
				t.Error(checkErr)
			}
			if checkErr := checkPathNotExist(manDir); checkErr != nil {
				t.Error(checkErr)
			}
			if checkErr := checkDirEmpty(tmpDir); checkErr != nil {
				t.Error(checkErr)
			}
		})
	}
}

func TestInstallSHA256Tools(t *testing.T) {
	defaultVersion := defaultInstallVersion(t)
	archiveName := hostArchiveName(t)
	archiveData, checksum := buildReleaseArchive(t, defaultVersion, map[string]string{
		"tinacloud.1": ".TH TINACLOUD 1\n",
	})

	t.Run("prefers sha256sum when available", func(t *testing.T) {
		srv := newReleaseServer(t, map[string][]byte{
			"/" + defaultVersion + "/" + archiveName: archiveData,
			"/" + defaultVersion + "/checksums.txt":  []byte(fmt.Sprintf("%s  %s\n", checksum, archiveName)),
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
			t.Fatalf("runInstaller(sha256sum+shasum) error = %v, want nil\noutput:\n%s", err, out)
		}

		trace, readErr := os.ReadFile(traceFile)
		if readErr != nil {
			t.Fatalf("os.ReadFile(%q) error = %v, want nil", traceFile, readErr)
		}
		if !strings.Contains(string(trace), "sha256sum ") {
			t.Errorf("os.ReadFile(%q) = %q, want substring %q", traceFile, string(trace), "sha256sum ")
		}
		if strings.Contains(string(trace), "shasum ") {
			t.Errorf("os.ReadFile(%q) = %q, did not want substring %q", traceFile, string(trace), "shasum ")
		}
	})

	t.Run("falls back to shasum -a 256 when sha256sum is absent", func(t *testing.T) {
		checksumsBody := fmt.Sprintf("%s *%s\r\n", strings.ToUpper(checksum), archiveName)
		srv := newReleaseServer(t, map[string][]byte{
			"/" + defaultVersion + "/" + archiveName: archiveData,
			"/" + defaultVersion + "/checksums.txt":  []byte(checksumsBody),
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
			t.Fatalf("runInstaller(shasum-only) error = %v, want nil\noutput:\n%s", err, out)
		}

		trace, readErr := os.ReadFile(traceFile)
		if readErr != nil {
			t.Fatalf("os.ReadFile(%q) error = %v, want nil", traceFile, readErr)
		}
		if !strings.Contains(string(trace), "shasum -a 256 ") {
			t.Errorf("os.ReadFile(%q) = %q, want substring %q", traceFile, string(trace), "shasum -a 256 ")
		}
	})

	t.Run("fails closed when neither sha256sum nor shasum is present", func(t *testing.T) {
		srv := newReleaseServer(t, map[string][]byte{
			"/" + defaultVersion + "/" + archiveName: archiveData,
			"/" + defaultVersion + "/checksums.txt":  []byte(fmt.Sprintf("%s  %s\n", checksum, archiveName)),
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
			t.Fatalf("runInstaller(no sha256 tool) error = nil, want non-zero error\noutput:\n%s", out)
		}
		if !strings.Contains(out, "sha256sum") || !strings.Contains(out, "shasum") {
			t.Errorf("runInstaller(no sha256 tool) output = %q, want substrings %q and %q", out, "sha256sum", "shasum")
		}

		if checkErr := checkPathNotExist(installDir); checkErr != nil {
			t.Error(checkErr)
		}
		if checkErr := checkPathNotExist(manDir); checkErr != nil {
			t.Error(checkErr)
		}
		if checkErr := checkDirEmpty(tmpDir); checkErr != nil {
			t.Error(checkErr)
		}
	})
}

func TestInstallUnwritablePathsNoSudo(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("skipping permission test when running as root")
	}

	defaultVersion := defaultInstallVersion(t)
	archiveName := hostArchiveName(t)
	archiveData, checksum := buildReleaseArchive(t, defaultVersion, map[string]string{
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
				makeReadOnlyDir(t, installDir)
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
				makeReadOnlyDir(t, lockedParent)
				return filepath.Join(lockedParent, "nested", "bin"), filepath.Join(homeDir, "writable-man")
			},
		},
		{
			name:    "unwritable parent of non-existent nested MAN_PATH",
			wantVar: "MAN_PATH",
			setupDirs: func(t *testing.T, homeDir string) (string, string) {
				t.Helper()
				lockedParent := filepath.Join(homeDir, "locked-man-parent")
				makeReadOnlyDir(t, lockedParent)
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
				case "/" + defaultVersion + "/" + archiveName:
					w.WriteHeader(http.StatusOK)
					if _, writeErr := w.Write(archiveData); writeErr != nil {
						t.Errorf("w.Write(%q) error = %v, want nil", r.URL.Path, writeErr)
					}
				case "/" + defaultVersion + "/checksums.txt":
					w.WriteHeader(http.StatusOK)
					if _, writeErr := fmt.Fprintf(w, "%s  %s\n", checksum, archiveName); writeErr != nil {
						t.Errorf("fmt.Fprintf(%q) error = %v, want nil", r.URL.Path, writeErr)
					}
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
				t.Fatalf("runInstaller(%q) error = nil, want non-zero error\noutput:\n%s", tt.name, out)
			}

			if checkErr := checkPathNotExist(sudoSentinel); checkErr != nil {
				t.Error(checkErr)
			}
			if got := requestCount.Load(); got != 0 {
				t.Errorf("release server request count for %q = %d, want 0", tt.name, got)
			}
			if !strings.Contains(out, tt.wantVar) {
				t.Errorf("runInstaller(%q) output:\n%s\nwant substring %q", tt.name, out, tt.wantVar)
			}
			if !strings.Contains(out, "not writable") || !strings.Contains(out, "releases") {
				t.Errorf("runInstaller(%q) output:\n%s\nwant substrings %q and %q", tt.name, out, "not writable", "releases")
			}
			if checkErr := checkDirEmpty(tmpDir); checkErr != nil {
				t.Error(checkErr)
			}
			if tt.wantVar == "MAN_PATH" {
				if checkErr := checkPathNotExist(installDir); checkErr != nil {
					t.Error(checkErr)
				}
			}
		})
	}
}

func TestInstallMissingFromPATH(t *testing.T) {
	defaultVersion := defaultInstallVersion(t)
	archiveName := hostArchiveName(t)
	archiveData, checksum := buildReleaseArchive(t, defaultVersion, map[string]string{
		"tinacloud.1": ".TH TINACLOUD 1\n",
	})
	srv := newReleaseServer(t, map[string][]byte{
		"/" + defaultVersion + "/" + archiveName: archiveData,
		"/" + defaultVersion + "/checksums.txt":  []byte(fmt.Sprintf("%s  %s\n", checksum, archiveName)),
	})

	homeDir := t.TempDir()
	tmpDir := t.TempDir()
	installDir := filepath.Join(homeDir, ".local", "bin")
	manDir := filepath.Join(homeDir, ".local", "share", "man", "man1")
	prefixTrapDir := installDir + "2"
	if err := os.MkdirAll(prefixTrapDir, 0o750); err != nil {
		t.Fatalf("os.MkdirAll(%q, 0o750) error = %v, want nil", prefixTrapDir, err)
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
		t.Fatalf("runInstaller(installPath=%q) error = %v, want nil\noutput:\n%s", installDir, err, out)
	}

	wantVersion := "tinacloud version " + defaultVersion
	if !strings.Contains(out, wantVersion) {
		t.Errorf("runInstaller(installPath=%q) output:\n%s\nwant substring %q", installDir, out, wantVersion)
	}
	wantExport := fmt.Sprintf("export PATH=%q", installDir+":$PATH")
	if !strings.Contains(out, "WARNING:") || !strings.Contains(out, wantExport) {
		t.Errorf("runInstaller(installPath=%q) output:\n%s\nwant substrings %q and %q", installDir, out, "WARNING:", wantExport)
	}
	if strings.Contains(out, "shadows") {
		t.Errorf("runInstaller(installPath=%q) output:\n%s\ndid not want substring %q", installDir, out, "shadows")
	}
}

func TestInstallShadowingBinary(t *testing.T) {
	defaultVersion := defaultInstallVersion(t)
	archiveName := hostArchiveName(t)
	archiveData, checksum := buildReleaseArchive(t, defaultVersion, map[string]string{
		"tinacloud.1": ".TH TINACLOUD 1\n",
	})

	t.Run("warns when earlier binary on PATH shadows installed binary", func(t *testing.T) {
		srv := newReleaseServer(t, map[string][]byte{
			"/" + defaultVersion + "/" + archiveName: archiveData,
			"/" + defaultVersion + "/checksums.txt":  []byte(fmt.Sprintf("%s  %s\n", checksum, archiveName)),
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
			t.Fatalf("runInstaller(shadow=%q) error = %v, want nil\noutput:\n%s", oldBin, err, out)
		}

		wantVersion := "tinacloud version " + defaultVersion
		if !strings.Contains(out, wantVersion) {
			t.Errorf("runInstaller(shadow=%q) output:\n%s\nwant substring %q", oldBin, out, wantVersion)
		}
		if strings.Contains(out, "tinacloud version v0.1.0") {
			t.Errorf("runInstaller(shadow=%q) output:\n%s\ndid not want substring %q", oldBin, out, "tinacloud version v0.1.0")
		}
		if !strings.Contains(out, "WARNING:") || !strings.Contains(out, "shadows") {
			t.Errorf("runInstaller(shadow=%q) output:\n%s\nwant substrings %q and %q", oldBin, out, "WARNING:", "shadows")
		}
		wantRm := "rm " + oldBin
		if !strings.Contains(out, wantRm) {
			t.Errorf("runInstaller(shadow=%q) output:\n%s\nwant substring %q", oldBin, out, wantRm)
		}
		if strings.Contains(out, "is not in your PATH") {
			t.Errorf("runInstaller(shadow=%q) output:\n%s\ndid not want substring %q", oldBin, out, "is not in your PATH")
		}
	})

	t.Run("advises brew uninstall when shadowing symlink targets Homebrew Cellar", func(t *testing.T) {
		srv := newReleaseServer(t, map[string][]byte{
			"/" + defaultVersion + "/" + archiveName: archiveData,
			"/" + defaultVersion + "/checksums.txt":  []byte(fmt.Sprintf("%s  %s\n", checksum, archiveName)),
		})

		homeDir := t.TempDir()
		tmpDir := t.TempDir()
		installDir := filepath.Join(homeDir, ".local", "bin")
		manDir := filepath.Join(homeDir, ".local", "share", "man", "man1")

		homebrewRoot := t.TempDir()
		brewBinDir := filepath.Join(homebrewRoot, "bin")
		cellarBinDir := filepath.Join(homebrewRoot, "Cellar", "tinacloud", "0.2.0", "bin")
		if err := os.MkdirAll(brewBinDir, 0o750); err != nil {
			t.Fatalf("os.MkdirAll(%q, 0o750) error = %v, want nil", brewBinDir, err)
		}
		if err := os.MkdirAll(cellarBinDir, 0o750); err != nil {
			t.Fatalf("os.MkdirAll(%q, 0o750) error = %v, want nil", cellarBinDir, err)
		}

		cellarBin := filepath.Join(cellarBinDir, "tinacloud")
		writeExecutableScript(t, cellarBin, "#!/bin/sh\nprintf 'tinacloud version v0.1.0\\n'\n")

		brewSymlink := filepath.Join(brewBinDir, "tinacloud")
		symlinkTarget := filepath.Join("..", "Cellar", "tinacloud", "0.2.0", "bin", "tinacloud")
		if err := os.Symlink(symlinkTarget, brewSymlink); err != nil {
			t.Fatalf("os.Symlink(%q, %q) error = %v, want nil", symlinkTarget, brewSymlink, err)
		}

		restrictedBinDir, _ := makeRestrictedPath(t, restrictedPathOptions{
			includeSha256sum: true,
			includeShasum:    true,
		})

		out, err := runInstaller(t, installerEnv{
			homeDir:        homeDir,
			tmpDir:         tmpDir,
			releaseBaseURL: srv.URL,
			pathEnv:        brewBinDir + string(os.PathListSeparator) + installDir + string(os.PathListSeparator) + restrictedBinDir,
			installPath:    installDir,
			manPath:        manDir,
		})
		if err != nil {
			t.Fatalf("runInstaller(homebrewShadow=%q) error = %v, want nil\noutput:\n%s", brewSymlink, err, out)
		}

		wantVersion := "tinacloud version " + defaultVersion
		if !strings.Contains(out, wantVersion) {
			t.Errorf("runInstaller(homebrewShadow=%q) output:\n%s\nwant substring %q", brewSymlink, out, wantVersion)
		}
		if !strings.Contains(out, "WARNING:") || !strings.Contains(out, "shadows") {
			t.Errorf("runInstaller(homebrewShadow=%q) output:\n%s\nwant substrings %q and %q", brewSymlink, out, "WARNING:", "shadows")
		}
		if !strings.Contains(out, "brew uninstall tinacloud") {
			t.Errorf("runInstaller(homebrewShadow=%q) output:\n%s\nwant substring %q", brewSymlink, out, "brew uninstall tinacloud")
		}
		for _, unwanted := range []string{
			"rm " + brewSymlink,
			"rm " + shellSingleQuote(brewSymlink),
			"rm -f " + brewSymlink,
			"rm -f " + shellSingleQuote(brewSymlink),
		} {
			if strings.Contains(out, unwanted) {
				t.Errorf("runInstaller(homebrewShadow=%q) output:\n%s\ndid not want substring %q", brewSymlink, out, unwanted)
			}
		}
		if checkErr := checkDirEmpty(tmpDir); checkErr != nil {
			t.Error(checkErr)
		}
	})

	t.Run("does not warn when PATH and INSTALL_PATH resolve to same symlink target", func(t *testing.T) {
		srv := newReleaseServer(t, map[string][]byte{
			"/" + defaultVersion + "/" + archiveName: archiveData,
			"/" + defaultVersion + "/checksums.txt":  []byte(fmt.Sprintf("%s  %s\n", checksum, archiveName)),
		})

		baseDir := t.TempDir()
		realBinDir := filepath.Join(baseDir, "real-bin")
		if err := os.MkdirAll(realBinDir, 0o750); err != nil {
			t.Fatalf("os.MkdirAll(%q, 0o750) error = %v, want nil", realBinDir, err)
		}
		linkBinDir := filepath.Join(baseDir, "link-bin")
		if err := os.Symlink(realBinDir, linkBinDir); err != nil {
			t.Fatalf("os.Symlink(%q, %q) error = %v, want nil", realBinDir, linkBinDir, err)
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
			t.Fatalf("runInstaller(symlinkInstall=%q) error = %v, want nil\noutput:\n%s", linkBinDir, err, out)
		}

		for _, unwanted := range []string{"WARNING:", "shadows", "export PATH="} {
			if strings.Contains(out, unwanted) {
				t.Errorf("runInstaller(symlinkInstall=%q) output:\n%s\ndid not want substring %q", linkBinDir, out, unwanted)
			}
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
			t.Fatalf("os.MkdirAll(%q, 0o750) error = %v, want nil", installDir, err)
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
			t.Fatalf("runInstaller(version=%q) error = %v, want nil\noutput:\n%s", "v1.2.3", err, out)
		}
		if elapsed >= 2*time.Second {
			t.Errorf("runInstaller(reinstall) elapsed = %v, want < 2s", elapsed)
		}
		if !strings.Contains(out, "tinacloud version v1.2.3") {
			t.Errorf("runInstaller(version=%q) output:\n%s\nwant substring %q", "v1.2.3", out, "tinacloud version v1.2.3")
		}
		for _, unwanted := range []string{"Downloading again", "shadows"} {
			if strings.Contains(out, unwanted) {
				t.Errorf("runInstaller(reinstall) output:\n%s\ndid not want substring %q", out, unwanted)
			}
		}

		wantUninstall := fmt.Sprintf("rm -f %s %s/tinacloud*.1", installedBin, manDir)
		if !strings.Contains(out, wantUninstall) {
			t.Errorf("runInstaller(version=%q) output:\n%s\nwant substring %q", "v1.2.3", out, wantUninstall)
		}

		manGlob := filepath.Join(manDir, "tinacloud*.1")
		matches, globErr := filepath.Glob(manGlob)
		if globErr != nil {
			t.Fatalf("filepath.Glob(%q) error = %v, want nil", manGlob, globErr)
		}
		if len(matches) != len(manPages) {
			t.Errorf("filepath.Glob(%q) count = %d (%v), want %d", manGlob, len(matches), matches, len(manPages))
		}
		if checkErr := checkDirEmpty(tmpDir); checkErr != nil {
			t.Error(checkErr)
		}
	})

	t.Run("quotes paths with spaces in uninstall and shadowing commands", func(t *testing.T) {
		baseDir := t.TempDir()
		homeDir := t.TempDir()
		tmpDir := t.TempDir()
		installDir := filepath.Join(baseDir, "my bin", "bin")
		manDir := filepath.Join(baseDir, "my man", "man1")
		oldBinDir := filepath.Join(baseDir, "old bin")
		if err := os.MkdirAll(oldBinDir, 0o750); err != nil {
			t.Fatalf("os.MkdirAll(%q, 0o750) error = %v, want nil", oldBinDir, err)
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
			t.Fatalf("runInstaller(spacedPaths=%q) error = %v, want nil\noutput:\n%s", installDir, err, out)
		}

		installedBin := filepath.Join(installDir, "tinacloud")
		wantShadowRm := "rm " + shellSingleQuote(oldBin)
		if !strings.Contains(out, wantShadowRm) {
			t.Errorf("runInstaller(spacedPaths=%q) output:\n%s\nwant substring %q", installDir, out, wantShadowRm)
		}

		wantUninstall := fmt.Sprintf("rm -f %s %s/tinacloud*.1", shellSingleQuote(installedBin), shellSingleQuote(manDir))
		if !strings.Contains(out, wantUninstall) {
			t.Errorf("runInstaller(spacedPaths=%q) output:\n%s\nwant substring %q", installDir, out, wantUninstall)
		}
		if checkErr := checkDirEmpty(tmpDir); checkErr != nil {
			t.Error(checkErr)
		}
	})
}
