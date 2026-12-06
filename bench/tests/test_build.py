import json
import os
import shutil
import subprocess
import tomllib

from harbor.models.task.task import Task as HarborTask

from vmonobench.arms import ARMS
from vmonobench.build import BENCH, main, provenance
from vmonobench.datasets import describe


def built(task_dir, tmp_path, *args):
    (tmp_path / "build").mkdir()
    (tmp_path / "build" / "vmono").write_text("binary")
    main(["--bench", str(tmp_path), *args])
    return {arm: tmp_path / "build" / "tasks" / arm / "add-timeout" for arm in ARMS}


def test_every_arm_is_a_task_harbor_loads(task_dir, tmp_path):
    for arm, root in built(task_dir, tmp_path).items():
        loaded = HarborTask(root)
        assert loaded.config.verifier.env["REPO_API"].endswith("/api")
        assert (root / "tests" / "test.sh").stat().st_mode & 0o111
        assert (root / "environment" / "workspace" / "seed" / "spec.git" / "HEAD").is_file()
        assert (root / "environment" / "vmono").exists() == (arm == "vmono")


def test_arms_differ_only_in_how_the_workspace_is_made(task_dir, tmp_path):
    roots = built(task_dir, tmp_path)
    for name in ("instruction.md", "tests/check.py", "tests/spec.json", "solution/solve.sh"):
        assert len({(root / name).read_text() for root in roots.values()}) == 1, name
    configs = [tomllib.loads((root / "task.toml").read_text()) for root in roots.values()]
    for key in ("agent", "verifier", "environment"):
        stripped = [{k: v for k, v in c[key].items() if k != "env"} for c in configs]
        assert all(s == stripped[0] for s in stripped), key


def test_the_branch_is_only_told_to_the_solution(task_dir, tmp_path):
    root = built(task_dir, tmp_path)["bare"]
    config = tomllib.loads((root / "task.toml").read_text())
    assert config["solution"]["env"]["BENCH_BRANCH"] == "request-work"
    assert "BENCH_BRANCH" not in config["verifier"]["env"]
    assert "request-work" not in (root / "environment" / "Dockerfile").read_text()
    spec = json.loads((root / "tests" / "spec.json").read_text())
    assert spec["changes"] == ["api"]


def test_provenance_names_vmono_as_its_build_does():
    described = subprocess.run(
        ["git", "describe", "--tags", "--always"], cwd=BENCH, capture_output=True, text=True, check=True
    )
    assert provenance()["vmono"].removesuffix("-dirty") == described.stdout.strip()


def test_every_task_carries_the_versions_it_was_built_from(task_dir, tmp_path):
    root = built(task_dir, tmp_path)["vmono"]
    spec = json.loads((root / "tests" / "spec.json").read_text())
    assert spec["versions"] == provenance()
    assert len(spec["repos"]["api"]["base"]) == 40


def test_tasks_from_a_data_directory_are_built_and_recorded(task_dir, tmp_path):
    data = tmp_path / "elsewhere" / "more-data"
    shutil.copytree(task_dir, data / "tasks" / "from-data")
    built(task_dir, tmp_path, "--data", str(data))
    root = tmp_path / "build" / "tasks" / "bare" / "from-data"
    spec = json.loads((root / "tests" / "spec.json").read_text())
    assert spec["versions"]["data/more-data"] == "unversioned"
    assert (tmp_path / "build" / "tasks" / "bare" / "add-timeout").is_dir()


def test_tasks_can_be_chosen_by_name(task_dir, tmp_path):
    shutil.copytree(task_dir, tmp_path / "tasks" / "other-task")
    built(task_dir, tmp_path, "--task", "oth*")
    assert sorted(p.name for p in (tmp_path / "build" / "tasks" / "bare").iterdir()) == ["other-task"]


def test_without_data_directories_the_locked_datasets_are_built(task_dir, tmp_path):
    data = tmp_path / "data-src"
    shutil.copytree(task_dir, data / "tasks" / "from-lock")
    git = lambda *args: subprocess.run(["git", "-C", str(data), *args], check=True, capture_output=True, text=True)
    git("init", "-q")
    git("add", "-A")
    git("-c", "user.name=a", "-c", "user.email=a@b", "commit", "-qm", "data")
    commit = git("rev-parse", "HEAD").stdout.strip()
    lock = f'[[datasets]]\nname = "locked"\nurl = "file://{data}"\ncommit = "{commit}"\n'
    (tmp_path / "datasets.lock.toml").write_text(lock)
    built(task_dir, tmp_path)
    spec = json.loads((tmp_path / "build" / "tasks" / "bare" / "from-lock" / "tests" / "spec.json").read_text())
    assert spec["versions"]["data/locked"] == commit
    assert (tmp_path / "build" / "datasets" / f"locked@{commit}").is_dir()


def test_describe_marks_a_data_directory_with_changes(tmp_path):
    env = {"GIT_AUTHOR_NAME": "a", "GIT_AUTHOR_EMAIL": "a@b", "GIT_COMMITTER_NAME": "a", "GIT_COMMITTER_EMAIL": "a@b"}
    git = lambda *args: subprocess.run(["git", "-C", str(tmp_path), *args], check=True, env={**os.environ, **env})
    git("init", "-q")
    (tmp_path / "a.txt").write_text("a")
    git("add", "-A")
    git("commit", "-qm", "a")
    head = subprocess.run(["git", "-C", str(tmp_path), "rev-parse", "HEAD"], capture_output=True, text=True).stdout
    assert describe(tmp_path) == head.strip()
    (tmp_path / "b.txt").write_text("b")
    assert describe(tmp_path) == head.strip() + "-dirty"
