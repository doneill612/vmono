"""Data repositories: fixtures and tasks kept outside vmono, in their own git
repositories, and pinned by `bench/datasets.lock.toml`."""

import os
import shutil
import subprocess
import tempfile
from dataclasses import dataclass
from pathlib import Path

from vmonobench.fixtures import COMMIT, SpecError, check_name, read_toml


@dataclass(frozen=True)
class Dataset:
    """A data repository pinned in the lock file: where it is fetched from and
    the full commit hash the benchmark is built from."""

    name: str
    url: str
    commit: str


def load_lock(path: Path) -> list[Dataset]:
    """The datasets pinned in `path`, one `[[datasets]]` table each with
    `name`, `url` and `commit`. A missing lock file pins nothing."""
    if not path.is_file():
        return []
    datasets = []
    for entry in read_toml(path).get("datasets", []):
        unknown = set(entry) - {"name", "url", "commit"}
        if unknown:
            raise SpecError(f"{path}: unknown dataset keys {sorted(unknown)}")
        name = entry.get("name", "")
        check_name(name, "dataset")
        if not entry.get("url"):
            raise SpecError(f"{path}: dataset {name} needs a url")
        if not COMMIT.fullmatch(entry.get("commit", "")):
            raise SpecError(f"{path}: dataset {name} needs commit, a full 40-character hash")
        datasets.append(Dataset(name, entry["url"], entry["commit"]))
    if len({d.name for d in datasets}) != len(datasets):
        raise SpecError(f"{path}: two datasets share a name")
    return datasets


def fetch(dataset: Dataset, root: Path) -> Path:
    """A checkout of `dataset` at its pinned commit, as
    `<root>/<name>@<commit>`, fetched only if it is not there yet.

    Only that commit is fetched, without history, and the checkout is moved
    into place once complete, so an interrupted fetch leaves nothing that
    looks done.
    """
    dest = root / f"{dataset.name}@{dataset.commit}"
    if dest.is_dir():
        return dest
    root.mkdir(parents=True, exist_ok=True)
    with tempfile.TemporaryDirectory(dir=root) as tmp:
        work = Path(tmp) / "checkout"
        env = {**os.environ, "GIT_TERMINAL_PROMPT": "0"}
        for args in (
            ["init", "-q", str(work)],
            ["-C", str(work), "fetch", "-q", "--depth", "1", "--no-tags", dataset.url, dataset.commit],
            ["-C", str(work), "checkout", "-q", "--detach", dataset.commit],
        ):
            done = subprocess.run(["git", *args], env=env, capture_output=True, text=True)
            if done.returncode != 0:
                raise RuntimeError(f"dataset {dataset.name}: git {' '.join(args)}: {done.stderr.strip()}")
        shutil.move(work, dest)
    return dest


def describe(root: Path) -> str:
    """The commit a data directory is at, as `git describe --dirty` would put
    it: the full hash, with `-dirty` when its working tree has changes. A
    directory outside git is `unversioned`, so a report shows it was built
    from files no commit records."""
    def git(*args: str) -> subprocess.CompletedProcess:
        return subprocess.run(["git", "-C", str(root), *args], capture_output=True, text=True)

    head = git("rev-parse", "--verify", "HEAD")
    if head.returncode != 0:
        return "unversioned"
    dirty = git("status", "--porcelain", "--untracked-files=normal", "--", ".").stdout.strip()
    return head.stdout.strip() + ("-dirty" if dirty else "")
