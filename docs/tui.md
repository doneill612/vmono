# The TUI

[← vmono](../README.md)

`vmono` with no arguments opens a full-screen console. A one-line bar at the top shows where you are (`packages › payments › work`) and how many packages there are; a one-line footer shows the few keys worth knowing and any notice. Between them is the list, and on a terminal 100 columns or wider a preview of the highlighted row sits beside it: a package's purpose, sessions and members, a session's branch and the live state of each member.

You rarely need a key. **`enter` opens a menu of everything you can do to the highlighted row**, with the most common action first: `Sessions` for a package, `Launch` for a session. Each entry shows its shortcut, and pressing that key from the list (or inside the menu) does the same thing, so the menu is also how you learn them. `?` lists every shortcut for the view you are on, and `t` there says what vmono's [terms](concepts.md) mean.

## Views

| View | Opened by | Shows |
| --- | --- | --- |
| packages | start | Every package: members (`2 active, 1 read-only`; a read-only member is a reference member), session count, harness, clean or dirty (any session), last opened. A package from before sessions shows `migrate` |
| sessions | `→` on a package | Per session: branch, its state (clean, dirty, pushed, remote deleted, or merged and how), last opened. Merged sessions are dimmed and sorted below the rest |
| members | `m` on a session | Per member in that session: mode (`active` or `read-only`), what is checked out (a branch or ref), counts of changed and new (untracked) files, how far it is published, HEAD, role |
| describe | `d` | Purpose, context, notes, sessions and members for a package; add a session's branch and live state when opened from one; location and git state for a member |
| repos | palette | Every known repo and how many packages use it; `→` lists those packages |
| harnesses | palette | Configured harnesses, whether each is on `PATH`, and the default |

When a list is too narrow for all its columns, the packages view leaves out harness, then members, then session count, and the sessions view leaves out the branch. The preview and `d` still show them.

`esc` goes back. `:` (or `ctrl+p`) opens the command palette, a fuzzy-filtered list of everything you can do from where you are: go to a view (`repos`, `harnesses`, `settings`, `new package`, `sessions of <package>`), any action on the highlighted row, sort the list by a column, reload, quit. `/` filters the current list as you type. Nothing refreshes by itself, except agent state below: `ctrl+r` reloads the current view, and a view reloads when you come back to it.

When sessions launch in [herdr or tmux](integrations.md), the sessions view has an `agent` column, and the packages view counts them. Under herdr it says what each agent is doing (`▲ blocked`, `● working`, `○ idle`, `✓ done`); under tmux, only that one is `running`. It is read every few seconds while one of those views is open. Updating or deleting a session whose agent is working asks for the key a second time, and so does deleting its package.

## Update notice

