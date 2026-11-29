binary  := "vmono"
pkg     := "./cmd/vmono"
out     := "bin/" + binary
prefix  := env("PREFIX", home_directory() / ".local")
bindir  := env("BINDIR", prefix / "bin")
version := env("VERSION", `git describe --tags --always --dirty 2>/dev/null || echo dev`)
ldflags := "-X github.com/doneill612/vmono/internal/buildinfo.version=" + version

# List the recipes
default:
    @just --list

# Compile the binary to bin/vmono, stamped with the git version
build:
    @mkdir -p bin
    go build -trimpath -ldflags "{{ldflags}}" -o {{out}} {{pkg}}

# Build, then copy the binary to BINDIR (default ~/.local/bin)
install: build
    install -d "{{bindir}}"
    install -m 0755 {{out}} "{{bindir}}/{{binary}}"
    @echo "installed {{bindir}}/{{binary}}"
    @case ":$PATH:" in *":{{bindir}}:"*) ;; *) echo "note: {{bindir}} is not on your PATH" ;; esac

# Remove the installed binary
uninstall:
    rm -f "{{bindir}}/{{binary}}"

# Run vet and the test suite
test: vet
    #!/usr/bin/env sh
    set -eu
    # On macOS, /usr/bin/git is a shim that finds the real git on every call. The
    # tests run git thousands of times, so they go straight to it when it is known.
    if [ "$(uname -s)" = Darwin ] && real_git=$(xcrun -f git 2>/dev/null); then
        PATH="$(dirname "$real_git"):$PATH"
    fi
    go test ./...

# Run go vet
vet:
    go vet ./...

# Type-check and test the OpenCode plugin (needs Node 24 or newer)
plugin-check:
    cd integrations/opencode && npm ci --no-audit --no-fund && npm run check

# Dry-run the release build into dist/ (needs goreleaser)
snapshot:
    goreleaser release --snapshot --clean

# Remove build output
clean:
    rm -rf bin dist
