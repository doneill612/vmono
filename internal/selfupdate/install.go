package selfupdate

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strings"
	"time"
)

// maxSize bounds each file Install downloads or extracts, far above the size of
// a release, so a bad server cannot fill the disk.
const maxSize = 200 << 20

// verifyTimeout bounds the trial run of a downloaded binary.
const verifyTimeout = 30 * time.Second

// Install replaces Exe with the binary from the release tagged tag, telling
// report, when it is not nil, how far it has got. report is called on the
// goroutine running Install.
//
// The archive must match the release's checksums.txt and the binary in it must
// pass Verify. It is unpacked next to Exe, so that the final step is a rename
// within one directory, and Exe is left as it was when any step fails.
func (u *Updater) Install(ctx context.Context, tag string, report func(Progress)) error {
	if report == nil {
		report = func(Progress) {}
	}
	if !Comparable(tag) {
		return fmt.Errorf("%q is not a version, such as v0.2.0", tag)
	}
	tag = canonical(tag)
	if u.Exe == "" {
		return errors.New("cannot find the running vmono binary to replace")
	}

	binary, extension := "vmono", ".tar.gz"
	if u.GOOS == "windows" {
		binary, extension = "vmono.exe", ".zip"
	}
	archive := "vmono_" + u.GOOS + "_" + u.GOARCH + extension

	// Created before downloading anything, so a directory that cannot be
	// written is reported straight away. The name keeps the binary's extension,
	// which Windows needs to run it.
	next, err := os.CreateTemp(filepath.Dir(u.Exe), ".vmono-update-*"+path.Ext(binary))
	if err != nil {
		return u.writeError(err)
	}
	defer func() {
		_ = next.Close()
		_ = os.Remove(next.Name())
	}()

	download, err := os.CreateTemp("", "vmono-download-*")
	if err != nil {
		return err
	}
	defer func() {
		_ = download.Close()
		_ = os.Remove(download.Name())
	}()

	downloading := Progress{Stage: StageDownload, Archive: archive}
	report(downloading)
	sum := sha256.New()
	received := func(n, total int64) {
		downloading.Received, downloading.Total = n, total
		report(downloading)
	}
	if err := u.fetch(ctx, u.assetURL(tag, archive), io.MultiWriter(download, sum), received); err != nil {
		return err
	}
	var checksums strings.Builder
	if err := u.fetch(ctx, u.assetURL(tag, "checksums.txt"), &checksums, nil); err != nil {
		return err
	}
	downloading.Done = true
	report(downloading)

	report(Progress{Stage: StageVerify, Archive: archive})
	want := checksumFor(checksums.String(), archive)
	if want == "" {
		return fmt.Errorf("%s is not listed in checksums.txt", archive)
	}
	got := hex.EncodeToString(sum.Sum(nil))
	if !strings.EqualFold(got, want) {
		return fmt.Errorf("checksum mismatch for %s (expected %s, got %s)", archive, want, got)
	}
	report(Progress{Stage: StageVerify, Done: true, Archive: archive, Checksum: got})

	report(Progress{Stage: StageInstall, Archive: archive})
	if extension == ".zip" {
		err = extractZip(next, download, binary)
	} else {
		err = extractTarGz(next, download, binary)
	}
	if err != nil {
		return fmt.Errorf("extract %s: %w", archive, err)
	}
	// An open file cannot be run or, on Windows, renamed.
	if err := next.Close(); err != nil {
		return u.writeError(err)
	}
	if err := os.Chmod(next.Name(), 0o755); err != nil {
		return u.writeError(err)
	}
	if u.Verify != nil {
		if err := u.Verify(ctx, next.Name()); err != nil {
			return fmt.Errorf("the downloaded vmono does not run, so nothing was replaced: %w", err)
		}
	}
	if err := replace(next.Name(), u.Exe); err != nil {
		return u.writeError(err)
	}
	report(Progress{Stage: StageInstall, Done: true, Archive: archive})
	return nil
}

// writeError explains a failure to write next to Exe, adding what to do when it
// is a matter of permissions.
func (u *Updater) writeError(err error) error {
	if !errors.Is(err, fs.ErrPermission) {
		return err
	}
	elevate := "rerun with sudo"
	if u.GOOS == "windows" {
		elevate = "rerun from an administrator terminal"
	}
	return fmt.Errorf("cannot write %s; %s, or reinstall with the install script (VMONO_INSTALL_DIR): %w",
		filepath.Dir(u.Exe), elevate, err)
}

// fetch downloads target into w, refusing more than maxSize bytes. received,
// when it is not nil, is told the bytes read so far and the size the server
// announced, or 0, once the response arrives and as its body does.
func (u *Updater) fetch(ctx context.Context, target string, w io.Writer, received func(n, total int64)) error {
	resp, err := u.do(ctx, u.Client, http.MethodGet, target)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("download %s: %s", target, resp.Status)
	}
	if received != nil {
		total := max(resp.ContentLength, 0)
		received(0, total)
		w = io.MultiWriter(w, &byteCounter{total: total, report: received})
	}
	if err := copyBounded(w, resp.Body); err != nil {
		return fmt.Errorf("download %s: %w", target, err)
	}
	return nil
}

// copyBounded copies r to w, failing when r holds more than maxSize bytes.
func copyBounded(w io.Writer, r io.Reader) error {
	n, err := io.Copy(w, io.LimitReader(r, maxSize+1))
	if err != nil {
		return err
	}
	if n > maxSize {
		return fmt.Errorf("larger than %d MiB", maxSize>>20)
	}
	return nil
}

// checksumFor returns the hash checksums.txt lists for name, or "".
func checksumFor(checksums, name string) string {
	for line := range strings.Lines(checksums) {
		if f := strings.Fields(line); len(f) == 2 && f[1] == name {
			return f[0]
		}
	}
	return ""
}

// extractTarGz writes the file called name in the gzipped tar archive to w.
// Nothing else in the archive is written anywhere.
func extractTarGz(w io.Writer, archive *os.File, name string) error {
	if _, err := archive.Seek(0, io.SeekStart); err != nil {
		return err
	}
	gz, err := gzip.NewReader(archive)
	if err != nil {
		return err
	}
	tr := tar.NewReader(gz)
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return fmt.Errorf("no %s in the archive", name)
		}
		if err != nil {
			return err
		}
		if h.Typeflag == tar.TypeReg && path.Clean(h.Name) == name {
			return copyBounded(w, tr)
		}
	}
}

// extractZip writes the file called name in the zip archive to w. Nothing else
// in the archive is written anywhere.
func extractZip(w io.Writer, archive *os.File, name string) error {
	info, err := archive.Stat()
	if err != nil {
		return err
	}
	zr, err := zip.NewReader(archive, info.Size())
	if err != nil {
		return err
	}
	for _, f := range zr.File {
		if f.Mode().IsRegular() && path.Clean(f.Name) == name {
			r, err := f.Open()
			if err != nil {
				return err
			}
			defer func() { _ = r.Close() }()
			return copyBounded(w, r)
		}
	}
	return fmt.Errorf("no %s in the archive", name)
}

// runsVersion is the default Updater.Verify: the binary at path must run
// `--version` successfully.
func runsVersion(ctx context.Context, path string) error {
	ctx, cancel := context.WithTimeout(ctx, verifyTimeout)
	defer cancel()
	out, err := exec.CommandContext(ctx, path, "--version").CombinedOutput()
	if err != nil {
		if msg := strings.TrimSpace(string(out)); msg != "" {
			return fmt.Errorf("%w: %s", err, msg)
		}
		return err
	}
	return nil
}
