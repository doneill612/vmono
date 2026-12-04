"""Reads the trials Harbor wrote into a job directory."""

import json
from dataclasses import dataclass
from pathlib import Path


@dataclass(frozen=True)
class Trial:
    """One attempt at one task in one arm.

    `rewards` is empty when the trial has no verdict: it never got one, or the
    model provider cut the agent off, so that whatever was scored says nothing
    about the workspace. `error` then usually says why. `result` is Harbor's
    whole `result.json`.
    """

    task: str
    arm: str
    dir: Path
    rewards: dict[str, float]
    error: str | None
    result: dict


def load_trials(job: Path) -> list[Trial]:
    """The benchmark trials in `job`, ordered by task and arm."""
    trials = []
    for path in job.glob("*/result.json"):
        result = json.loads(path.read_text())
        name = result.get("task_name", "")
        if not name.startswith("vmono-bench/") or "--" not in name:
            continue
        task, arm = name.removeprefix("vmono-bench/").rsplit("--", 1)
        verdict = result.get("verifier_result") or {}
        error = (result.get("exception_info") or {}).get("exception_type")
        rewards = verdict.get("rewards") or {}
        status = provider_error(path.parent)
        # Harbor still verifies after a rate or usage limit, and marks the score invalid.
        if status or result.get("reward_valid") is False:
            rewards = {}
            error = error or (f"API error {status}" if status else None)
        trials.append(
            Trial(
                task=task,
                arm=arm,
                dir=path.parent,
                rewards=rewards,
                error=error,
                result=result,
            )
        )
    return sorted(trials, key=lambda t: (t.task, t.arm, t.dir.name))


def provider_error(trial: Path) -> int | None:
    """The HTTP status Claude Code ended on, when it was the model provider that
    stopped it: refused credentials, a rate or usage limit, or a server error.

    Harbor classifies these by their wording, which differs for subscription
    limits, so the status in the agent's final event is read as well.
    """
    log = trial / "agent" / "claude-code.txt"
    if not log.is_file():
        return None
    status = None
    for line in log.read_text(errors="replace").splitlines():
        if not line.startswith("{") or '"result"' not in line:
            continue
        try:
            event = json.loads(line)
        except json.JSONDecodeError:
            continue
        if event.get("type") == "result":
            code = event.get("api_error_status") if event.get("is_error") else None
            status = code if code in (401, 403, 429) or (code or 0) >= 500 else None
    return status
