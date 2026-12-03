package selfupdate

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"time"

	"github.com/doneill612/vmono/internal/paths"
)

// cacheName is the file in the state directory remembering the latest release.
const cacheName = "update-check.json"

// cached is what the cache file holds: the latest release when Base was last
// asked for it.
type cached struct {
	CheckedAt time.Time `json:"checked_at"`
	Base      string    `json:"base"`
	Latest    string    `json:"latest"`
}

// cacheFile returns where the latest release is remembered, or "" when there is
// no state directory, which turns the cache off.
func cacheFile() string {
	dir, err := paths.StateDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, cacheName)
}

// Cached returns the tag of the latest release, asking for it only when the
// last answer from Base is older than maxAge. A failed lookup is returned as an
// error and not remembered, so the next call tries again.
func (u *Updater) Cached(ctx context.Context, maxAge time.Duration) (string, error) {
	if c, ok := u.recall(); ok {
		// A time in the future, left by a clock since put right, is stale.
		if age := time.Since(c.CheckedAt); age >= 0 && age < maxAge {
			return c.Latest, nil
		}
	}
	tag, err := u.Latest(ctx)
	if err != nil {
		return "", err
	}
	u.remember(tag)
	return tag, nil
}

// recall reads the cache, reporting false when it holds nothing usable for
// Base.
func (u *Updater) recall() (cached, bool) { return u.read(u.CacheFile) }

// read reads a record of a release from file, reporting false when there is no
// file or it holds nothing usable for Base.
func (u *Updater) read(file string) (cached, bool) {
	var c cached
	if file == "" {
		return c, false
	}
	data, err := os.ReadFile(file)
	if err != nil || json.Unmarshal(data, &c) != nil {
		return c, false
	}
	return c, c.Base == u.Base && Comparable(c.Latest)
}

// remember records tag as the latest release as of now.
func (u *Updater) remember(tag string) { u.write(u.CacheFile, tag) }

// write records tag in file as of now. The records only save requests, so
// failing to write one is not an error. The file is replaced by a rename, so a
// reader never sees part of it.
func (u *Updater) write(file, tag string) {
	if file == "" {
		return
	}
	data, err := json.Marshal(cached{CheckedAt: time.Now().UTC(), Base: u.Base, Latest: tag})
	if err != nil {
		return
	}
	dir := filepath.Dir(file)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return
	}
	tmp, err := os.CreateTemp(dir, filepath.Base(file)+".*")
	if err != nil {
		return
	}
	defer func() { _ = os.Remove(tmp.Name()) }()
	_, werr := tmp.Write(data)
	cerr := tmp.Close()
	if werr == nil && cerr == nil {
		_ = os.Rename(tmp.Name(), file)
	}
}
