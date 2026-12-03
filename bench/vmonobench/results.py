"""Reads the trials Harbor wrote into a job directory."""

import json
from dataclasses import dataclass
from pathlib import Path


@dataclass(frozen=True)
class Trial:
    """One attempt at one task in one arm.

    `rewards` is empty when the trial never reached a verdict; `error` then
    usually says why. `result` is Harbor's whole `result.json`.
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
        error = result.get("exception_info") or {}
        trials.append(
            Trial(
                task=task,
                arm=arm,
                dir=path.parent,
                rewards=verdict.get("rewards") or {},
                error=error.get("exception_type"),
                result=result,
            )
        )
    return sorted(trials, key=lambda t: (t.task, t.arm, t.dir.name))
