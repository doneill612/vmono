"""Builds what an upstream task is checked and solved with, from upstream
commits. Runs on the build machine only: nothing from a gold commit reaches the
image the agent works in."""

import io
import shlex
import subprocess
import tarfile
import tempfile
from pathlib import Path

from vmonobench.fixtures import SpecError
from vmonobench.repos import cached, clean_env
from vmonobench.tasks import Task

SOLVE_HEAD = """#!/bin/bash
# Reference solution, replayed by Harbor's oracle agent: each repo's upstream
# change without its tests, committed on the task's branch.
set -euo pipefail
here="$(cd "$(dirname "$0")" && pwd)"

apply() {
    git -C "$1" checkout -q -B "$BENCH_BRANCH"
    git -C "$1" apply --whitespace=nowarn "$here/$2"
    git -C "$1" add -A
    git -C "$1" commit -q -m "make the change"
}

"""


def write(task: Task, tests: Path, solution: Path, cache: Path | None = None) -> None:
    """Write the hidden tests of every upstream repo of `task` under
    `tests/upstream/<repo>/`, and its solution, one patch per repo and a
    `solve.sh` applying them, into `solution`.

    The tests are the listed paths as they are at the gold commit. The patch is
    everything else that changed from the fixture's commit to gold. `cache` is
    where upstream commits are fetched to (see `repos.cached`); without one, a
    temporary directory is used.
    """
    with tempfile.TemporaryDirectory() as tmp:
        cache = cache or Path(tmp) / "cache"
        solution.mkdir(parents=True, exist_ok=True)
        script = SOLVE_HEAD
        for upstream in task.upstream:
            repo = task.fixture.repo(upstream.repo)
            cached(repo.git, repo.rev, cache)
            store = cached(repo.git, upstream.gold, cache)
            where = f"task {task.id}: upstream.{upstream.repo}"
            _extract(store, upstream.gold, upstream.tests, tests / "upstream" / upstream.repo, where)
            patch = _diff(store, repo.rev, upstream.gold, upstream.tests)
            if not patch.strip():
                raise SpecError(f"{where}: nothing but the tests changed up to gold")
            (solution / f"{upstream.repo}.patch").write_bytes(patch)
            script += f"apply \"$REPO_{upstream.repo.upper().replace('-', '_')}\" {shlex.quote(upstream.repo + '.patch')}\n"
        (solution / "solve.sh").write_text(script)
        (solution / "solve.sh").chmod(0o755)


def _extract(store: Path, gold: str, paths: tuple[str, ...], dest: Path, where: str) -> None:
    """Copy `paths` as they are at `gold` to `dest`, keeping their place in
    the repo."""
    for path in paths:
        listed = _run(store, "ls-tree", "--name-only", gold, "--", path)
        if not listed.strip():
            raise SpecError(f"{where}: {path} is not in the gold commit")
    archive = _run(store, "archive", "--format=tar", gold, "--", *paths)
    dest.mkdir(parents=True, exist_ok=True)
    with tarfile.open(fileobj=io.BytesIO(archive)) as tar:
        tar.extractall(dest, filter="data")


def _diff(store: Path, base: str, gold: str, tests: tuple[str, ...]) -> bytes:
    """The change from `base` to `gold` outside `tests`, as a patch `git
    apply` takes, binary files included."""
    excluded = [f":(exclude,top){path}" for path in tests]
    return _run(store, "diff", "--binary", "--no-color", "--no-ext-diff", "--no-renames", base, gold, "--", *excluded)


def _run(store: Path, *args: str) -> bytes:
    with tempfile.TemporaryDirectory() as home:
        done = subprocess.run(["git", "-C", str(store), *args], env=clean_env(Path(home)), capture_output=True)
    if done.returncode != 0:
        raise RuntimeError(f"git {' '.join(args)}: {done.stderr.decode().strip()}")
    return done.stdout
