"""Scores a finished trial and writes its reward file.

Runs in the task container as `python3 score.py`, next to `spec.json` and the
task's `check.py`.
"""

import json
import os
import subprocess
import sys
from pathlib import Path

HERE = Path(__file__).resolve().parent


def functional(check: Path) -> bool:
    """Whether the task's check passes on the files the agent left."""
    env = {**os.environ, "PYTHONDONTWRITEBYTECODE": "1"}
    return subprocess.run([sys.executable, str(check)], env=env, cwd="/").returncode == 0


def main(reward: Path = Path("/logs/verifier/reward.json")) -> None:
    result = {"reward": int(functional(HERE / "check.py"))}
    reward.parent.mkdir(parents=True, exist_ok=True)
    reward.write_text(json.dumps(result) + "\n")
    print(result)


if __name__ == "__main__":
    main(*(Path(arg) for arg in sys.argv[1:]))
