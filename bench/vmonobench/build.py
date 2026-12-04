"""Generates Harbor task directories: one per task per arm, under
`build/tasks/<arm>/<task>/`."""

import argparse
import fnmatch
import json
import shutil
import subprocess
from importlib.metadata import version
from pathlib import Path

from vmonobench.arms import ARMS, Workspace
from vmonobench.datasets import describe, fetch, load_lock
from vmonobench.image import CLAUDE_VERSION, Layout, dockerfile, python_paths, seed_script
from vmonobench.repos import materialize
from vmonobench.tasks import Task, load_roots
from vmonobench.upstream import write as write_upstream

BENCH = Path(__file__).resolve().parent.parent
VERIFIER = Path(__file__).resolve().parent / "verifier"

LOCK = "datasets.lock.toml"
"""The data repositories a build uses unless `--data` names others."""

TEST_SH = "#!/bin/sh\nexec python3 /tests/score.py\n"


def repo_variable(name: str) -> str:
    """The variable that tells a solution or a check where a repo is."""
    return "REPO_" + name.upper().replace("-", "_")


def write_task(
    task: Task,
    arm: str,
    out: Path,
    vmono: Path,
    layout: Layout = Layout(),
    versions: dict | None = None,
    cache: Path | None = None,
) -> Path:
    """Write the Harbor task for `task` in `arm` under `out` and return it.

    `vmono` is the binary installed into images whose arm asks for it.
    `versions`, from `provenance`, is kept in the task's `spec.json`, which
    every trial copies into its results. `cache` is where pinned git repos
    are kept between tasks, as described by `repos.cached`.
    """
    workspace = ARMS[arm](task, layout)
    root = out / arm / task.id
    if root.exists():
        shutil.rmtree(root)

    environment = root / "environment"
    context = environment / "workspace"
    (context / "seed").mkdir(parents=True)
    commits = {r.name: materialize(r, context / "seed" / f"{r.name}.git", cache) for r in task.fixture.repos}
    setup = seed_script(task.fixture, layout) + workspace.setup + python_paths(task.fixture, workspace.repos, layout)
    (context / "setup.sh").write_text(setup)
    for name, text in workspace.files.items():
        (context / name).write_text(text)
    for tool in workspace.tools:
        shutil.copy(vmono if tool == "vmono" else Path(tool), environment / tool)
    if task.fixture.requirements:
        (environment / "requirements.txt").write_text("\n".join(task.fixture.requirements) + "\n")
    image = dockerfile(workspace.workdir, workspace.tools, workspace.env, bool(task.fixture.requirements))
    (environment / "Dockerfile").write_text(image)

    (root / "instruction.md").write_text(task.instruction)
    (root / "task.toml").write_text(task_toml(task, arm, workspace))

    if task.upstream:
        write_upstream(task, root / "tests", root / "solution", cache)
    else:
        shutil.copytree(task.checks_dir, root / "tests")
        shutil.copytree(task.solution_dir, root / "solution")
        (root / "solution" / "solve.sh").chmod(0o755)
    for source in VERIFIER.glob("*.py"):
        shutil.copy(source, root / "tests" / source.name)
    spec = {
        "family": task.family,
        "fixture": task.fixture.name,
        "repos": {
            r.name: {"mode": r.mode, "base": commits[r.name], **({"import_path": r.import_path} if r.import_path else {})}
            for r in task.fixture.repos
        },
        "changes": list(task.changes),
        "remotes": layout.remotes,
        "sources": layout.sources,
        "versions": versions or {},
    }
    if task.upstream:
        spec["upstream"] = {u.repo: {"tests": list(u.tests), "run": u.run} for u in task.upstream}
    (root / "tests" / "spec.json").write_text(json.dumps(spec, indent=2) + "\n")
    (root / "tests" / "test.sh").write_text(TEST_SH)
    (root / "tests" / "test.sh").chmod(0o755)
    return root


def task_toml(task: Task, arm: str, workspace: Workspace) -> str:
    """Harbor's task file. The repo locations reach the verifier and the
    solution only, never the agent."""
    repos = {repo_variable(name): path for name, path in workspace.repos.items()}
    sections = {
        "task": {"name": f"vmono-bench/{task.id}--{arm}"},
        "metadata": {"arm": arm, "task": task.id, "family": task.family, "fixture": task.fixture.name},
        "agent": {"timeout_sec": float(task.agent_timeout_sec)},
        "verifier": {"timeout_sec": float(task.verifier_timeout_sec)},
        "environment": {"build_timeout_sec": 900.0, "cpus": 2, "memory_mb": 4096},
        "verifier.env": repos,
        "solution.env": {**repos, "BENCH_BRANCH": task.session},
    }
    text = 'schema_version = "1.3"\n'
    for name, values in sections.items():
        text += f"\n[{name}]\n" + "".join(f"{key} = {json.dumps(value)}\n" for key, value in values.items())
    return text


def provenance(data: dict[str, Path] | None = None) -> dict[str, str]:
    """The versions of everything a task image and its run are made from.

    `data` maps the name of each data directory the tasks came from, beyond
    the benchmark's own, to its path; each is recorded as `data/<name>`, by
    `datasets.describe`.
    """
    described = subprocess.run(
        ["git", "describe", "--tags", "--always", "--dirty"], cwd=BENCH, capture_output=True, text=True, check=True
    )
    return {
        "vmono": described.stdout.strip(),
        "harbor": version("harbor"),
        "claude_code": CLAUDE_VERSION,
        **{f"data/{name}": describe(root) for name, root in sorted((data or {}).items())},
    }


def main(argv: list[str] | None = None) -> None:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument(
        "--bench", type=Path, default=BENCH, help="directory holding the built-in tasks/ and fixtures/, and build/"
    )
    parser.add_argument(
        "--data",
        type=Path,
        action="append",
        default=[],
        help="a data directory holding more tasks/ and fixtures/, used instead of the locked ones; may be repeated",
    )
    parser.add_argument(
        "--task", action="append", default=[], help="build only tasks whose name matches this glob; may be repeated"
    )
    args = parser.parse_args(argv)
    build = args.bench / "build"
    vmono = build / "vmono"
    if not vmono.is_file():
        parser.error(f"{vmono} is missing: run `just bench-binary`")
    data = {}
    for root in args.data:
        root = root.resolve()
        if not root.is_dir():
            parser.error(f"{root} is not a directory")
        if root.name in data:
            parser.error(f"two data directories are named {root.name}")
        data[root.name] = root
    if not args.data:
        data = {d.name: fetch(d, build / "datasets") for d in load_lock(args.bench / LOCK)}
    tasks = load_roots([args.bench, *data.values()])
    if args.task:
        tasks = [t for t in tasks if any(fnmatch.fnmatchcase(t.id, glob) for glob in args.task)]
    if not tasks:
        parser.error("there are no tasks to build")

    out = build / "tasks"
    if out.exists():
        shutil.rmtree(out)
    versions = provenance(data)
    for task in tasks:
        for arm in ARMS:
            write_task(task, arm, out, vmono, versions=versions, cache=build / "cache" / "git")
    print(f"wrote {len(tasks)} tasks for {len(ARMS)} arms under {out}")


if __name__ == "__main__":
    main()
