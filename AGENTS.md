# AGENTS.md

vmono is a Go CLI and TUI that manages **packages** (a set of git repos defined once, with a purpose) and their **sessions** (one piece of work: a directory holding a git worktree of every member, which a coding harness opens). Here "package" usually means the vmono concept, not a Go package. [docs/concepts.md](docs/concepts.md) defines the vocabulary and shows the layout on disk.

## Commands

Build tasks are `just` recipes (needs Go 1.25+, git 2.30+, `just` 1.56+).

```sh
just build                  # bin/vmono, stamped with the git version
just test                   # go vet, then go test ./...
just test -count=1          # extra arguments go to go test
just vet                    # go vet only
go test ./internal/core -run '^TestName$' -v    # one test
GOOS=windows go vet ./...   # compile-check the Windows-only files
go generate ./internal/render                   # regenerate skills/vmono-app
just plugin-check           # type-check and test the OpenCode plugin (Node 24+)
just install-preview all    # run install.sh against a mock release, to check its output
just update-preview all     # run vmono update against a mock releases page, to check its output
just snapshot               # dry-run the release build (needs GoReleaser)
```

For one plugin test file, run `npm ci` once in `integrations/opencode`, then `node --test test/model.test.ts` there.

## Tests

- **Never run the Go tests with `GIT_DIR` or other `GIT_*` repository variables set**, as under `git rebase --exec` or a git hook. `internal/testutil` isolates HOME and git config but not these, so the tests' git commands would write to this repository.
- Integration tests use real git. `testutil.NewEnv(t)` isolates HOME, git config, vmono's config and state, and the working directory (vmono infers the target package from it); `Env.NewSource` makes a source clone with a bare remote.
- Tests can't use `t.Parallel`, because that isolation is process-wide. Packages whose `TestMain` calls `testutil.Main` are instead sharded across processes. `-run`, `-v` or coverage flags turn sharding off, as does `VMTEST_SHARDS=1`.
- Tests must pass in a vmono session, a herdr pane or a tmux pane, which all export variables. `NewEnv` clears every `VMONO_*` and `HERDR_*` variable, `TMUX`, `TMUX_PANE` and `OPENCODE_CONFIG_DIR`. A test package that reads any of these without `NewEnv` calls `testutil.UnsetEnv` in its `TestMain`.
- TUI tests drive the `App` without a terminal through the `driver` in `internal/tui/driver_test.go`.
- CI runs on Linux, macOS and Windows. OS-specific code is split into `_unix.go` and `_windows.go` files, and `justfile` recipes that can't be written once have `[unix]` and `[windows]` versions.

## Architecture

`cmd/vmono` runs the Cobra root from `internal/cli`; with no arguments it opens `internal/tui` (Bubble Tea, one model per screen).

- **`core`** holds every operation. The CLI and TUI both call it and neither shells out to the other. What `core` can't import because it is built on `core` (launchers, integration status) is injected as function fields on `core.Core`.
- **Multi-step work** runs as `apply.Step`s, with optional undo for rollback. The CLI's line output and the TUI's progress screen read the same `apply.Event` stream.
- **All git access goes through `gitx`**, which wraps the system binary so the user's config, credentials and hooks apply and porcelain output is parsed in one place.
- **`manifest`** models the two sources of truth: the package's `.vmono/manifest.toml` (members and text) and each session's `.vmono/session.toml` (branches). Both are schema-versioned; `core/migrate.go` upgrades older layouts through `vmono doctor --fix`. `manifest.Diff` drives edit and sync, and package changes are applied through the single `Core.save` path, which writes the manifest, re-renders every session and commits to the package's own git repo.
- **`render`** generates everything a harness reads in a session (`AGENTS.md` block, `CLAUDE.md`, harness config, the in-session skill and the Claude Code plugin). It never touches git, and all of its output can be rebuilt from the manifest. Only text outside the `<!-- vmono:begin -->` / `<!-- vmono:end -->` markers in a session's `AGENTS.md` is the user's.
- **Launching** is split: `harness.Prepare` re-renders the session and builds the invocation (executable, args, cwd, environment), and a `launcher` (direct, tmux or herdr) decides where it runs. The TUI doesn't launch from inside Bubble Tea: it exits with a `LaunchRequest`, and `tui.Run` hands off, looping back if needed.
- **`integrations/`** holds the files vmono installs into other tools, embedded in the binary. The OpenCode plugin (TypeScript) reads state by running the CLI, including the hidden `vmono hook status`. A new top-level plugin file must be listed in `integrations/opencode.go`, and none may be named `server.ts`.
- `index` is only a cache that `doctor` rebuilds. Config precedence is flags, then `VMONO_*` variables, then `config.toml`, then defaults.

## Invariants

[docs/safety.md](docs/safety.md) lists the guarantees changes must keep. Among them: a source repo's working tree and checked-out branch are never touched, unmerged branches are never deleted even with `--force`, only `session push` pushes (never forced), and symlinks are never followed or created. Return `core.ErrRefused` (exit 2, work would be lost) or `core.ErrNotFound` (exit 3) so the CLI maps exit codes correctly.

## Keeping things in step

- **CLI commands**: document them in `docs/commands.md`. Commands the generated harness rules may run without asking are listed in `internal/render/readonly.go` (and described in `docs/safety.md`); only commands that change no package, session or repository belong there.
- **Concept wording**: `internal/terms` feeds both the TUI help and `vmono help concepts`; `docs/concepts.md` is the long form.
- **The `vmono-app` skill**: edit `internal/render/appskilltext.go`, never `skills/vmono-app/`, then `go generate`. Name commands without their flags. Tests check both, and that every command either skill names exists.
- That generated file must remain the only `SKILL.md` in the repository, since skill installers would offer any other.

## Contributing

Changes reach `main` through pull requests. Commit subjects follow `type(scope): subject`; GoReleaser builds release notes from them, grouping `feat` and `fix` and leaving out `docs`, `test`, `chore` and `ci`. GitHub Actions are pinned to a commit SHA with the version in a comment. Releasing is described in [docs/development.md](docs/development.md).
