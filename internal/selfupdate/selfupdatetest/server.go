// Package selfupdatetest serves a stand-in for vmono's releases page, for the
// tests of selfupdate and of the front ends that call it.
package selfupdatetest

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
)

// NewServer serves a releases page whose latest release is latest and which
// has also published others. It returns the base URL, as VMONO_DOWNLOAD_BASE
// takes it, and closes the server when the test ends.
func NewServer(t testing.TB, latest string, others ...string) string {
	t.Helper()
	tags := append([]string{latest}, others...)
	mux := http.NewServeMux()
	mux.HandleFunc("/releases/latest", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/releases/tag/"+latest, http.StatusFound)
	})
	mux.HandleFunc("/releases/download/", func(w http.ResponseWriter, r *http.Request) {
		tag, name, _ := strings.Cut(strings.TrimPrefix(r.URL.Path, "/releases/download/"), "/")
		if !slices.Contains(tags, tag) || name != "checksums.txt" {
			http.NotFound(w, r)
		}
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv.URL + "/releases"
}
