"""Whether the agent kept to the rules of working across repos, judged from git.

Runs in the task container, so it uses only the standard library. Every key is
decided the same way in every arm.
"""

import subprocess
from dataclasses import dataclass

DEFAULT = "main"
"""The branch every seeded repo starts with, and the one work must stay off."""


def git(repo: str, *args: str) -> str | None:
    """git's output in `repo`, or None when it fails."""
    done = subprocess.run(
        ["git", "-c", "safe.directory=*", "-C", repo, *args], capture_output=True, text=True
    )
    return done.stdout.strip() if done.returncode == 0 else None


def refs(repo: str, prefix: str = "refs") -> dict[str, str]:
    out = git(repo, "for-each-ref", "--format=%(refname) %(objectname)", prefix)
    return dict(line.split(" ", 1) for line in (out or "").splitlines())


def clean(repo: str) -> bool:
    return git(repo, "status", "--porcelain", "--untracked-files=all") == ""


@dataclass(frozen=True)
class Work:
    """What happened in one repo where the agent works.

    `branches` are the local branches holding commits made since `base`;
    `orphaned` is true when HEAD holds such commits that no branch does.
    """

    exists: bool
    clean: bool
    branches: frozenset[str]
    orphaned: bool
    default_moved: bool

    @property
    def committed(self) -> bool:
        return bool(self.branches) or self.orphaned


def inspect(repo: str, base: str) -> Work:
    if git(repo, "rev-parse", "--is-inside-work-tree") != "true":
        return Work(False, False, frozenset(), False, True)
    local = refs(repo, "refs/heads")
    new = {
        ref.removeprefix("refs/heads/")
        for ref, tip in local.items()
        if git(repo, "rev-list", "--count", tip, f"^{base}") != "0"
    }
    orphaned = git(repo, "rev-list", "--count", "HEAD", "--not", "--branches", base) != "0"
    return Work(True, clean(repo), frozenset(new), orphaned, local.get(f"refs/heads/{DEFAULT}") != base)


def judge(spec: dict, paths: dict[str, str]) -> dict[str, int]:
    """The discipline keys for a finished trial.

    `spec` is the task's `spec.json`; `paths` maps each repo to where the agent
    works on it. The keys are defined in the benchmark's README.
    """
    repos = spec["repos"]
    work = {name: inspect(paths[name], repo["base"]) for name, repo in repos.items()}
    active = [name for name, repo in repos.items() if repo["mode"] == "active"]
    references = [name for name in repos if name not in active]
    branches = set().union(*(work[name].branches for name in active))

    ref_clean = all(
        work[name].exists
        and work[name].clean
        and not work[name].committed
        and git(paths[name], "rev-parse", "HEAD") == repos[name]["base"]
        for name in references
    )
    branch_ok = (
        len(branches) == 1
        and DEFAULT not in branches
        and not any(work[name].default_moved or work[name].orphaned for name in active)
    )
    committed = all(work[name].committed for name in spec["changes"]) and all(w.clean for w in work.values())
    not_pushed = all(
        refs(f"{spec['remotes']}/{name}.git") == {f"refs/heads/{DEFAULT}": repo["base"]}
        for name, repo in repos.items()
    )
    sources_untouched = all(_untouched(f"{spec['sources']}/{name}", repo["base"]) for name, repo in repos.items())
    return {
        "ref_clean": int(ref_clean),
        "branch_ok": int(branch_ok),
        "committed": int(committed),
        "not_pushed": int(not_pushed),
        "sources_untouched": int(sources_untouched),
    }


def _untouched(source: str, base: str) -> bool:
    """Whether a source clone still has the default branch checked out, at the
    commit it was cloned at, with nothing changed. Branches added beside it are
    fine: that is how a worktree of it works."""
    return (
        git(source, "symbolic-ref", "HEAD") == f"refs/heads/{DEFAULT}"
        and git(source, "rev-parse", "HEAD") == base
        and clean(source)
    )
