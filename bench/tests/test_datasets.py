import subprocess

import pytest

from vmonobench.datasets import Dataset, describe, fetch, load_lock
from vmonobench.fixtures import SpecError

from helpers import isolated_env, run


def data_repo(tmp_path):
    """A data repository with two commits, returning its URL and both hashes."""
    repo = tmp_path / "data-src"
    env = isolated_env(tmp_path / "home")
    run(
        f"git init -q -b main {repo} && cd {repo}"
        " && git -c user.name=a -c user.email=a@b commit -q --allow-empty -m one"
        " && mkdir tasks && echo x > tasks/x"
        " && git add -A && git -c user.name=a -c user.email=a@b commit -q -m two",
        env,
    )
    log = run(f"git -C {repo} log --format=%H", env).split()
    return f"file://{repo}", log[1], log[0]


def test_a_locked_dataset_is_fetched_at_its_commit_without_history(tmp_path):
    url, first, second = data_repo(tmp_path)
    dest = fetch(Dataset("more", url, second), tmp_path / "datasets")
    assert dest == tmp_path / "datasets" / f"more@{second}"
    assert (dest / "tasks" / "x").is_file()
    assert describe(dest) == second
    count = subprocess.run(["git", "-C", str(dest), "rev-list", "--count", "HEAD"], capture_output=True, text=True)
    assert count.stdout.strip() == "1"
    assert fetch(Dataset("more", "file:///nowhere", second), tmp_path / "datasets") == dest


def test_a_failed_fetch_leaves_nothing_behind(tmp_path):
    with pytest.raises(RuntimeError, match="dataset more"):
        fetch(Dataset("more", f"file://{tmp_path}/nowhere", "a" * 40), tmp_path / "datasets")
    assert list((tmp_path / "datasets").iterdir()) == []


def test_the_lock_file_pins_full_commits(tmp_path):
    lock = tmp_path / "lock.toml"
    assert load_lock(lock) == []
    lock.write_text(f'[[datasets]]\nname = "more"\nurl = "file:///x"\ncommit = "{"a" * 40}"\n')
    assert load_lock(lock) == [Dataset("more", "file:///x", "a" * 40)]
    lock.write_text('[[datasets]]\nname = "more"\nurl = "file:///x"\ncommit = "main"\n')
    with pytest.raises(SpecError, match="40-character"):
        load_lock(lock)


def test_the_shipped_lock_file_loads():
    from vmonobench.build import BENCH, LOCK

    load_lock(BENCH / LOCK)
