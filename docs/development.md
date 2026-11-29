# Development

[← vmono](../README.md)

```sh
go vet ./...
go test ./...
```

Integration tests build throwaway source repos with a bare remote in a temp directory and run real create, edit, sync, migrate and delete cycles. They never touch your config, state or git identity. CI runs on Linux, macOS and Windows.

## Build tasks

On macOS and Linux, with [`just`](https://github.com/casey/just) (`brew install just`):

```sh
just build      # build to bin/vmono
just test       # go vet, then go test
just plugin-check  # type-check and test the OpenCode plugin (needs Node 24 or newer)
just install    # build and copy to ~/.local/bin (see Installation)
just uninstall  # remove the installed binary
just clean      # remove bin/ and dist/
just snapshot   # dry-run the release build (needs GoReleaser)
```

Run `just` with no arguments to list the recipes. `PREFIX` or `BINDIR` in the environment changes where `install` puts the binary.

The same tasks on Windows, in PowerShell from the repo root:

```powershell
# Build to bin\vmono.exe (just build)
$version = git describe --tags --always --dirty 2>$null; if (-not $version) { $version = 'dev' }
go build -trimpath -ldflags "-X github.com/doneill612/vmono/internal/buildinfo.version=$version" -o bin\vmono.exe .\cmd\vmono

# Test (just test)
go vet ./...
go test ./...

# Clean (just clean)
Remove-Item -Recurse -Force bin, dist -ErrorAction SilentlyContinue

# Dry-run the release build (just snapshot); needs GoReleaser
goreleaser release --snapshot --clean
```

For installing and uninstalling by hand on Windows, see [Installation](installation.md). [GoReleaser](https://goreleaser.com) is only needed for the dry run.

## The OpenCode plugin

The [OpenCode plugin](opencode-plugin.md) is the TypeScript in `integrations/opencode/`. OpenCode runs the sources as they are and supplies what they import, so `package.json` and its dependencies are only for type-checking and tests. The files at the top of that directory are embedded in the binary and installed; a new one must also be listed in `integrations/opencode.go`, which a Go test checks. None may be named `server.ts`, which OpenCode would load in place of `index.ts`.

To try a change, `just install`, run `vmono integration install opencode` and restart OpenCode.

## The app skill

The text of the [`vmono-app` skill](skills.md) is in `internal/render/appskilltext.go`. `skills/vmono-app/` is the committed copy that `npx skills` installs, so after changing the text, regenerate it:

```sh
go generate ./internal/render
```

A test fails until the two match. Describe what vmono does and name commands without their flags, which the skill tells agents to read from `--help`; a test checks that too.

## Contributing changes

Changes reach `main` through a pull request, and `main` can't be force-pushed or deleted. Admins can bypass the pull request requirement.

The workflows pin every action to a commit SHA, with the version in a comment beside it. Pin new actions the same way. Dependabot opens weekly pull requests to update those pins and the Go modules.

Report vulnerabilities privately, as described in the [security policy](../SECURITY.md).

## Releasing

Releases are cut by an admin, the only role that can create a `v*` tag. Check that CI passed on the commit, then push the tag. The release workflow runs the tests, publishes the release with GoReleaser, then installs it on Linux, macOS and Windows with the install scripts:

```sh
git tag v0.1.0 && git push origin v0.1.0
```

A tag with a suffix, such as `v0.2.0-rc.1`, is published as a prerelease, which `latest` skips.

A release is final:

- A `v*` tag can't be moved or deleted.
- A published release is immutable: its tag and files can't be changed.
- The install checks run after publishing. If they fail, fix the problem and release the next version.

If the workflow fails before publishing for a passing reason, such as a network error, delete any draft release it left and re-run it. If the fix needs a new commit, tag the next version.
