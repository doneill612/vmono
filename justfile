# Recipes for building, testing and installing vmono. The commands are the same
# on every system: a recipe that cannot be written once has a [unix] and a
# [windows] version. On Windows they run in Windows PowerShell, so no Unix shell
# is needed. Needs just 1.56 or newer.

[windows]
set shell := ["powershell.exe", "-NoLogo", "-NoProfile", "-Command"]

binary  := "vmono"
exe     := if os_family() == "windows" { binary + ".exe" } else { binary }
pkg     := "./cmd/vmono"
out     := "bin/" + exe
prefix  := env("PREFIX", if os_family() == "windows" { env("LOCALAPPDATA") / "Programs" / binary } else { home_directory() / ".local" })
bindir  := env("BINDIR", prefix / "bin")
# bindir, escaped for a single-quoted PowerShell string
ps_bindir := replace(bindir, "'", "''")
described := if os_family() == "windows" { `$v = git describe --tags --always --dirty 2>$null; if ($v) { $v } else { 'dev' }` } else { `git describe --tags --always --dirty 2>/dev/null || echo dev` }
version := env("VERSION", described)
ldflags := "-X github.com/doneill612/vmono/internal/buildinfo.version=" + version

# List the recipes
default:
    @just --list

# Compile the binary into bin/, stamped with the git version
build:
    go build -trimpath -ldflags "{{ldflags}}" -o {{out}} {{pkg}}

# Build, then copy the binary to BINDIR (default ~/.local/bin)
[unix]
install: build
    install -d "{{bindir}}"
    install -m 0755 {{out}} "{{bindir}}/{{exe}}"
    @echo "installed {{bindir}}/{{exe}}"
    @case ":$PATH:" in *":{{bindir}}:"*) ;; *) echo "note: {{bindir}} is not on your PATH" ;; esac

# Build, copy the binary to BINDIR (default %LOCALAPPDATA%\Programs\vmono\bin) and add it to your PATH
[windows]
install: build
    @$ErrorActionPreference = 'Stop'; \
        $dir = [IO.Path]::GetFullPath('{{ps_bindir}}'); \
        New-Item -ItemType Directory -Force $dir | Out-Null; \
        Copy-Item {{out}} (Join-Path $dir '{{exe}}') -Force; \
        Write-Host ('installed ' + (Join-Path $dir '{{exe}}')); \
        $path = [Environment]::GetEnvironmentVariable('Path', 'User'); \
        if (($path -split ';') -notcontains $dir) { \
            $path = (@($path, $dir) | Where-Object { $_ }) -join ';'; \
            [Environment]::SetEnvironmentVariable('Path', $path, 'User'); \
            Write-Host ('note: added ' + $dir + ' to your PATH; open a new terminal to use vmono') \
        }

# Remove the installed binary
[unix]
uninstall:
    rm -f "{{bindir}}/{{exe}}"

# Remove the installed binary, and its folder from your PATH if that leaves it empty
[windows]
uninstall:
    @$ErrorActionPreference = 'Stop'; \
        $dir = [IO.Path]::GetFullPath('{{ps_bindir}}'); \
        $bin = Join-Path $dir '{{exe}}'; \
        if (Test-Path $bin) { Remove-Item $bin }; \
        if (-not (Test-Path (Join-Path $dir '*'))) { \
            $path = [Environment]::GetEnvironmentVariable('Path', 'User'); \
            $path = (($path -split ';') | Where-Object { $_ -and $_ -ne $dir }) -join ';'; \
            [Environment]::SetEnvironmentVariable('Path', $path, 'User') \
        }

# Run vet and the test suite; arguments go to go test
[unix]
test *args: vet
    #!/usr/bin/env sh
    set -eu
    # On macOS, /usr/bin/git is a shim that finds the real git on every call. The
    # tests run git thousands of times, so they go straight to it when it is known.
    if [ "$(uname -s)" = Darwin ] && real_git=$(xcrun -f git 2>/dev/null); then
        PATH="$(dirname "$real_git"):$PATH"
    fi
    go test ./... {{args}}

# Run vet and the test suite; arguments go to go test
[windows]
test *args: vet
    go test ./... {{args}}

# Run go vet
vet:
    go vet ./...

# Type-check and test the OpenCode plugin (needs Node 24 or newer)
[working-directory: 'integrations/opencode']
plugin-check:
    npm ci --no-audit --no-fund
    npm run check

# Cross-compile vmono for the benchmark's Linux images, on this machine's CPU
[unix]
bench-binary:
    CGO_ENABLED=0 GOOS=linux GOARCH={{ if arch() == "aarch64" { "arm64" } else { "amd64" } }} \
        go build -trimpath -ldflags "{{ldflags}}" -o bench/build/vmono {{pkg}}

# Generate the benchmark's Harbor tasks into bench/build/ (needs uv); --data DIR and --task GLOB choose them
[unix]
[positional-arguments]
bench-build *args: bench-binary
    uv run --project bench python -m vmonobench.build "$@"

# Check the benchmark's tasks with Harbor's oracle and nop agents (needs Docker; calls no model); arguments go to bench-build
[unix]
[positional-arguments]
bench-validate *args: bench-binary
    uv run --project bench python -m vmonobench.build "$@"
    uv run --project bench python -m vmonobench.validate

# Run a job from bench/jobs/ (smoke or pilot), which calls a model; more arguments go to harbor run
[unix]
[positional-arguments]
bench-run job *args: bench-build
    job=$1; shift; uv run --project bench harbor run -c "bench/jobs/$job.yaml" "$@"

# Report benchmark job directories, such as bench/build/jobs/<name>; --csv FILE and --json FILE export it
[unix]
[positional-arguments]
bench-report *args:
    uv run --project bench python -m vmonobench.analyze "$@"

# Dry-run the release build into dist/ (needs goreleaser)
snapshot:
    goreleaser release --snapshot --clean

# Preview install.sh against a mock release; arguments name scenarios (--help lists them)
[unix]
install-preview *args:
    sh scripts/install-preview.sh {{args}}

# Preview `vmono update` against a mock releases page; arguments name scenarios (--help lists them)
[unix]
update-preview *args:
    sh scripts/update-preview.sh {{args}}

# Remove build output
[unix]
clean:
    rm -rf bin dist

# Remove build output
[windows]
clean:
    foreach ($d in 'bin', 'dist') { if (Test-Path $d) { Remove-Item -Recurse -Force $d -ErrorAction Stop } }
