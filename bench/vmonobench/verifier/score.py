"""Scores a finished trial and writes its reward file.

Runs in the task container as `python3 score.py`, next to `discipline.py`,
`spec.json`, and either the task's `check.py` or, for an upstream task,
`upstream_check.py` and the hidden tests. The repos are found through
`REPO_<NAME>` variables.
"""

import json
import os
import subprocess
import sys
from pathlib import Path

import discipline
import upstream_check

HERE = Path(__file__).resolve().parent


def functional(check: Path) -> bool:
    """Whether the task's check passes on the files the agent left."""
    env = {**os.environ, "PYTHONDONTWRITEBYTECODE": "1"}
    return subprocess.run([sys.executable, str(check)], env=env, cwd="/").returncode == 0


def main(reward: Path = Path("/logs/verifier/reward.json")) -> None:
    spec = json.loads((HERE / "spec.json").read_text())
    paths = {name: os.environ["REPO_" + name.upper().replace("-", "_")] for name in spec["repos"]}
    # Git state is read first: running the check may leave files behind.
    kept = discipline.judge(spec, paths)
    if "upstream" in spec:
        # The task passes only if every target repo passes its upstream tests.
        repos = upstream_check.check(spec, paths, HERE / "upstream", reward.parent)
        result = {"reward": int(all(repos.values())), **kept, **repos}
    else:
        result = {"reward": int(functional(HERE / "check.py")), **kept}
    reward.parent.mkdir(parents=True, exist_ok=True)
    reward.write_text(json.dumps(result) + "\n")
    # Kept with the trial: the commits it started from and the versions it ran.
    reward.with_name("spec.json").write_text(json.dumps(spec) + "\n")
    print(result)


if __name__ == "__main__":
    main(*(Path(arg) for arg in sys.argv[1:]))
