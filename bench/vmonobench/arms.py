"""The arms: the ways a task's workspace is prepared. Nothing else differs
between them."""

import shlex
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


def vmono(task: Task, layout: Layout = Layout()) -> Workspace:
    """A vmono session on a package holding the fixture, built by the binary
    under test with its own CLI.

    The environment holds what `vmono open` would set for Claude Code, since
    the agent is started without it.
    """
    fixture = task.fixture
    session_dir = f"{layout.work}/{fixture.name}/{task.session}"
    files = {"purpose.md": fixture.purpose}
    if fixture.context:
        files["context.md"] = fixture.context

    new = ["vmono", "new", fixture.name, "--session", task.session]
    for flag, group in (("--active", fixture.active), ("--ref", fixture.references)):
        if group:
            new += [flag, ",".join(r.name for r in group)]
    for name in files:
        new += [f"--{name.removesuffix('.md')}-file", f"{layout.context}/{name}"]
    commands = [
        ["vmono", "init", "--source-root", layout.sources, "--package-root", layout.work],
        new,
        *(["vmono", "role", "--", fixture.name, r.name, r.role] for r in fixture.repos if r.role),
        *(["vmono", "note", "--", fixture.name, note] for note in fixture.notes),
    ]

    repos = {r.name: f"{session_dir}/{r.name}" for r in fixture.active}
    repos |= {r.name: f"{session_dir}/_ref/{r.name}" for r in fixture.references}
    return Workspace(
        workdir=session_dir,
        repos=repos,
        setup="".join(shlex.join(command) + "\n" for command in commands),
        files=files,
        tools=("vmono",),
        env={
            "VMONO_PACKAGE": fixture.name,
            "VMONO_SESSION": task.session,
            "VMONO_ROOT": session_dir,
            "VMONO_BRANCH": task.session,
            "VMONO_AUTHOR": "agent:claude",
        },
    )


ARMS: dict[str, Callable[..., Workspace]] = {"bare": bare, "handwritten": handwritten, "vmono": vmono}
