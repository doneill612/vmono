// Package selfupdate finds vmono's releases, compares them with the running
// build and installs one over it. It reads the releases the way install.sh and
// install.ps1 do, so it never needs the GitHub API or its rate limits. Both
// front ends call it.
package selfupdate

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"

	"github.com/doneill612/vmono/internal/buildinfo"
	"golang.org/x/mod/semver"
)

// DefaultBase is the releases page updates come from. VMONO_DOWNLOAD_BASE
// replaces it, as it does for the install scripts.
const DefaultBase = "https://github.com/doneill612/vmono/releases"

// requestTimeout bounds one request, including reading its body. Callers that
// need a shorter limit pass a context with a deadline.
const requestTimeout = 5 * time.Minute

// Updater looks up and installs releases on behalf of one build of vmono.
type Updater struct {
	// Base is the releases URL, without a trailing slash.
	Base string
	// Client makes the requests; proxy settings from the environment apply
	// through its transport.
	Client *http.Client
	// Current is the running version, as buildinfo.Version reports it.
	Current string
	// Method is how the running binary was built, as buildinfo.Method
	// reports it.
	Method string
	// GOOS and GOARCH pick the release archive.
	GOOS, GOARCH string
	// Exe is the binary Install replaces, with symlinks resolved. It is empty
	// when the running binary cannot be found.
	Exe string
	// Verify checks that a downloaded binary works before it replaces Exe.
	Verify func(ctx context.Context, path string) error
	// CacheFile remembers the latest release between runs; "" turns that off.
	CacheFile string
}

// Status compares the running build with a release.
type Status struct {
	// Current is the running version.
	Current string `json:"current"`
	// Target is the release compared against, as its tag.
	Target string `json:"target"`
	// UpdateAvailable reports that Target is newer than Current. It is false
	// when Current cannot be compared, as for a "dev" build.
	UpdateAvailable bool `json:"update_available"`
	// Method is how the running binary was built.
	Method string `json:"method"`
}

// New returns an Updater for the running binary.
func New() *Updater {
	base := os.Getenv("VMONO_DOWNLOAD_BASE")
	if base == "" {
		base = DefaultBase
	}
	return &Updater{
		Base:      strings.TrimRight(base, "/"),
		Client:    &http.Client{Timeout: requestTimeout},
		Current:   buildinfo.Version(),
		Method:    buildinfo.Method(),
		GOOS:      runtime.GOOS,
		GOARCH:    runtime.GOARCH,
		Exe:       executable(),
		Verify:    runsVersion,
		CacheFile: cacheFile(),
	}
}

// executable returns the path of the running binary with symlinks resolved, so
// that updating through a link replaces the file it points at, or "" when it
// cannot be found.
func executable() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	resolved, err := filepath.EvalSymlinks(exe)
	if err != nil {
		return ""
	}
	return resolved
}

// Latest returns the tag of the newest release that is not a prerelease. It
// asks {Base}/latest and reads the tag from where that redirects, following any
// earlier redirects, such as one for a renamed repository.
func (u *Updater) Latest(ctx context.Context) (string, error) {
	client := *u.Client
	client.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if _, ok := tagOf(req.URL); ok {
			return http.ErrUseLastResponse
		}
		if len(via) >= 10 {
			return errors.New("too many redirects")
		}
		return nil
	}
	resp, err := u.do(ctx, &client, http.MethodGet, u.Base+"/latest")
	if err != nil {
		return "", err
	}
	_ = resp.Body.Close()
	if loc, err := resp.Location(); err == nil {
		if tag, ok := tagOf(loc); ok {
			return tag, nil
		}
	}
	return "", fmt.Errorf("no release found at %s/latest (%s)", u.Base, resp.Status)
}

// Check compares the running build with the release tagged want, or with the
// latest release when want is empty. A named release must exist; its leading
// "v" may be left off. It always asks the server, and remembers the latest
// release it learns of for Cached.
func (u *Updater) Check(ctx context.Context, want string) (Status, error) {
	var tag string
	if want == "" {
		latest, err := u.Latest(ctx)
		if err != nil {
			return Status{}, err
		}
		u.remember(latest)
		tag = latest
	} else {
		if !Comparable(want) {
			return Status{}, fmt.Errorf("%q is not a version, such as v0.2.0", want)
		}
		tag = canonical(want)
		if err := u.exists(ctx, tag); err != nil {
			return Status{}, err
		}
	}
	return Status{
		Current:         u.Current,
		Target:          tag,
		UpdateAvailable: Newer(tag, u.Current),
		Method:          u.Method,
	}, nil
}

// exists reports an error unless the release tagged tag has been published,
// judged by its checksums.txt.
func (u *Updater) exists(ctx context.Context, tag string) error {
	resp, err := u.do(ctx, u.Client, http.MethodHead, u.assetURL(tag, "checksums.txt"))
	if err != nil {
		return err
	}
	_ = resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusOK:
		return nil
	case http.StatusNotFound:
		return fmt.Errorf("there is no release %s at %s", tag, u.Base)
	default:
		return fmt.Errorf("look up release %s: %s", tag, resp.Status)
	}
}

// assetURL is the download URL of a file attached to a release.
func (u *Updater) assetURL(tag, name string) string {
	return u.Base + "/download/" + url.PathEscape(tag) + "/" + name
}

// do sends one request identifying itself as vmono.
func (u *Updater) do(ctx context.Context, client *http.Client, method, target string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, method, target, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "vmono/"+u.Current)
	return client.Do(req)
}

// tagOf returns the release tag a URL such as .../releases/tag/v0.2.0 points
// at.
func tagOf(u *url.URL) (string, bool) {
	dir, tag := path.Split(u.Path)
	if path.Base(dir) != "tag" || !Comparable(tag) {
		return "", false
	}
	return tag, true
}

// described matches what `git describe --dirty` appends to a tag for a build
// of commits or changes made after it.
var described = regexp.MustCompile(`(-[0-9]+-g[0-9a-f]+)?(-dirty)?$`)

// canonical returns v as a semantic version with a leading "v", or "" when it
// is not a full one. Releases are stamped without the "v" their tags have.
//
// A `git describe` suffix is dropped, so a build made after a tag counts as that
// tag's version. Left on, semantic versioning would read it as a prerelease,
// older than the tag it was built after.
func canonical(v string) string {
	v = "v" + strings.TrimPrefix(v, "v")
	v = described.ReplaceAllString(v, "")
	numbers, _, _ := strings.Cut(v, "-")
	if !semver.IsValid(v) || strings.Count(numbers, ".") < 2 {
		return ""
	}
	return v
}

// Comparable reports whether v is a version that releases can be compared with.
// "dev" and bare commit hashes are not.
func Comparable(v string) bool { return canonical(v) != "" }

// Newer reports whether version a is newer than version b. It is false when
// either cannot be compared.
func Newer(a, b string) bool {
	ca, cb := canonical(a), canonical(b)
	return ca != "" && cb != "" && semver.Compare(ca, cb) > 0
}

// Same reports whether a and b are the same release, with or without the
// leading "v". Unlike Newer, it keeps a `git describe` suffix, since a build
// made after a tag is not the released binary.
func Same(a, b string) bool {
	return strings.TrimPrefix(a, "v") == strings.TrimPrefix(b, "v")
}
