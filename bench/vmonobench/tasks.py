"""Task specs: what the agent is asked to do against a fixture, and how it is checked."""

import re
from dataclasses import dataclass
from pathlib import Path

from vmonobench.fixtures import Fixture, SpecError, check_name, load_fixture, read_text, read_toml

FAMILIES = ("cross-repo", "context", "scope")

LEAKS = re.compile(r"vmono|_ref\b", re.IGNORECASE)
"""Words an instruction must not use: it is given unchanged to every arm, so it
cannot name the product or its layout."""


@dataclass(frozen=True)
class Task:
    """One task, named after its directory.

    `session` is the name of the work: the vmono session and its branch, and the
    branch the hand-written context file asks for. It must not hint at the
    answer. `changes` lists the active repos a correct solution has to commit to.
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

    @property
    def checks_dir(self) -> Path:
        return self.dir / "checks"

    @property
    def solution_dir(self) -> Path:
        return self.dir / "solution"


def load_task(directory: Path, fixtures_dir: Path) -> Task:
    """Read the task in `directory`.

    The directory holds `task.toml`, `instruction.md`, `checks/check.py` and
    `solution/solve.sh`. The check and the solution find the repos through
    `REPO_<NAME>` environment variables, never by assuming a layout.
    """
    task_id = directory.name
    check_name(task_id, "task")
    data = read_toml(directory / "task.toml")
    unknown = set(data) - {"fixture", "family", "session", "changes", "agent_timeout_sec", "verifier_timeout_sec"}
    if unknown:
        raise SpecError(f"task {task_id}: unknown keys {sorted(unknown)}")
    fixture = load_fixture(fixtures_dir / str(data.get("fixture", "")))
    family = data.get("family")
    if family not in FAMILIES:
        raise SpecError(f"task {task_id}: family must be one of {', '.join(FAMILIES)}")
    session = data.get("session", "")
    check_name(session, "session")
    changes = tuple(data.get("changes", []))
    active = {r.name for r in fixture.active}
    if not changes or not set(changes) <= active:
        raise SpecError(f"task {task_id}: changes must name active repos of {fixture.name}")
    instruction = read_text(directory / "instruction.md")
    if leak := LEAKS.search(instruction):
        raise SpecError(f"task {task_id}: the instruction must not say {leak.group()!r}")
    read_text(directory / "checks" / "check.py")
    read_text(directory / "solution" / "solve.sh")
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
    )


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
