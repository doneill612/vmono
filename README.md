<p align="center">
  <img src="docs/logo.svg" alt="vmono logo" width="96" height="96"><br>
  <strong><code>vmono</code></strong><br>
  Many repos. One workspace for your coding agent.<br>
  <a href="https://github.com/doneill612/vmono/releases/latest"><img alt="Release" src="https://img.shields.io/github/v/release/doneill612/vmono?style=flat-square" /></a>
  <a href="https://github.com/doneill612/vmono/actions/workflows/ci.yml"><img alt="Build status" src="https://img.shields.io/github/actions/workflow/status/doneill612/vmono/ci.yml?style=flat-square&label=ci" /></a>
  <a href="LICENSE"><img alt="License" src="https://img.shields.io/github/license/doneill612/vmono?style=flat-square" /></a><br>
  
</p>

---

vmono manages **packages** and their **sessions**. A package is a set of git repos defined once, with a purpose that explains why they belong together. A session is one piece of work on a package: its own branch, and a directory holding a git worktree of every member, which a coding harness opens and sees all of them. Instead of piecing together a workspace for your agent by hand each time, and keeping it up to date afterward, you define the set once and vmono builds and maintains every session from it.

- A package is defined once. Starting more work on the same set of repos is a new session, not a new package, so nothing about the members is set up twice.
- Members are **git worktrees** of repos already on your machine: no copies, no re-clones, shared object storage.
- The package's purpose, context, notes and each member's role are written once and rendered into every session's `AGENTS.md` / `CLAUDE.md`.
- A harness opened at a session root works with no changes. Claude Code, OpenCode, Codex and Pi work out of the box; Claude Code and OpenCode also get generated config, and Codex and Pi get the skill.
- A skill teaches the harness running inside a session to read the package, and to write back to it only what every future session needs. Claude Code gets it as a [plugin](docs/claude-code-plugin.md) that also adds commands and live session state, and OpenCode has an [optional plugin](docs/opencode-plugin.md) that shows that state in its UI and adds commands for notes and pushes.
- A second skill, `vmono-app`, teaches an agent outside a session to define packages, start sessions and see what is in progress. Add it with `npx skills add doneill612/vmono -g`; see [Agent skills](docs/skills.md).
- Runs on macOS, Linux and Windows, without admin rights.

## Install

macOS and Linux:

```sh
curl -fsSL https://github.com/doneill612/vmono/releases/latest/download/install.sh | sh
```

Windows (PowerShell):

```powershell
irm https://github.com/doneill612/vmono/releases/latest/download/install.ps1 | iex
```

This installs `vmono` to `~/.local/bin` (`%LOCALAPPDATA%\Programs\vmono\bin` on Windows), so make sure that is on your `PATH`. Requires git 2.30 or newer. Check with `vmono --version`.

Update later with `vmono update`.

To pin a version, change the install location, build from source, or uninstall, see [Installation](docs/installation.md).

## Quick start

```sh
vmono                      # opens the TUI; first run walks you through setup
```

<img src="docs/vmono-ex.png" alt="The vmono TUI showing the packages view">

Or from the command line:

```sh
vmono init --source-root ~/source
vmono new project --active member-a,member-b --ref member-c \
    --purpose-file purpose.md --session token-refresh
vmono open project/token-refresh   # launches your default harness at the session root
vmono open project/token-refresh --shell   # or just your shell there
vmono open project/token-refresh --continue   # later: pick the conversation back up

vmono session new project spike    # more work on the same repos: a new session
```

Every active member works on the session's branch, in its own repo. When the work is done, `vmono session push` publishes the branches for you to open pull requests from, and `vmono session rm` clears the session away once they merge. Nothing is pushed unless you ask.

Add `eval "$(vmono shell-init zsh)"` (or `bash`, `fish`, `pwsh`) to your shell rc for a `vcd <pkg>[/session]` function.

## Key ideas

- **Package**: the members (source repos), a purpose, context, notes and a role per member. Defined once, shared by every session.
- **Session**: one piece of work: a worktree of every member, the active ones all on one branch, which you push. A harness opens it.
- **Conversation**: one chat with the harness. A session can have several, and [any can be resumed](docs/sessions.md#conversations).
- **Active members** are checked out on a branch and can be edited; **reference members** are detached at a fixed ref under `_ref/` and are read-only.

See [Concepts](docs/concepts.md) for the full vocabulary and what a package looks like on disk.

## Integrations

By default, opening a session runs the harness in your current terminal. The tmux and herdr integrations change where it starts, so each session gets a place of its own and the TUI can act as a control panel for every running agent:

- **tmux**: a tmux session per vmono session, plus a key binding that opens the TUI in a popup. [Setup](docs/integrations.md#tmux)
- **herdr**: a [herdr](https://herdr.dev) workspace per session, with live agent state in the TUI. [Setup](docs/integrations.md#herdr)

Another adds vmono inside a harness:

- **OpenCode**: session status, package notes and reviewed pushes in OpenCode 2. [Setup](docs/integrations.md#opencode)

Install one with `vmono integration install <name>`. See [Integrations](docs/integrations.md) for what each one changes and how to remove it.

## Documentation

| Topic | What's in it |
| --- | --- |
| [Installation](docs/installation.md) | Install script options, building from source, uninstalling |
| [Concepts](docs/concepts.md) | Packages, sessions, members, branches, and the layout on disk |
| [The TUI](docs/tui.md) | Views, the command palette, and every shortcut |
| [Working with sessions](docs/sessions.md) | Starting, updating, pushing and removing a session; what to do after a squash merge |
| [Initializing a package](docs/package-init.md) | Have an agent explore the members and record an overview |
| [Setup, teardown and hooks](docs/setup-and-teardown.md) | Install dependencies per worktree; run commands around session events |
| [The Claude Code plugin](docs/claude-code-plugin.md) | The skill, commands and live state each session gets |
| [The OpenCode plugin](docs/opencode-plugin.md) | The optional footer, panel, notes and push in OpenCode |
| [Agent skills](docs/skills.md) | The skill you install for agents outside a session, and the one inside it |
| [Integrations](docs/integrations.md) | tmux, herdr and OpenCode: what each installs and how to remove it |
| [Command reference](docs/commands.md) | Every command, and exit codes |
| [Configuration](docs/configuration.md) | `config.toml`, harnesses and adapters, git authentication |
| [Safety](docs/safety.md) | What vmono never does, and what your harness enforces |
| [Development](docs/development.md) | Building, testing, contributing and releasing |
| [Security policy](SECURITY.md) | Supported versions and reporting a vulnerability |
