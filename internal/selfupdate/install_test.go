package selfupdate

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/doneill612/vmono/internal/selfupdate/selfupdatetest"
)

// installer returns an Updater for goos whose Exe is a stand-in binary in its
// own directory, and which does not try to run what it downloads.
func installer(t *testing.T, base, goos string) *Updater {
	t.Helper()
	u := updater(base, "0.3.0")
	u.GOOS, u.GOARCH = goos, "amd64"
	u.Exe = filepath.Join(t.TempDir(), "vmono")
	if err := os.WriteFile(u.Exe, []byte("old"), 0o755); err != nil {
		t.Fatal(err)
	}
	u.Verify = func(context.Context, string) error { return nil }
	return u
}

// wantExe checks the content of u.Exe, and that nothing else is left beside it
// apart from what Windows cannot delete yet.
func wantExe(t *testing.T, u *Updater, content string) {
	t.Helper()
	got, err := os.ReadFile(u.Exe)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != content {
		t.Errorf("binary = %q, want %q", got, content)
	}
	entries, err := os.ReadDir(filepath.Dir(u.Exe))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		t.Errorf("%d files left beside the binary: %v", len(entries), entries)
	}
}

func TestInstall(t *testing.T) {
	base := selfupdatetest.NewServer(t, "v0.4.0")
	for _, goos := range []string{"linux", "windows"} {
		t.Run(goos, func(t *testing.T) {
			u := installer(t, base, goos)
			var reports []Progress
			if err := u.Install(context.Background(), "0.4.0", func(p Progress) { reports = append(reports, p) }); err != nil {
				t.Fatal(err)
			}
			wantExe(t, u, string(selfupdatetest.Binary("v0.4.0")))
			checkProgress(t, reports)
			info, err := os.Stat(u.Exe)
			if err != nil {
				t.Fatal(err)
			}
			if runtime.GOOS != "windows" && goos != "windows" && info.Mode().Perm() != 0o755 {
				t.Errorf("mode = %v", info.Mode())
			}
		})
	}
}

// checkProgress checks what a successful Install reports: each stage starting
// and finishing in order, the whole archive counted against its announced size,
// and the checksum once verified.
func checkProgress(t *testing.T, reports []Progress) {
	t.Helper()
	var stages []string
	var downloaded, verified Progress
	for _, p := range reports {
		mark := string(p.Stage)
		if p.Done {
			mark += " done"
		}
		if len(stages) == 0 || stages[len(stages)-1] != mark {
			stages = append(stages, mark)
		}
		switch mark {
		case "download done":
			downloaded = p
		case "verify done":
			verified = p
		}
	}
	want := []string{"download", "download done", "verify", "verify done", "install", "install done"}
	if !slices.Equal(stages, want) {
		t.Errorf("stages = %q, want %q", stages, want)
	}
	if downloaded.Received == 0 || downloaded.Received != downloaded.Total {
		t.Errorf("downloaded %d of %d bytes", downloaded.Received, downloaded.Total)
	}
	if len(verified.Checksum) != 64 {
		t.Errorf("checksum = %q", verified.Checksum)
	}
}

// TestInstallRefuses covers releases that must leave the binary as it was.
func TestInstallRefuses(t *testing.T) {
	good := selfupdatetest.Archive(t, "linux", "vmono", []byte("new"))
	other := selfupdatetest.Archive(t, "linux", "README.md", []byte("new"))
	listed := func(data []byte) string {
		return fmt.Sprintf("%x  vmono_linux_amd64.tar.gz\n", sha256.Sum256(data))
	}
	tests := []struct {
		name      string
		archive   []byte
		checksums string
		want      string
	}{
		{"checksum mismatch", good, listed(other), "checksum mismatch"},
		{"not listed", good, "abc  vmono_darwin_arm64.tar.gz\n", "not listed"},
		{"no binary in the archive", other, listed(other), "no vmono in the archive"},
		{"not an archive", []byte("<html>"), listed([]byte("<html>")), "extract"},
		{"no archive", nil, listed(good), "404"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch {
				case strings.HasSuffix(r.URL.Path, "/checksums.txt"):
					_, _ = w.Write([]byte(tt.checksums))
				case tt.archive != nil:
					_, _ = w.Write(tt.archive)
				default:
					http.NotFound(w, r)
				}
			}))
			defer srv.Close()
			u := installer(t, srv.URL, "linux")
			err := u.Install(context.Background(), "v0.4.0", nil)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("Install() error = %v, want %q", err, tt.want)
			}
			wantExe(t, u, "old")
		})
	}
}

func TestInstallKeepsBinaryWhenTheNewOneDoesNotRun(t *testing.T) {
	u := installer(t, selfupdatetest.NewServer(t, "v0.4.0"), "linux")
	u.Verify = runsVersion
	err := u.Install(context.Background(), "v0.4.0", nil)
	if err == nil || !strings.Contains(err.Error(), "nothing was replaced") {
		t.Fatalf("Install() error = %v", err)
	}
	wantExe(t, u, "old")
}

func TestInstallExplainsPermissions(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("directory permissions do not stop this user")
	}
	u := installer(t, selfupdatetest.NewServer(t, "v0.4.0"), "linux")
	dir := filepath.Dir(u.Exe)
	if err := os.Chmod(dir, 0o555); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.Chmod(dir, 0o755) }()
	err := u.Install(context.Background(), "v0.4.0", nil)
	if !errors.Is(err, fs.ErrPermission) || !strings.Contains(err.Error(), "rerun with sudo") {
		t.Fatalf("Install() error = %v", err)
	}
}
