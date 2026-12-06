# Development

[← vmono](../README.md)

## Build tasks

Every build task is a [`just`](https://github.com/casey/just) recipe, and the commands are the same on macOS, Linux and Windows. You need Go 1.25 or newer, git 2.30 or newer and `just` 1.56 or newer:

```sh
brew install just                         # macOS, or Linux with Homebrew
winget install --id Casey.Just --exact    # Windows
```

For other systems, see [how to install `just`](https://github.com/casey/just#installation); some Linux distributions package an older version. On Windows the recipes run in Windows PowerShell, which comes with Windows, so no Unix shell is needed.

From the repo root:

```sh
just build          # build to bin/vmono (bin\vmono.exe on Windows)
just test           # go vet, then go test; arguments go to go test
just vet            # go vet only
just plugin-check   # type-check and test the OpenCode plugin (needs Node 24 or newer)
just install        # build, then install the binary (see Installation)
just uninstall      # remove the installed binary
just install-preview  # see the install script run against a mock release (macOS and Linux)
just update-preview   # the same for vmono update
just clean          # remove bin/ and dist/
just snapshot       # dry-run the release build (needs GoReleaser)
```

Run `just` with no arguments to list the recipes. `PREFIX` or `BINDIR` in the environment changes where `install` puts the binary. [GoReleaser](https://goreleaser.com) is only needed for the dry run.

## Tests

Integration tests build throwaway source repos with a bare remote in a temp directory and run real create, edit, sync, migrate and delete cycles. They never touch your config, state or git identity.

CI tests, builds, installs and uninstalls through these recipes on Linux, macOS and Windows, with the oldest supported `just`. It runs `just plugin-check` on Linux.

## The OpenCode plugin

The [OpenCode plugin](opencode-plugin.md) is the TypeScript in `integrations/opencode/`. OpenCode runs the sources as they are and supplies what they import, so `package.json` and its dependencies are only for type-checking and tests. The files at the top of that directory are embedded in the binary and installed; a new one must also be listed in `integrations/opencode.go`, which a Go test checks. None may be named `server.ts`, which OpenCode would load in place of `index.ts`.

To try a change, `just install`, run `vmono integration install opencode` and restart OpenCode.

## The app skill

The text of the [`vmono-app` skill](skills.md) is in `internal/render/appskilltext.go`. `skills/vmono-app/` is the committed copy that `npx skills` installs, so after changing the text, regenerate it:

```sh
go generate ./internal/render
```

A test fails until the two match. Describe what vmono does and name commands without their flags, which the skill tells agents to read from `--help`; a test checks that too.

## The benchmark

[`bench/`](../bench/README.md) measures whether a coding agent does better work in a vmono session than in a workspace put together by hand. It is a separate Python project that is not part of the binary or of `just test`. Its recipes, `just bench-validate`, `bench-run` and `bench-report`, need Docker and [uv](https://docs.astral.sh/uv/) on macOS or Linux; `bench-run` calls a model.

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
