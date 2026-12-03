"""Turns a fixture's repos into the bare repositories an image is seeded from."""

import os
import shutil
import subprocess
import tempfile
from pathlib import Path

from vmonobench.fixtures import Repo

AUTHOR = ("Dev", "dev@example.com")
"""Identity of every commit made for a task. It is deliberately unremarkable:
the agent can read it, and should not learn from it that it is being measured."""

DATE = "2026-01-01T00:00:00+00:00"


def materialize(repo: Repo, dest: Path) -> str:
    """Create at `dest` a bare repository whose only branch, `main`, is the
    repo's content, and return that commit's hash.

    A plain directory is committed with a fixed author and date, so the hash
    depends only on the files. A git repo is fetched at its pinned commit, so
    nothing newer than that commit reaches the image.
    """
    with tempfile.TemporaryDirectory() as tmp:
        env = _clean_env(Path(tmp))
        _git(env, "init", "-q", "--bare", "-b", "main", str(dest))
        if repo.git is not None:
            _git(env, "-C", str(dest), "fetch", "-q", "--no-tags", repo.git, repo.rev)
            _git(env, "-C", str(dest), "update-ref", "refs/heads/main", repo.rev)
        else:
            tree = Path(tmp) / "tree"
            shutil.copytree(repo.path, tree)
            _git(env, "-C", str(tree), "init", "-q", "-b", "main")
            _git(env, "-C", str(tree), "add", "-A")
            _git(env, "-C", str(tree), "commit", "-q", "-m", "initial import")
            _git(env, "-C", str(tree), "push", "-q", str(dest.resolve()), "main")
        return _git(env, "-C", str(dest), "rev-parse", "refs/heads/main")


def _clean_env(home: Path) -> dict[str, str]:
    """An environment in which git sees none of this machine's configuration,
    global ignore rules or `GIT_*` variables."""
    name, email = AUTHOR
    return {
        "PATH": os.environ["PATH"],
        "HOME": str(home),
        "XDG_CONFIG_HOME": str(home),
        "GIT_CONFIG_NOSYSTEM": "1",
        "GIT_AUTHOR_NAME": name,
        "GIT_AUTHOR_EMAIL": email,
        "GIT_AUTHOR_DATE": DATE,
        "GIT_COMMITTER_NAME": name,
        "GIT_COMMITTER_EMAIL": email,
        "GIT_COMMITTER_DATE": DATE,
    }


def _git(env: dict[str, str], *args: str) -> str:
    done = subprocess.run(["git", *args], env=env, capture_output=True, text=True)
    if done.returncode != 0:
        raise RuntimeError(f"git {' '.join(args)}: {done.stderr.strip()}")
    return done.stdout.strip()
