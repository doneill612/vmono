import json
import subprocess
import tomllib

from harbor.models.task.task import Task as HarborTask

from vmonobench.arms import ARMS
from vmonobench.build import BENCH, main, provenance


def built(task_dir, tmp_path):
    (tmp_path / "build").mkdir()
    (tmp_path / "build" / "vmono").write_text("binary")
    main(["--bench", str(tmp_path)])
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
