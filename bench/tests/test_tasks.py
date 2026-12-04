import shutil

import pytest

from vmonobench.fixtures import SpecError
from vmonobench.tasks import load_roots, load_task, load_tasks


def load(task_dir):
    return load_task(task_dir, task_dir.parent.parent / "fixtures")


def test_loads_a_task(task_dir):
    task = load(task_dir)
    assert (task.id, task.family, task.session, task.changes) == ("add-timeout", "cross-repo", "request-work", ("api",))
    assert task.fixture.name == "shop"
    assert (task.agent_timeout_sec, task.verifier_timeout_sec) == (900, 120)
    assert load_tasks(task_dir.parent, task_dir.parent.parent / "fixtures") == [task]


@pytest.mark.parametrize(
    "file, old, new, message",
    [
        ("task.toml", "cross-repo", "speed", "family must be"),
        ("task.toml", '["api"]', '["spec"]', "active repos"),
        ("task.toml", '["api"]', "[]", "active repos"),
        ("task.toml", "request-work", "Fix It", "session name"),
        ("task.toml", "family", "famly", "unknown keys"),
        ("instruction.md", "handle", "the vmono session's handle", "must not say"),
        ("instruction.md", "handle", "_ref/spec", "must not say"),
    ],
)
def test_rejects(task_dir, file, old, new, message):
    path = task_dir / file
    path.write_text(path.read_text().replace(old, new))
    with pytest.raises(SpecError, match=message):
        load(task_dir)


@pytest.mark.parametrize("file", ["instruction.md", "checks/check.py", "solution/solve.sh"])
def test_needs_every_file(task_dir, file):
    (task_dir / file).unlink()
    with pytest.raises(SpecError, match="missing"):
        load(task_dir)


def test_tasks_and_fixtures_come_from_every_root(task_dir, tmp_path):
    data = tmp_path / "data"
    other = data / "tasks" / "other-task"
    other.mkdir(parents=True)
    for file in ("task.toml", "instruction.md", "checks/check.py", "solution/solve.sh"):
        (other / file).parent.mkdir(parents=True, exist_ok=True)
        (other / file).write_text((task_dir / file).read_text())
    tasks = load_roots([tmp_path, data])
    assert [t.id for t in tasks] == ["add-timeout", "other-task"]
    assert tasks[1].fixture.dir == tmp_path / "fixtures" / "shop"


@pytest.mark.parametrize("kind, name", [("tasks", "add-timeout"), ("fixtures", "shop")])
def test_names_are_unique_across_roots(task_dir, tmp_path, kind, name):
    (tmp_path / "data" / kind / name).mkdir(parents=True)
    with pytest.raises(SpecError, match="same name"):
        load_roots([tmp_path, tmp_path / "data"])


def test_a_task_needs_a_fixture_in_some_root(task_dir, tmp_path):
    shutil.move(tmp_path / "fixtures", tmp_path / "elsewhere")
    with pytest.raises(SpecError, match="no fixture named 'shop'"):
        load_roots([tmp_path])
