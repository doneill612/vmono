"""Measures what a trial's agent did, from the trajectory Harbor records."""

import re
from dataclasses import dataclass

EDIT_TOOLS = {"Edit", "MultiEdit", "NotebookEdit", "Write"}

SHELL_WRITES = re.compile(
    r"\bsed\s+(?:-\S+\s+)*-[a-zA-Z]*i"
    r"|\btee\s+(?!/dev/null|/tmp/)"
    r"|\bgit\s+apply\b"
    r"|(?<![-=<>&0-9])>{1,2}\s*(?![>&=\s]|/dev/null|/tmp/)"
    r"|\bopen\([^()]*,\s*['\"][wa]b?['\"]"
    r"|\.write_text\("
)
"""Shell commands that change files. Agents often edit through the shell, so
the edit tools alone would put the first edit too late. This is a heuristic: it
looks for in-place edits, redirections and writes from Python, outside `/tmp`
and `/dev/null`."""


@dataclass(frozen=True)
class Effort:
    """Work done: model responses, tool calls, tokens read and written, and
    dollars."""

    steps: int = 0
    tool_calls: int = 0
    input_tokens: int = 0
    output_tokens: int = 0
    cost_usd: float = 0.0


def is_edit(call: dict) -> bool:
    name = call.get("function_name")
    arguments = call.get("arguments") or {}
    if name in EDIT_TOOLS:
        return not str(arguments.get("file_path", "")).startswith("/tmp/")
    return name == "Bash" and bool(SHELL_WRITES.search(str(arguments.get("command", ""))))


def effort(trajectory: dict) -> Effort:
    """Everything the agent did."""
    return _sum(_responses(trajectory), 0)


def orientation(trajectory: dict) -> Effort | None:
    """What the agent did before its first edit, or None if it never edited.

    The response holding that edit is not counted, except for the tool calls it
    made ahead of it.
    """
    responses = _responses(trajectory)
    for index, step in enumerate(responses):
        for position, call in enumerate(step.get("tool_calls") or []):
            if is_edit(call):
                return _sum(responses[:index], position)
    return None


def _responses(trajectory: dict) -> list[dict]:
    return [step for step in trajectory.get("steps", []) if step.get("source") == "agent"]


def _sum(steps: list[dict], extra_calls: int) -> Effort:
    metrics = [step.get("metrics") or {} for step in steps]
    return Effort(
        steps=len(steps),
        tool_calls=sum(len(step.get("tool_calls") or []) for step in steps) + extra_calls,
        input_tokens=sum(m.get("prompt_tokens") or 0 for m in metrics),
        output_tokens=sum(m.get("completion_tokens") or 0 for m in metrics),
        cost_usd=sum(m.get("cost_usd") or 0.0 for m in metrics),
    )
