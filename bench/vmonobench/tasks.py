"""Task specs: what the agent is asked to do against a fixture, and how it is checked."""

import re
from dataclasses import dataclass
from pathlib import Path, PurePosixPath

from vmonobench.fixtures import COMMIT, Fixture, SpecError, check_name, load_fixture, read_text, read_toml

FAMILIES = ("cross-repo", "context", "scope")

LEAKS = re.compile(r"vmono|_ref\b", re.IGNORECASE)
"""Words an instruction must not use: it is given unchanged to every arm, so it
cannot name the product or its layout."""


@dataclass(frozen=True)
class Upstream:
    """The part of a task that one repo's upstream history settles.

    `gold` is the upstream commit that made the change, a descendant of the
    fixture's pinned `rev`. `tests` are paths, files or directories, whose
    versions at `gold` are the hidden tests: they are put over the agent's
    work when it is scored, and everything else that changed up to `gold` is
    the reference solution. `run` is the shell command, run at the top of the
    repo, that passes only when the change is made.
    """

    repo: str
    gold: str
    tests: tuple[str, ...]
    run: str


@dataclass(frozen=True)
class Task:
    """One task, named after its directory.

    `session` is the name of the work: the vmono session and its branch, and the
    branch the hand-written context file asks for. It must not hint at the
    answer. `changes` lists the active repos a correct solution has to commit to.

    A task is checked one of two ways. Either it has its own `checks/check.py`
    and `solution/solve.sh`, or it has `upstream`: one entry per repo, whose
    tests and solution are taken from upstream commits when the task is
    built, and `changes` is those repos.
    """

    id: str
    dir: Path
    fixture: Fixture
    family: str
    session: str
    changes: tuple[str, ...]
    instruction: str
    agent_timeout_sec: int
    verifier_timeout_sec: int
    upstream: tuple[Upstream, ...] = ()

    @property
    def checks_dir(self) -> Path:
        return self.dir / "checks"

    @property
    def solution_dir(self) -> Path:
        return self.dir / "solution"


def load_task(directory: Path, fixtures_dir: Path) -> Task:
    """Read the task in `directory`.

    The directory holds `task.toml` and `instruction.md`, and either
    `[upstream.<repo>]` tables in `task.toml` or `checks/check.py` and
    `solution/solve.sh`. The check and the solution find the repos through
    `REPO_<NAME>` environment variables, never by assuming a layout.
    """
    task_id = directory.name
    check_name(task_id, "task")
    data = read_toml(directory / "task.toml")
    keys = {"fixture", "family", "session", "changes", "upstream", "agent_timeout_sec", "verifier_timeout_sec"}
    unknown = set(data) - keys
    if unknown:
        raise SpecError(f"task {task_id}: unknown keys {sorted(unknown)}")
    fixture = load_fixture(fixtures_dir / str(data.get("fixture", "")))
    family = data.get("family")
    if family not in FAMILIES:
        raise SpecError(f"task {task_id}: family must be one of {', '.join(FAMILIES)}")
    session = data.get("session", "")
    check_name(session, "session")
    instruction = read_text(directory / "instruction.md")
    if leak := LEAKS.search(instruction):
        raise SpecError(f"task {task_id}: the instruction must not say {leak.group()!r}")

    upstream = ()
    if "upstream" in data:
        if "changes" in data:
            raise SpecError(f"task {task_id}: upstream tasks derive changes from their upstream repos")
        for name in ("checks", "solution"):
            if (directory / name).exists():
                raise SpecError(f"task {task_id}: upstream tasks are built with no {name}/ of their own")
        upstream = tuple(_upstream(task_id, fixture, name, entry) for name, entry in data["upstream"].items())
        if not upstream:
            raise SpecError(f"task {task_id}: upstream names no repos")
        changes = tuple(u.repo for u in upstream)
    else:
        changes = tuple(data.get("changes", []))
        read_text(directory / "checks" / "check.py")
        read_text(directory / "solution" / "solve.sh")
    active = {r.name for r in fixture.active}
    if not changes or not set(changes) <= active:
        raise SpecError(f"task {task_id}: changes must name active repos of {fixture.name}")
    return Task(
        id=task_id,
        dir=directory,
        fixture=fixture,
        family=family,
        session=session,
        changes=changes,
        instruction=instruction,
        agent_timeout_sec=int(data.get("agent_timeout_sec", 900)),
        verifier_timeout_sec=int(data.get("verifier_timeout_sec", 120)),
        upstream=upstream,
    )


def _upstream(task_id: str, fixture: Fixture, name: str, entry: object) -> Upstream:
    where = f"task {task_id}: upstream.{name}"
    if not isinstance(entry, dict):
        raise SpecError(f"{where} must be a table")
    unknown = set(entry) - {"gold", "tests", "run"}
    if unknown:
        raise SpecError(f"{where}: unknown keys {sorted(unknown)}")
    try:
        repo = fixture.repo(name)
    except KeyError:
        raise SpecError(f"{where}: {fixture.name} has no repo {name}") from None
    if repo.git is None:
        raise SpecError(f"{where}: the repo must come from git, pinned with rev")
    gold = entry.get("gold", "")
    if not COMMIT.fullmatch(gold) or gold == repo.rev:
        raise SpecError(f"{where}: gold must be a full 40-character commit hash after rev")
    tests = entry.get("tests", [])
    if not tests or not all(isinstance(t, str) and _inside(t) for t in tests):
        raise SpecError(f"{where}: tests must list paths inside the repo")
    run = entry.get("run", "")
    if not isinstance(run, str) or not run.strip():
        raise SpecError(f"{where}: run must be a command")
    return Upstream(repo=name, gold=gold, tests=tuple(PurePosixPath(t).as_posix() for t in tests), run=run)


def _inside(path: str) -> bool:
    """Whether `path` names something below a repo's top, not the top itself."""
    parts = PurePosixPath(path).parts
    return bool(parts) and not PurePosixPath(path).is_absolute() and ".." not in parts and "\\" not in path


def load_tasks(tasks_dir: Path, fixtures_dir: Path) -> list[Task]:
    """Every task under `tasks_dir`, in name order."""
    return [load_task(d, fixtures_dir) for d in sorted(tasks_dir.iterdir()) if d.is_dir()]


def load_roots(roots: list[Path]) -> list[Task]:
    """Every task in a set of data roots, in name order.

    A root is a directory holding `fixtures/` and `tasks/`, either of which may
    be missing: the benchmark's own `bench/`, or a data repository kept apart
    from it. A task may use a fixture from any root, so fixture names, like
    task names, must be unique across all of them.
    """
    fixtures: dict[str, Path] = {}
    tasks: dict[str, Path] = {}
    for root in roots:
        for kind, found in (("fixtures", fixtures), ("tasks", tasks)):
            parent = root / kind
            for directory in sorted(parent.iterdir()) if parent.is_dir() else []:
                if not directory.is_dir():
                    continue
                if directory.name in found:
                    raise SpecError(f"{directory} has the same name as {found[directory.name]}")
                found[directory.name] = directory

    result = []
    for name in sorted(tasks):
        fixture = str(read_toml(tasks[name] / "task.toml").get("fixture", ""))
        if fixture not in fixtures:
            raise SpecError(f"task {name}: no fixture named {fixture!r}")
        result.append(load_task(tasks[name], fixtures[fixture].parent))
    return result
