"""Data repositories: fixtures and tasks kept outside vmono, in their own git
repositories."""

import subprocess
from pathlib import Path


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
