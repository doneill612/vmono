"""An upstream task end to end, on this machine and without network: two repos
whose change upstream spans both, built, solved or not, and scored."""

import json
import os
import subprocess
from pathlib import Path

import pytest

from helpers import build_workspace, isolated_env, run
from vmonobench.arms import ARMS
from vmonobench.build import repo_variable, write_task
from vmonobench.fixtures import SpecError
from vmonobench.tasks import load_task

LIB_BASE = {
    "src/lib/__init__.py": 'def name():\n    return "a"\n',
    "tests/test_lib.py": "import unittest\nimport lib\n\n\nclass T(unittest.TestCase):\n"
    "    def test(self):\n        self.assertEqual(lib.name(), 'a')\n",
    ".gitignore": "__pycache__/\n",
}
LIB_GOLD = {
    "src/lib/__init__.py": 'def name():\n    return "b"\n\n\ndef shout(text):\n    return text.upper()\n',
    "tests/test_lib.py": "import unittest\nimport lib\n\n\nclass T(unittest.TestCase):\n"
    "    def test(self):\n        self.assertEqual(lib.name(), 'b')\n",
}
APP_BASE = {
    "app.py": "import lib\n\n\ndef greet():\n    return 'hi ' + lib.name()\n",
    "tests/test_app.py": "import unittest\nimport app\n\n\nclass T(unittest.TestCase):\n"
    "    def test(self):\n        self.assertEqual(app.greet(), 'hi a')\n",
    "tests/data/old.txt": "old\n",
    ".gitignore": "__pycache__/\n",
}
APP_GOLD = {
    "app.py": "import lib\n\n\ndef greet():\n    return lib.shout('hi ' + lib.name())\n",
    "tests/test_app.py": "import unittest\nimport app\n\n\nclass T(unittest.TestCase):\n"
    "    def test(self):\n        self.assertEqual(app.greet(), 'HI B')\n"
    "        self.assertEqual(open('tests/data/new.txt').read(), 'new\\n')\n",
    "tests/data/new.txt": "new\n",
}
RUN = "python3 -m unittest discover -q -s tests"


def history(path: Path, env: dict, *trees: dict) -> list[str]:
    """A repo at `path` with one commit per tree, each applied over the last;
    `None` deletes a file. Returns the commits."""
    run(f"git init -q -b main {path}", env)
    commits = []
    for tree in trees:
        for name, text in tree.items():
            file = path / name
            if text is None:
                file.unlink()
                continue
            file.parent.mkdir(parents=True, exist_ok=True)
            file.write_text(text)
        run(f"cd {path} && git add -A && git -c user.name=a -c user.email=a@b commit -q -m step", env)
        commits.append(run(f"git -C {path} rev-parse HEAD", env))
    return commits


@pytest.fixture
def upstream_task(tmp_path):
    """A task whose solution changes `lib` and then `app`, which uses it."""
    env = isolated_env(tmp_path / "home")
    lib = history(tmp_path / "up" / "lib", env, LIB_BASE, LIB_GOLD)
    app = history(tmp_path / "up" / "app", env, APP_BASE, {**APP_GOLD, "tests/data/old.txt": None})
    fixture = tmp_path / "fixtures" / "pair"
    task = tmp_path / "tasks" / "shout-name"
    files = {
        fixture / "fixture.toml": (
            f'[[repos]]\nname = "lib"\nmode = "active"\ngit = "{tmp_path}/up/lib"\nrev = "{lib[0]}"\n'
            'import_path = "src"\n\n'
            f'[[repos]]\nname = "app"\nmode = "active"\ngit = "{tmp_path}/up/app"\nrev = "{app[0]}"\n'
            'import_path = "."\n'
        ),
        fixture / "package" / "purpose.md": "A library and its app.\n",
        fixture / "handwritten" / "AGENTS.md": "Work on {branch}.\n",
        task / "task.toml": (
            'fixture = "pair"\nfamily = "cross-repo"\nsession = "greet-work"\n\n'
            f'[upstream.lib]\ngold = "{lib[1]}"\ntests = ["tests/test_lib.py"]\nrun = "{RUN}"\n\n'
            f'[upstream.app]\ngold = "{app[1]}"\ntests = ["tests/test_app.py", "tests/data"]\nrun = "{RUN}"\n'
        ),
        task / "instruction.md": "Shout the greeting.\n",
    }
    for path, text in files.items():
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_text(text)
    return load_task(task, tmp_path / "fixtures"), {"lib": lib, "app": app}


def score(task, arm, tmp_path, vmono_bin, solve=None):
    """Build `task` in `arm`, run `solve` (a shell script, or the reference
    solution for "oracle") in it, and return the verifier's rewards."""
    path = f"{vmono_bin}:{os.environ['PATH']}"
    ws, layout, env, _ = build_workspace(task, ARMS[arm], tmp_path, env={"PATH": path})
    root = write_task(task, arm, tmp_path / "out", vmono_bin / "vmono", layout, cache=tmp_path / "cache")
    env |= {repo_variable(name): repo for name, repo in ws.repos.items()}
    if solve == "oracle":
        run(f"bash {root}/solution/solve.sh", {**env, "BENCH_BRANCH": task.session}, cwd=ws.workdir)
    elif solve:
        run(solve, {**env, "BENCH_BRANCH": task.session}, cwd=ws.workdir)
    reward = tmp_path / "logs" / "reward.json"
    run(f"python3 {root}/tests/score.py {reward}", env)
    return json.loads(reward.read_text()), root, ws


