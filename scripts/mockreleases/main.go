// Command mockreleases serves releases pages from a folder, for
// scripts/update-preview.sh. `vmono update` needs HTTP, so unlike the install
// preview it cannot read a release from files.
//
// A page is a folder under -dir holding download/<tag>/<file>. It is served at
// http://<address>/<speed>/<page>, a base URL as VMONO_DOWNLOAD_BASE takes it,
// where speed limits downloads to that many bytes per second and 0 does not.
// Every page names -latest as its latest release.
//
// It listens on a free local port, prints its address on one line and runs until
// killed.
package main

import (
	"flag"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"time"
)

// main parses the flags and serves until killed.
func main() {
	dir := flag.String("dir", "", "folder holding the releases pages")
	latest := flag.String("latest", "", "tag every page names as its latest release")
	flag.Parse()
	if *dir == "" || *latest == "" {
		fail(fmt.Errorf("-dir and -latest are required"))
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		fail(err)
	}
	fmt.Printf("http://%s\n", listener.Addr())
	server := &http.Server{Handler: pages(*dir, *latest), ReadHeaderTimeout: 10 * time.Second}
	fail(server.Serve(listener))
}

// fail prints err and exits.
func fail(err error) {
	fmt.Fprintln(os.Stderr, "mockreleases:", err)
	os.Exit(1)
}

// pages handles the requests vmono makes of a releases page.
func pages(dir, latest string) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/{speed}/{page}/latest", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "tag/"+latest, http.StatusFound)
	})
	mux.HandleFunc("/{speed}/{page}/download/{tag}/{file}", func(w http.ResponseWriter, r *http.Request) {
		name := filepath.Join(r.PathValue("page"), "download", r.PathValue("tag"), r.PathValue("file"))
		speed, err := strconv.Atoi(r.PathValue("speed"))
		if err != nil || !filepath.IsLocal(name) {
			http.NotFound(w, r)
			return
		}
		data, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Length", strconv.Itoa(len(data)))
		if r.Method == http.MethodHead {
			return
		}
		send(w, data, speed)
	})
	return mux
}

// send writes data, a tenth of speed bytes ten times a second when speed is
// above 0, until it is all sent or the client goes away.
func send(w http.ResponseWriter, data []byte, speed int) {
	if speed <= 0 {
		_, _ = w.Write(data)
		return
	}
	flush := http.NewResponseController(w).Flush
	for chunk := speed/10 + 1; len(data) > 0; data = data[min(chunk, len(data)):] {
		time.Sleep(100 * time.Millisecond)
		if _, err := w.Write(data[:min(chunk, len(data))]); err != nil || flush() != nil {
			return
		}
	}
}