The top bar says `update v0.2.0 available · vmono update` at its right when a newer release is out; on a narrow terminal it is shortened to `update v0.2.0`, and then takes the place of the package count and harness. The TUI looks in the background, waits at most five seconds, and reuses the answer for a day. If it can't find out, for lack of a connection or otherwise, the top bar says `couldn't check for updates` and nothing else changes. The notice only reports: run [`vmono update`](installation.md#updating) to install, or turn on [auto-update](installation.md#auto-update) to have a newer release installed as vmono starts. A `dev` build doesn't check, and `check_for_updates = false` in the [config](configuration.md) turns it off.

## Shortcuts

None of which you have to use.

| Key (packages) | Does |
| --- | --- |
| `enter` | Open the menu |
| `→` | Drill into the sessions |
| `o` / `l` | Open the most recently opened session with the default harness / pick a harness. A package with no sessions asks you to start one |
| `d` | Describe |
| `n` / `e` | New package / edit the selected one (applies to every session). In the editor, `b` on a member [chooses what it starts from](#what-members-start-from) |
| `C` | [Clone the package](package-init.md#cloning-a-package): the new-package form filled in from it, with everything editable |
| `i` | [Initialize the package](package-init.md): pick a harness to explore it and record an overview |
| `v` | Review the commands an initialization suggested |
| `s` / `f` | Sync every session / fetch every member's source |
| `ctrl+d` | Delete the package and all its sessions (asks first; typed confirmation if work would be lost in any of them) |
| `y` | Copy the package path |
| `c` | Edit the config (package root, source roots, hooks, [auto-update](installation.md#auto-update)) |

| Key (sessions) | Does |
| --- | --- |
| `enter` | Open the menu: launch, launch with…, resume…, open shell, members, describe, sync, fetch, update, copy path, push, delete |
| `o` | Launch the default harness in the session |
| `l` | Pick a harness |
| `r` | Resume a [conversation](sessions.md#conversations): a new one, the latest, the harness's own list, or one of those listed. Also in the members view |
| `t` | Open a shell at the session, where a launch would go |
| `n` | Start a new session: see [the new session dialog](#the-new-session-dialog) |
| `P` | [Push](sessions.md#pushing) the session: shows where each member's branch goes, what is uncommitted and left out, or what blocks it, then `y` pushes. Never forced |
| `m` / `d` | Members of the session / describe it |
| `u` | [Update](sessions.md#updating) the session: rebase branches that are not pushed, and merge what is new into those that are |
| `s` / `f` | Sync the session / fetch every member's source |
| `e` | Edit the package |
| `ctrl+d` | [Delete](sessions.md#removing-a-session) the session; the package and its other sessions stay. Shows what becomes of each branch; merged ones are deleted unless `b` keeps them |
| `y` | Copy the session path |

| Key (members) | Does |
| --- | --- |
| `p` | Push the highlighted member's branch (same dialog as `P`, for one member) |
| `P` | Push every member of the session |

Members, repos and harnesses have menus too (`enter`), with the same keys where they apply. The members preview shows what each branch is built on, its commits, and how far it is published or how it merged; a session's preview sums what is left to push. Sorting is only in the palette (`sort by name`, `sort by opened`, …); choosing the same column again reverses it.

Creating a package returns to the packages screen; start a session from there (`enter`, then `New session`, or `→` then `n`) when you want one.

## What members start from

In the package editor, `b` on a member, or on a repo while choosing them, opens the branch picker for it, to choose the [base](sessions.md#the-packages-base) of an active member or the ref of a `read-only` one. `default: origin/HEAD` puts back the remote's default branch, and a `read-only` member also takes a typed tag or commit. A member that starts somewhere else says so in its row, as in `on origin/develop`, or in the `base/ref` column while choosing repos, where `b` also selects the repo. Sessions that already exist keep what they were started from.

## The new session dialog

| Field | What it is |
| --- | --- |
| `session` | The name of this piece of work. A space types a hyphen |
| `prefix` | Optional. Goes before the name, with a slash. Together they are the branch every active member is on |
| `build on` | Optional. A branch every new branch starts on, in place of each member's base |
| a row per active member | What that member starts on: `build on` unless you choose another branch for it, or its base |
| `read-only` per reference member | What it is checked out at, in place of the package's ref |

`tab` and `shift+tab` move between fields, the dialog explains the one you are in, `enter` starts the session and `esc` cancels. `space` on a `build on`, member or `read-only` field opens the branch picker; a `read-only` field also takes a typed branch, tag or commit.

### Picking a branch

The picker lists your local branches and the remote's as separate rows, since they are often at different commits:

```text
▸ none: start from each member's base
  main          2 behind origin/main      alpha billing · 3d ago
  origin/main                             alpha billing · 1h ago
```

- `origin/main`, in its own colour, is the remote's branch as of the fetch.
- `main` is your local branch, exactly as it is. The dialog tags it `(local)` once picked.
- A local row says how far it is from the remote's when they differ, for example `2 behind origin/main` or `1 ahead, 2 behind origin/main`. A member's name comes first when only that member differs.
- A row says which members have the branch. Those without it start from their base.

It opens on what the last fetch saw and fetches meanwhile, so it works offline too. Type to filter. [What a new branch starts from](sessions.md#what-a-new-branch-starts-from) covers what each choice does later, on `update` and `push`.

`build on` cannot be the session's own branch, local or remote; the dialog says so as soon as the two match. If that branch is already on a remote, creating the session asks whether to work on it. Yes continues it there, and members without it get a new branch of that name. No returns to the dialog with nothing created. If the branch exists only locally, you are asked whether to reuse it.

## The repo finder

Repos that are not under a source root, or every repo when no source root is set, are found with the repo finder (`p` while choosing members, `a` in the repos view). Type a path and it lists the directories there, marks the git repos (`●`), and scans below a typed directory for repos nested deeper. `tab` completes, `enter` picks a repo or steps into a directory; picked repos are remembered.
