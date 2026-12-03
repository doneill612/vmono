package selfupdate

import (
	"context"
	"path/filepath"
	"time"
)

const (
	// CheckTimeout bounds looking for a newer release where something else is
	// waiting to happen, such as the TUI opening.
	CheckTimeout = 5 * time.Second
	// CheckEvery is how long the latest release is remembered before it is
	// asked for again, and how long a release that failed to install by itself
	// is left alone.
	CheckEvery = 24 * time.Hour
)

// failedName is the file in the state directory remembering the release an
// automatic update last failed to install.
const failedName = "update-failed.json"

// Due returns the release an automatic update should install now, or "" when
// there is none: the latest release is not newer than the running one, or
// installing it failed recently. The latest release comes from Cached.
//
// It says nothing about whether the running binary should be replaced at all;
// callers check Method and Exe.
func (u *Updater) Due(ctx context.Context) (string, error) {
	tag, err := u.Cached(ctx, CheckEvery)
	if err != nil || !Newer(tag, u.Current) {
		return "", err
	}
	if c, ok := u.read(u.failedFile()); ok && c.Latest == tag {
		if age := time.Since(c.CheckedAt); age >= 0 && age < CheckEvery {
			return "", nil
		}
	}
	return tag, nil
}

// Failed records that installing tag automatically failed, so that Due leaves
// it alone for a while instead of downloading it again every time.
func (u *Updater) Failed(tag string) { u.write(u.failedFile(), tag) }

// failedFile is where Failed writes, beside the cache, or "" without one.
func (u *Updater) failedFile() string {
	if u.CacheFile == "" {
		return ""
	}
	return filepath.Join(filepath.Dir(u.CacheFile), failedName)
}
