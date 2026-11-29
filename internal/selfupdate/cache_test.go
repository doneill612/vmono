package selfupdate

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// TestCached walks the cache through fresh, stale and failing lookups, counting
// the requests that reach the server.
func TestCached(t *testing.T) {
	latest, requests := "v0.4.0", 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		if latest == "" {
			http.Error(w, "down", http.StatusServiceUnavailable)
			return
		}
		http.Redirect(w, r, "/tag/"+latest, http.StatusFound)
	}))
	defer srv.Close()
	u := updater(srv.URL, "0.3.0")
	u.CacheFile = filepath.Join(t.TempDir(), "state", cacheName)

	get := func(maxAge time.Duration, want string, wantRequests int) {
		t.Helper()
		got, err := u.Cached(context.Background(), maxAge)
		if (err != nil) != (want == "") || got != want {
			t.Errorf("Cached() = %q, %v; want %q", got, err, want)
		}
		if requests != wantRequests {
			t.Errorf("requests = %d, want %d", requests, wantRequests)
		}
	}

	latest = ""
	get(time.Hour, "", 1)
	if _, err := os.Stat(u.CacheFile); err == nil {
		t.Error("a failed lookup was cached")
	}
	latest = "v0.4.0"
	get(time.Hour, "v0.4.0", 2)
	latest = "v0.5.0"
	get(time.Hour, "v0.4.0", 2)
	get(0, "v0.5.0", 3)
	latest = ""
	get(0, "", 4)
	get(time.Hour, "v0.5.0", 4)

	// An answer from another releases page is not reused.
	u.Base = srv.URL + "/mirror"
	get(time.Hour, "", 5)
}

// TestCheckRefreshesCache pins that Check asks the server even with a fresh
// cache, and updates it.
func TestCheckRefreshesCache(t *testing.T) {
	latest := "v0.4.0"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/tag/"+latest, http.StatusFound)
	}))
	defer srv.Close()
	u := updater(srv.URL, "0.3.0")
	u.CacheFile = filepath.Join(t.TempDir(), cacheName)

	for _, tag := range []string{"v0.4.0", "v0.5.0"} {
		latest = tag
		if s, err := u.Check(context.Background(), ""); err != nil || s.Target != tag {
			t.Fatalf("Check() = %+v, %v", s, err)
		}
		if got, err := u.Cached(context.Background(), time.Hour); err != nil || got != tag {
			t.Fatalf("Cached() = %q, %v; want %q", got, err, tag)
		}
	}
}
