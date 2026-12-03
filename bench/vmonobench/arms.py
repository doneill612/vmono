"""The arms: the ways a task's workspace is prepared. Nothing else differs
between them."""

from collections.abc import Callable
from dataclasses import dataclass, field

from vmonobench.image import Layout
from vmonobench.tasks import Task


@dataclass(frozen=True)
class Workspace:
    """How one arm prepares one task.

    `setup` runs after the fixture is seeded, with `files` present in the
    layout's context directory. `repos` maps each repo to where the agent works
    on it, which is how the solution and the checks find it. `tools` and `env`
    go into the image as described by `image.dockerfile`.
    """

    workdir: str
    repos: dict[str, str]
    setup: str
    files: dict[str, str] = field(default_factory=dict)
    tools: tuple[str, ...] = ()
    env: dict[str, str] = field(default_factory=dict)


def bare(task: Task, layout: Layout = Layout()) -> Workspace:
    """Every repo cloned side by side, and nothing else."""
    repos = {r.name: f"{layout.work}/{r.name}" for r in task.fixture.repos}
    setup = "".join(f"git clone -q {layout.remotes}/{name}.git {path}\n" for name, path in repos.items())
    return Workspace(workdir=layout.work, repos=repos, setup=setup)


def handwritten(task: Task, layout: Layout = Layout()) -> Workspace:
    """The bare workspace, plus the context file a person wrote for the fixture."""
    plain = bare(task, layout)
    files = {
        "AGENTS.md": task.fixture.handwritten.replace("{branch}", task.session),
        "CLAUDE.md": "@AGENTS.md\n",
    }
    copy = "".join(f"cp {layout.context}/{name} {layout.work}/{name}\n" for name in files)
    return Workspace(workdir=plain.workdir, repos=plain.repos, setup=plain.setup + copy, files=files)


ARMS: dict[str, Callable[..., Workspace]] = {"bare": bare, "handwritten": handwritten}
