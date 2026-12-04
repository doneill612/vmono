"""Checks an upstream task: each target repo, as the agent left it, against the
tests from its upstream commit.

Runs in the task container, next to `spec.json` and `upstream/<repo>/`, the
hidden tests, so it uses only the standard library.
"""

import os
import shutil
import subprocess
import tempfile
from pathlib import Path


def check(spec: dict, paths: dict[str, str], hidden: Path, logs: Path) -> dict[str, int]:
    """`repo_<name>` for every upstream repo of the task: 1 when its command
    passes.

    Every target repo is copied, without `.git`, so that neither the hidden
    tests nor what running them leaves behind reaches the agent's repos. The
    copies go first on `PYTHONPATH`, so each repo's tests import the other
    targets as the agent left them, together with the hidden tests. Repos that
    are not targets are imported from where they are, through the workspace's
    `.pth` file. Each command's output is kept in `logs/<repo>.log`.
    """
    upstream = spec["upstream"]
    scratch = Path(tempfile.mkdtemp(prefix="upstream-check-"))
    copies = {}
    for name in upstream:
        copies[name] = scratch / name
        shutil.copytree(paths[name], copies[name], symlinks=True, ignore=shutil.ignore_patterns(".git"))
        for test in upstream[name]["tests"]:
            _replace(copies[name] / test, hidden / name / test)

    imports = [
        str(copies[name] / details["import_path"])
        for name, details in spec["repos"].items()
        if name in copies and details.get("import_path")
    ]
    env = {
        **os.environ,
        "PYTHONPATH": os.pathsep.join([*imports, *filter(None, [os.environ.get("PYTHONPATH")])]),
        "PYTHONDONTWRITEBYTECODE": "1",
    }
    logs.mkdir(parents=True, exist_ok=True)
    results = {}
    for name, details in upstream.items():
        with open(logs / f"{name}.log", "w") as log:
            done = subprocess.run(
                details["run"], shell=True, cwd=copies[name], env=env, stdout=log, stderr=subprocess.STDOUT
            )
        results[f"repo_{name}"] = int(done.returncode == 0)
    shutil.rmtree(scratch, ignore_errors=True)
    return results


def _replace(target: Path, source: Path) -> None:
    """Put `source` where `target` is, removing whatever the agent left there:
    the hidden version of a test file or directory wins whole."""
    if target.is_symlink() or target.is_file():
        target.unlink()
    elif target.is_dir():
        shutil.rmtree(target)
    target.parent.mkdir(parents=True, exist_ok=True)
    if source.is_dir():
        shutil.copytree(source, target, symlinks=True)
    else:
        shutil.copy2(source, target, follow_symlinks=False)
