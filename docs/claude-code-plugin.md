# The Claude Code plugin

[← vmono](../README.md)

For Claude Code, vmono writes a plugin into every session at `.claude/skills/vmono/`. It is a skills-directory plugin: Claude Code loads a folder there that holds a `.claude-plugin/plugin.json` in place, with no marketplace and no install step, once you have trusted the session folder. It is rebuilt from the vmono binary on every launch and sync, so it never drifts from the version you run, and it is not meant to be edited.

| Part | Does |
| --- | --- |
| `SKILL.md` (`/vmono`) | The skill every harness gets: how to recognize a session, read the package, and write back to it |
| SessionStart hook | Runs `vmono hook session-start` when a conversation starts, resumes, is cleared, forked or compacted, records the [conversation](sessions.md#conversations) so you can resume it, and adds the session's live state to the context: each member's branch, uncommitted files, and how far it is from pushed and merged |
| `/vmono:status` | Summarizes that state on request, including anything merged or that would block a push |
| `/vmono:note [text]` | Records a package note from your text; with none, proposes one from the conversation and asks first |
| `/vmono:push` | Pushes the session: commit in every member, preview with `vmono session review`, which needs no permission, say what will be pushed, and run `vmono session push`, which follows your permission mode |

The hook runs the bare command `vmono`, so `vmono` must be on `PATH` for the harness, as the skill's own commands already assume. It prints nothing outside a session and never fails a start.

If your organization blocks skills-directory plugins, or your Claude Code predates them, `/vmono` still loads as an ordinary project skill and only the hook and the three commands are missing. To turn the plugin off for one session, set `"vmono@skills-dir": false` under `enabledPlugins` in that session's `.claude/settings.local.json`, or run `claude plugin disable vmono@skills-dir`.

## Outside a session

The plugin is only in sessions. For an agent working outside one, install the [`vmono-app` skill](skills.md).

## Other harnesses

Sessions give the other harnesses no plugin, only the same `SKILL.md` on its own, with the guidance behind the three commands (checking status, proposing a note before writing it, pushing) in it: OpenCode under `.opencode/skills/vmono/`, and Codex and Pi under `.agents/skills/vmono/`, which both scan from the session root. Each also gets a small hook that records its [conversations](sessions.md#conversations): `.codex/hooks.json`, `.pi/extensions/` and, for OpenCode 2, `.opencode/plugins/`. Only Codex's adds the live state at the start of a conversation; with the others the skill tells the agent to run `vmono show --json` and `vmono status --json` instead. OpenCode 2 has an [optional plugin](opencode-plugin.md) of its own, installed once, which adds to its terminal UI and not to the agent's context.

Which of these a harness gets is set by its `adapter`; see [Configuration](configuration.md#harnesses).
