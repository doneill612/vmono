# Configuration

[← vmono](../README.md)

`~/.config/vmono/config.toml` (`%APPDATA%\vmono\config.toml` on Windows):

```toml
source_roots    = ["~/source"]              # scanned to fill the repo picker
repos           = ["~/work/one-off-repo"]   # individual repos, from anywhere
package_root    = "~/.vmono"
scan_depth      = 2
fetch_on_create = true      # fetch source repos before adding worktrees (a new session always does); failures only warn
default_harness = "claude"
auto_commit     = true      # commit every package change to the package's own repo
return_to_tui   = false     # always true on Windows
launcher        = "direct"  # or "auto" / "tmux" / "herdr": where a session's harness starts (see Integrations)
tmux_switch     = true      # tmux launcher: switch to the session's tmux session; false only notifies
herdr_focus     = true      # herdr launcher: focus the session's herdr workspace; false only notifies
check_for_updates = true    # the TUI says when a newer vmono is released; `vmono update` works either way
auto_update     = false     # install a newer release as the TUI starts; needs check_for_updates
opencode_ask_push_edit = true  # OpenCode sessions ask before `vmono session push` and `vmono edit`
opencode_conversations = false # OpenCode 2 sessions get a plugin that records conversations, so they can be listed and resumed by id

[harness.claude]
command = "claude"
adapter = "claude-code"

[harness.codex]
command = "codex"
adapter = "agent-skills"
```

Precedence: flags, then `VMONO_*` environment variables, then the file, then defaults. `VMONO_CONFIG_DIR` and `VMONO_STATE_DIR` relocate the config and the caches (the index and the last [update check](tui.md#update-notice)). `VMONO_CHECK_FOR_UPDATES=false` turns that check off, `VMONO_AUTO_UPDATE` overrides [`auto_update`](installation.md#auto-update), and `VMONO_DOWNLOAD_BASE` points it and [`vmono update`](installation.md#updating) at a mirror.

`opencode_conversations = true` writes a small plugin into each OpenCode 2 session, in `.opencode/plugins/vmono-conversations/`, which tells vmono of the [conversations](sessions.md#conversations) OpenCode holds there. It is off by default, and turning it off removes the plugin from a session the next time it is opened or re-rendered. `opencode_ask_push_edit = false` takes effect the next time a session is opened or re-rendered. What it leaves out is covered in [Safety](safety.md#what-your-harness-enforces).

`vmono init` writes this file without prompts; the TUI edits it with `c` on the packages view. [Hooks](setup-and-teardown.md#hooks) are set here too, and `launcher` and its companions are covered in [Integrations](integrations.md#launchers).

## Harnesses

Any CLI that takes its working directory as its project can be a harness. The `adapter` says what vmono generates for it:

| Adapter | Generates |
| --- | --- |
| `claude-code` | Settings and the [plugin](claude-code-plugin.md) |
| `opencode` | `opencode.json` and the skill. An optional [plugin](opencode-plugin.md) is installed separately |
| `agent-skills` | The skill under `.agents/skills/`, for Codex and Pi |
| none | Nothing beyond `AGENTS.md` |

A built-in harness listed without an adapter still running its built-in command gets its default one, so a config saved before an adapter existed picks it up. `init_args` are added when a harness is started to [initialize a package](package-init.md), with `{prompt}` replaced by the first prompt. Built-in harnesses have defaults; without any, vmono prints the prompt for you to paste.

Four more lists say how to choose a [conversation](sessions.md#conversations), each added after `args`, with `{id}` replaced by the conversation's id. The built-in harnesses have defaults, filled in like `init_args`:

| Key | Used for | `claude` | `opencode` | `codex` | `pi` |
| --- | --- | --- | --- | --- | --- |
| `new_args` | a new conversation under an id vmono assigns | `--session-id {id}` | | | |
| `resume_args` | `--resume` | `--resume {id}` | `--session {id}` | `resume {id}` | `--session {id}` |
| `continue_args` | `--continue` | `--continue` | `--continue` | `resume --last` | `--continue` |
| `pick_args` | `--pick` | `--resume` | | `resume` | `--resume` |

A harness without a list cannot be asked for that. `new_args` is left out when you pass arguments after `--`, or when `args` already chooses a conversation. A harness is launched with `VMONO_HARNESS` set to its name, so its hooks record conversations under it.

## Authentication

vmono runs the system `git` for everything and keeps no credentials of its own, so whatever lets `git fetch` work in a source repo works here: an SSH key in your agent, or a credential helper such as the one `gh auth setup-git` installs.

Fetches and pushes never prompt. Starting a session, adding members, sync and the TUI's fetch fetch each distinct source repo once, several at a time, and a repo that fails only warns and falls back to the refs already on disk. If a fetch fails for lack of credentials, vmono says so once, naming the repos. Load your key (`ssh-add`) or sign in through your credential helper, then retry. SSH runs in batch mode so it cannot prompt; set `GIT_SSH_COMMAND` or `core.sshCommand` if you need your own ssh command, and vmono will leave it alone.
