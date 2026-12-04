"""Turns a fixture's repos into the bare repositories an image is seeded from."""

import hashlib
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


def materialize(repo: Repo, dest: Path, cache: Path | None = None) -> str:
    """Create at `dest` a bare repository whose only branch, `main`, is the
    repo's content, and return that commit's hash.

    A plain directory is committed with a fixed author and date, so the hash
    depends only on the files. A git repo is fetched at its pinned commit and
    without history: nothing newer reaches the image, and the agent cannot
    read the project's past from it. With `cache`, the commit is fetched
    through `cached`, so each one is downloaded once per build machine.
    """
    with tempfile.TemporaryDirectory() as tmp:
        env = _clean_env(Path(tmp))
        _git(env, "init", "-q", "--bare", "-b", "main", str(dest))
        if repo.git is not None:
            source = _url(cached(repo.git, repo.rev, cache)) if cache else _url(repo.git)
            _git(env, "-C", str(dest), "fetch", "-q", "--depth", "1", "--no-tags", source, repo.rev)
            _git(env, "-C", str(dest), "update-ref", "refs/heads/main", repo.rev)
        else:
            tree = Path(tmp) / "tree"
            shutil.copytree(repo.path, tree)
            _git(env, "-C", str(tree), "init", "-q", "-b", "main")
            _git(env, "-C", str(tree), "add", "-A")
            _git(env, "-C", str(tree), "commit", "-q", "-m", "initial import")
            _git(env, "-C", str(tree), "push", "-q", str(dest.resolve()), "main")
        return _git(env, "-C", str(dest), "rev-parse", "refs/heads/main")


def cached(url: str, rev: str, cache: Path) -> Path:
    """A bare repository under `cache` that holds `rev` of `url`, fetched
    without history the first time it is asked for.

    Each URL has its own repository, named after a hash of the URL. Every
    commit fetched is kept under `refs/pins/`, so it can be fetched again from
    the cache by its hash.
    """
    store = cache / (hashlib.sha256(url.encode()).hexdigest()[:16] + ".git")
    with tempfile.TemporaryDirectory() as tmp:
        env = _clean_env(Path(tmp))
        if not (store / "HEAD").is_file():
            _git(env, "init", "-q", "--bare", str(store))
        if not _has(env, store, rev):
            _git(env, "-C", str(store), "fetch", "-q", "--depth", "1", "--no-tags", _url(url), f"{rev}:refs/pins/{rev}")
    return store


def _has(env: dict[str, str], store: Path, rev: str) -> bool:
    done = subprocess.run(
        ["git", "-C", str(store), "rev-parse", "-q", "--verify", f"refs/pins/{rev}"], env=env, capture_output=True
    )
    return done.returncode == 0


def _url(location: str | Path) -> str:
    """`location` as a URL git honours `--depth` for: a local path becomes a
    `file://` URL, since git copies a plain path whole."""
    path = Path(location)
    return path.resolve().as_uri() if path.is_absolute() and path.exists() else str(location)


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
