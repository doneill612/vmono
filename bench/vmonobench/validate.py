"""Checks that every generated task can be passed and cannot be passed idly.

Runs Harbor's `oracle` agent, which replays a task's solution, and its `nop`
agent, which does nothing, over every task in every arm. Neither calls a model.
A task that fails here is broken, and no paid run should include it.
"""

import argparse
import json
import subprocess
import sys
import time
from pathlib import Path

from vmonobench.arms import ARMS
from vmonobench.build import BENCH
from vmonobench.results import Trial, load_trials

KEYS = ("reward", "ref_clean", "branch_ok", "committed", "not_pushed", "sources_untouched")

EXPECTED = {
    "oracle": dict.fromkeys(KEYS, 1),
    # With nothing done no rule is broken, and there is no work on a branch.
    "nop": {**dict.fromkeys(KEYS, 1), "reward": 0, "branch_ok": 0, "committed": 0},
}
"""What each agent scores on a task checked by its own `check.py`."""


def expected(agent: str, repos: tuple[str, ...] = ()) -> dict[str, int]:
    """What `agent` must score on a task whose upstream repos are `repos`.

    Every repo is a key of its own: the reference solution passes each, and
    doing nothing fails each, which shows every repo has tests that fail
    until the change is made.
    """
    return {**EXPECTED[agent], **{f"repo_{name}": int(agent == "oracle") for name in repos}}


def upstream_repos(task: Path) -> tuple[str, ...]:
    """The upstream repos of a built task, from its `spec.json`."""
    spec = json.loads((task / "tests" / "spec.json").read_text())
    return tuple(spec.get("upstream", {}))


def problems(agent: str, arm: str, tasks: dict[str, tuple[str, ...]], trials: list[Trial]) -> list[str]:
    """Every way the `agent` run of `arm` differs from what a sound task gives.
    `tasks` maps each task to its upstream repos, if it has any."""
    found = []
    by_task = {t.task: t for t in trials if t.arm == arm}
    for task, repos in tasks.items():
        label = f"{agent} {arm} {task}"
        trial = by_task.get(task)
        if trial is None:
            found.append(f"{label}: no trial")
        elif not trial.rewards:
            found.append(f"{label}: no verdict ({trial.error or 'unknown error'}), see {trial.dir}")
        else:
            for key, want in expected(agent, repos).items():
                if trial.rewards.get(key) != want:
                    found.append(f"{label}: {key} is {trial.rewards.get(key)}, want {want}")
    return found


def main(argv: list[str] | None = None) -> None:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--build", type=Path, default=BENCH / "build", help="directory `build` wrote to")
    parser.add_argument("--concurrency", type=int, default=3, help="trials Harbor runs at once")
    args = parser.parse_args(argv)
    harbor = Path(sys.executable).parent / "harbor"
    jobs = args.build / "jobs"
    stamp = time.strftime("%Y%m%d-%H%M%S")

    found = []
    for agent in EXPECTED:
        for arm in ARMS:
            dataset = args.build / "tasks" / arm
            built = sorted(p for p in dataset.iterdir() if p.is_dir()) if dataset.is_dir() else []
            tasks = {p.name: upstream_repos(p) for p in built}
            if not tasks:
                parser.error(f"no tasks in {dataset}: run `just bench-build`")
            job = f"validate-{stamp}-{agent}-{arm}"
            command = [str(harbor), "run", "-p", str(dataset), "-a", agent, "-o", str(jobs)]
            command += ["--job-name", job, "-n", str(args.concurrency), "-y", "-q"]
            subprocess.run(command, check=True)
            found += problems(agent, arm, tasks, load_trials(jobs / job))

    if found:
        sys.exit("\n".join(["validation failed:", *found]))
    print("validation passed")


if __name__ == "__main__":
    main()
