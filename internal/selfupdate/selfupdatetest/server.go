// Package selfupdatetest serves a stand-in for vmono's releases page, for the
// tests of selfupdate and of the front ends that call it.
package selfupdatetest

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// Binary is the content of the vmono binary in the release tagged tag.
func Binary(tag string) []byte { return []byte("vmono " + tag) }

// Archive returns a release archive for goos holding one file, called name,
// with the given content: a zip for windows and a gzipped tar otherwise.
func Archive(t testing.TB, goos, name string, content []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	must := func(err error) {
		if err != nil {
			t.Fatal(err)
		}
	}
	if goos == "windows" {
		zw := zip.NewWriter(&buf)
		w, err := zw.Create(name)
		must(err)
		_, err = w.Write(content)
		must(err)
		must(zw.Close())
		return buf.Bytes()
	}
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	must(tw.WriteHeader(&tar.Header{Name: name, Mode: 0o755, Size: int64(len(content)), Typeflag: tar.TypeReg}))
	_, err := tw.Write(content)
	must(err)
	must(tw.Close())
	must(gz.Close())
	return buf.Bytes()
}

// NewServer serves a releases page whose latest release is latest and which
// has also published others, each with an archive of Binary(tag) for every
// system vmono is released for. It returns the base URL, as VMONO_DOWNLOAD_BASE
// takes it, and closes the server when the test ends.
func NewServer(t testing.TB, latest string, others ...string) string {
	t.Helper()
	files := map[string][]byte{}
	for _, tag := range append([]string{latest}, others...) {
		var checksums strings.Builder
		for _, goos := range []string{"darwin", "linux", "windows"} {
			for _, goarch := range []string{"amd64", "arm64"} {
				archive, binary := "vmono_"+goos+"_"+goarch+".tar.gz", "vmono"
				if goos == "windows" {
					archive, binary = "vmono_"+goos+"_"+goarch+".zip", "vmono.exe"
				}
				data := Archive(t, goos, binary, Binary(tag))
				files[tag+"/"+archive] = data
				fmt.Fprintf(&checksums, "%x  %s\n", sha256.Sum256(data), archive)
			}
		}
		files[tag+"/checksums.txt"] = []byte(checksums.String())
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/releases/latest", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/releases/tag/"+latest, http.StatusFound)
	})
	mux.HandleFunc("/releases/download/", func(w http.ResponseWriter, r *http.Request) {
		data, ok := files[strings.TrimPrefix(r.URL.Path, "/releases/download/")]
		if !ok {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write(data)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv.URL + "/releases"
}