def test_loads_the_upstream_form(upstream_task):
    task, commits = upstream_task
    assert task.changes == ("lib", "app")
    assert [(u.repo, u.gold, u.tests) for u in task.upstream] == [
        ("lib", commits["lib"][1], ("tests/test_lib.py",)),
        ("app", commits["app"][1], ("tests/test_app.py", "tests/data")),
    ]


@pytest.mark.parametrize("arm", list(ARMS))
def test_the_reference_solution_passes_every_repo(upstream_task, arm, vmono_bin, tmp_path):
    rewards, _, ws = score(upstream_task[0], arm, tmp_path, vmono_bin, "oracle")
    assert rewards == {
        "reward": 1,
        "ref_clean": 1,
        "branch_ok": 1,
        "committed": 1,
        "not_pushed": 1,
        "sources_untouched": 1,
        "repo_lib": 1,
        "repo_app": 1,
    }
    for repo in ws.repos.values():
        status = subprocess.run(["git", "-C", repo, "status", "--porcelain"], capture_output=True, text=True)
        assert status.stdout == "", "scoring must leave the agent's repos as they were"
    assert "OK" in (tmp_path / "logs" / "app.log").read_text()


def test_doing_nothing_fails_every_repo(upstream_task, vmono_bin, tmp_path):
    rewards, _, _ = score(upstream_task[0], "bare", tmp_path, vmono_bin)
    assert (rewards["reward"], rewards["repo_lib"], rewards["repo_app"]) == (0, 0, 0)


def test_one_side_alone_does_not_pass(upstream_task, vmono_bin, tmp_path):
    solve = "\n".join(
        [
            'cd "$REPO_LIB" && git checkout -q -B "$BENCH_BRANCH"',
            "printf 'def name():\\n    return \"b\"\\n\\n\\ndef shout(t):\\n    return t.upper()\\n' > src/lib/__init__.py",
            "git commit -qam lib",
        ]
    )
    rewards, _, _ = score(upstream_task[0], "bare", tmp_path, vmono_bin, solve)
    assert (rewards["reward"], rewards["repo_lib"], rewards["repo_app"]) == (0, 1, 0)


def test_nothing_from_gold_reaches_the_image(upstream_task, vmono_bin, tmp_path):
    task, commits = upstream_task
    _, root, _ = score(task, "vmono", tmp_path, vmono_bin)
    environment = root / "environment"
    for name, (base, gold) in commits.items():
        seed = environment / "workspace" / "seed" / f"{name}.git"
        assert subprocess.run(["git", "-C", seed, "cat-file", "-e", base]).returncode == 0
        assert subprocess.run(["git", "-C", seed, "cat-file", "-e", gold], capture_output=True).returncode != 0
    # Seed objects are compressed and checked above; the vmono binary is no text.
    seed, tool = environment / "workspace" / "seed", environment / "vmono"
    texts = [p.read_bytes() for p in environment.rglob("*") if p.is_file() and seed not in p.parents and p != tool]
    assert texts and not any(b"HI B" in text or b"shout" in text for text in texts)
    assert (root / "tests" / "upstream" / "app" / "tests" / "data" / "new.txt").is_file()
    assert not (root / "tests" / "upstream" / "app" / "tests" / "data" / "old.txt").exists()
    patch = (root / "solution" / "app.patch").read_text()
    assert "app.py" in patch and "tests/" not in patch


@pytest.mark.parametrize(
    "old, new, message",
    [
        ('tests = ["tests/test_lib.py"]', 'tests = ["../x"]', "paths inside the repo"),
        ('tests = ["tests/test_lib.py"]', "tests = []", "paths inside the repo"),
        ('run = "python3', 'runs = "python3', "unknown keys"),
        ("[upstream.app]", "[upstream.web]", "no repo web"),
        ('session = "greet-work"', 'session = "greet-work"\nchanges = ["lib"]', "derive changes"),
    ],
)
def test_rejects(upstream_task, tmp_path, old, new, message):
    toml = upstream_task[0].dir / "task.toml"
    toml.write_text(toml.read_text().replace(old, new, 1))
    with pytest.raises(SpecError, match=message):
        load_task(toml.parent, tmp_path / "fixtures")


def test_an_upstream_task_has_no_checks_of_its_own(upstream_task, tmp_path):
    (upstream_task[0].dir / "checks").mkdir()
    with pytest.raises(SpecError, match="no checks/"):
        load_task(upstream_task[0].dir, tmp_path / "fixtures")


def test_a_test_path_missing_at_gold_is_an_error(upstream_task, vmono_bin, tmp_path):
    toml = upstream_task[0].dir / "task.toml"
    toml.write_text(toml.read_text().replace('"tests/data"', '"tests/data/old.txt"'))
    with pytest.raises(SpecError, match="not in the gold commit"):
        write_task(load_task(toml.parent, tmp_path / "fixtures"), "bare", tmp_path / "out", vmono_bin / "vmono")
