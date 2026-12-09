# The OpenCode plugin

[← vmono](../README.md)

An optional plugin for OpenCode 2 that shows each session's state in OpenCode's terminal UI, and lets you record package notes and push without leaving it.

Unlike the [Claude Code plugin](claude-code-plugin.md), which vmono writes into every session, this one is installed once, for all of OpenCode:

```sh
vmono integration install opencode
opencode service restart            # then reopen OpenCode
```

It loads in every OpenCode project and does nothing outside a vmono session. Sessions still get `opencode.json` and the [skill](skills.md) as they do without it.

`vmono` must be on the `PATH` of the OpenCode server, which does all of the plugin's work. With a terminal connected to a server on another machine, vmono runs over there, on that machine's sessions.

## The agent

The plugin takes no part in the model's requests. It adds nothing to the system prompt or the conversation and defines no tools, so it has no effect on the provider's prompt caching. The agent learns how the session stands as it does without the plugin: the [skill](skills.md) has it run `vmono status --json` and `vmono show --json`, which the session's `opencode.json` allows without asking, and what they print joins the conversation like any command's output.

Recording [conversations](sessions.md#conversations) does not need this plugin. With [`opencode_conversations = true`](configuration.md) each session carries its own, in `.opencode/plugins/vmono-conversations/`; without it, sessions carry none.

## The footer

Beside the prompt, one line names the session and the two most pressing things about it, in this order:

| Shows | Means |
| --- | --- |
| `1 missing`, `1 unreadable` | Members whose worktree is gone or cannot be read |
| `1 rebasing` | A rebase is under way |
| `2 dirty` | Uncommitted and untracked files, across members |
| `1 diverged`, `1 behind`, `1 remote deleted` | Members whose branch cannot simply be pushed |
| `3 to push` | Commits not yet on a remote |
| `pushed`, `merged`, `no changes` | None of the above |

`vmono unavailable` means the plugin could not run vmono in a session.

## The session panel

`/vmono-status`, or **Vmono: Session status** in the command palette, opens a panel beside the conversation with every member's mode, worktree and publication. Send a first message before opening it. As it narrows it drops the mode and remote names, then gives each member two lines. Members in trouble come first and read-only members are faded.

While the panel has focus:

| Key | Does |
| --- | --- |
| `r` | Read the state again |
| `p` | Review a push |
| `n` | Add a package note |
| `f` | Toggle full screen |
| `esc` | Close |

There is no polling. The state is read again when the panel opens, when the agent finishes, after a note or a push made here, and on `r`. What it says about remotes is as of the last fetch; the plugin never fetches.

When everything has been merged, the panel says so. Remove the session from the [vmono TUI](tui.md) or with `vmono session rm`, outside OpenCode, which is working inside it.

## Notes

`/vmono-note [text]`, or **Vmono: Add package note**, records a [note](concepts.md) on the package. Without text it asks for it. It always asks you to confirm, since every current and future session of the package reads it. The model is not involved.

## Pushing

`/vmono-push`, or **Vmono: Review and push**:

1. Shows what `vmono session review` reports: each active member's destination and commits, warnings, and why any member is blocked. Uncommitted work is not included, and the plugin does not commit for you.
2. Press enter, then confirm the branches named.
3. The push is reviewed again. If anything differs, such as a branch that moved, even by an amended commit, nothing is pushed and you are shown the new review to confirm.
4. `vmono session push` runs, with its [`post_push` hook](setup-and-teardown.md#hooks), and each member's result is shown, including a push that only partly succeeded.

It never forces. A review can be pushed once, within five minutes. Notes and pushes wait while the agent in the conversation is working. The last review and the push are separate commands, so a commit made in the moment between them is pushed with the rest.

## What it leaves to vmono

The plugin does not create, update, sync or remove packages, sessions or members, and deletes no branches. Use the [TUI](tui.md) or the [command line](commands.md).

## Permissions

What you do through the plugin does not pass through OpenCode's permission system: your confirmation is the check. A `vmono session push` that the agent runs in its shell asks by default, as [Safety](safety.md#what-your-harness-enforces) describes. The plugin's push and note methods belong to the OpenCode server, so anything able to call that server can use them without a permission prompt.

## Updating and removing

After upgrading vmono, run `vmono integration install opencode` again and restart OpenCode. `vmono integration ls` shows an install as outdated, and `vmono doctor` mentions it.

```sh
vmono integration uninstall opencode
```

## Troubleshooting

| Problem | Try |
| --- | --- |
| No footer line in a session | `opencode plugin list` should include `vmono`, and `vmono integration ls` should show it installed. Restart the service and reopen OpenCode |
| `vmono unavailable` | Check `vmono --version` and restart the service from a shell where that works. An older vmono than the plugin has the same effect |
| A push fails asking for authentication | Pushes never prompt. The server needs your ssh-agent or git credential helper: restart it from a shell that has them. See [Authentication](configuration.md#authentication) |
| `vmono` cannot find `opencode` from a tmux or herdr popup | The popup has the `PATH` of the tmux or herdr server, which does not read your shell's rc file. Put `opencode` on that `PATH`, or restart the server |

OpenCode 1.x cannot load the plugin; its sessions have the skill only.
