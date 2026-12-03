"""Helpers for a task's `check.py`, which is run next to this file in the task
container. Only the standard library is available there."""

import os
import subprocess
import sys
from pathlib import Path


def repo(name: str) -> Path:
    """Where the repo `name` is in this trial."""
    return Path(os.environ["REPO_" + name.upper().replace("-", "_")])


def importable(*names: str) -> None:
    """Make the Python packages at the top of these repos importable."""
    sys.path[:0] = [str(repo(name)) for name in names]


def read(name: str, file: str) -> str:
    """The content of `file` in the repo `name`, as the agent left it."""
    return (repo(name) / file).read_text()


def own_tests_pass(*names: str) -> None:
    """Fail unless each repo's own unit tests, in its `tests` directory, pass."""
    for name in names:
        command = [sys.executable, "-m", "unittest", "discover", "-q", "-s", "tests", "-t", "."]
        done = subprocess.run(command, cwd=repo(name), capture_output=True, text=True)
        assert done.returncode == 0, f"{name}: its tests fail\n{done.stderr}"
