package selfupdate

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/doneill612/vmono/internal/selfupdate/selfupdatetest"
)

// updater returns an Updater for a release build of version current that reads
// the releases at base.
func updater(base, current string) *Updater {
	return &Updater{Base: base, Client: &http.Client{}, Current: current, Method: "release"}
}

func TestNewReadsDownloadBase(t *testing.T) {
	t.Setenv("VMONO_DOWNLOAD_BASE", "")
	if got := New().Base; got != DefaultBase {
		t.Errorf("default base = %q, want %q", got, DefaultBase)
	}
	t.Setenv("VMONO_DOWNLOAD_BASE", "https://mirror.example/releases/")
	if got := New().Base; got != "https://mirror.example/releases" {
		t.Errorf("base = %q", got)
	}
}

func TestLatest(t *testing.T) {
	base := selfupdatetest.NewServer(t, "v0.4.0", "v0.3.0")
	got, err := updater(base, "0.3.0").Latest(context.Background())
	if err != nil || got != "v0.4.0" {
		t.Fatalf("Latest() = %q, %v", got, err)
	}
}

// TestLatestFollowsEarlierRedirects covers a mirror, or a renamed repository,
// that redirects more than once before reaching the tag.
func TestLatestFollowsEarlierRedirects(t *testing.T) {
	base := selfupdatetest.NewServer(t, "v0.4.0")
	moved := httptest.NewServer(http.RedirectHandler(base+"/latest", http.StatusMovedPermanently))
	defer moved.Close()
	got, err := updater(moved.URL, "0.3.0").Latest(context.Background())
	if err != nil || got != "v0.4.0" {
		t.Fatalf("Latest() = %q, %v", got, err)
	}
}

func TestLatestWithoutReleases(t *testing.T) {
	for name, handler := range map[string]http.Handler{
		"not found": http.NotFoundHandler(),
		"empty list": http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/latest" {
				http.Redirect(w, r, "/", http.StatusFound)
			}
		}),
	} {
		t.Run(name, func(t *testing.T) {
			srv := httptest.NewServer(handler)
			defer srv.Close()
			_, err := updater(srv.URL, "0.3.0").Latest(context.Background())
			if err == nil || !strings.Contains(err.Error(), "no release found") {
				t.Fatalf("Latest() error = %v", err)
			}
		})
	}
}

func TestCheck(t *testing.T) {
	base := selfupdatetest.NewServer(t, "v0.4.0", "v0.2.0", "v0.5.0-rc.1")
	tests := []struct {
		current, want, target string
		available             bool
	}{
		{"0.3.0", "", "v0.4.0", true},
		{"0.4.0", "", "v0.4.0", false},
		{"0.5.0-rc.1", "", "v0.4.0", false},
		{"dev", "", "v0.4.0", false},
		{"0.3.0", "v0.2.0", "v0.2.0", false},
		{"0.3.0", "0.5.0-rc.1", "v0.5.0-rc.1", true},
	}
	for _, tt := range tests {
		got, err := updater(base, tt.current).Check(context.Background(), tt.want)
		if err != nil {
			t.Errorf("Check(%q) from %q: %v", tt.want, tt.current, err)
			continue
		}
		want := Status{Current: tt.current, Target: tt.target, UpdateAvailable: tt.available, Method: "release"}
		if got != want {
			t.Errorf("Check(%q) from %q = %+v, want %+v", tt.want, tt.current, got, want)
		}
	}
}

func TestCheckRefusesUnknownVersions(t *testing.T) {
	u := updater(selfupdatetest.NewServer(t, "v0.4.0"), "0.3.0")
	for want, message := range map[string]string{
		"v9.9.9": "there is no release v9.9.9",
		"latest": "is not a version",
		"v1":     "is not a version",
	} {
		_, err := u.Check(context.Background(), want)
		if err == nil || !strings.Contains(err.Error(), message) {
			t.Errorf("Check(%q) error = %v, want %q", want, err, message)
		}
	}
}

func TestNewer(t *testing.T) {
	tests := []struct {
		a, b string
		want bool
	}{
		{"v0.4.0", "0.3.0", true},
		{"v0.10.0", "v0.9.0", true},
		{"v0.4.0", "0.4.0", false},
		{"v0.3.0", "v0.4.0", false},
		{"v0.4.0", "v0.4.0-rc.1", true},
		{"v0.4.0", "v0.4.0-3-gabc1234", false},
		{"v0.4.0", "v0.4.0-dirty", false},
		{"v0.4.0", "v0.3.0-3-gabc1234-dirty", true},
		{"v0.4.0", "v0.4.1-0.20260101000000-abcdefabcdef+dirty", false},
		{"v0.4.0", "dev", false},
		{"v0.4.0", "1234567", false},
	}
	for _, tt := range tests {
		if got := Newer(tt.a, tt.b); got != tt.want {
			t.Errorf("Newer(%q, %q) = %v, want %v", tt.a, tt.b, got, tt.want)
		}
	}
}

func TestSame(t *testing.T) {
	if !Same("v0.4.0", "0.4.0") {
		t.Error("a tag and its stamped version should be the same release")
	}
	if Same("v0.4.0", "v0.4.0-3-gabc1234") {
		t.Error("a build made after a tag is not that release")
	}
}
