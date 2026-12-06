import os

import pytest
from pathlib import Path

from helpers import build_workspace, isolated_env, run
from vmonobench.arms import ARMS, bare, handwritten, vmono
from vmonobench.tasks import load_task


def test_bare_clones_every_repo_and_adds_nothing(task, tmp_path):
    ws, layout, env, commits = build_workspace(task, bare, tmp_path)
    assert ws.workdir == layout.work
    assert sorted(p.name for p in Path(ws.workdir).iterdir()) == ["api", "spec"]
    for name, path in ws.repos.items():
        assert run(f"git -C {path} rev-parse HEAD", env) == commits[name]
        assert run(f"git -C {path} remote get-url origin", env) == f"{layout.remotes}/{name}.git"


def test_handwritten_is_bare_plus_the_context_file(task, tmp_path):
    ws, layout, env, _ = build_workspace(task, handwritten, tmp_path)
    assert ws.repos == bare(task, layout).repos
    assert (Path(ws.workdir) / "AGENTS.md").read_text() == "Work on branch request-work. spec is read-only.\n"
    assert (Path(ws.workdir) / "CLAUDE.md").read_text() == "@AGENTS.md\n"


def test_vmono_builds_a_session_with_the_package_text(task, vmono_bin, tmp_path):
    path = f"{vmono_bin}:{os.environ['PATH']}"
    ws, layout, env, commits = build_workspace(task, vmono, tmp_path, env={"PATH": path})

    root = Path(ws.workdir)
    assert ws.repos == {"api": str(root / "api"), "spec": str(root / "_ref" / "spec")}
    assert run(f"git -C {ws.repos['api']} branch --show-current", env) == "request-work"
    assert run(f"git -C {ws.repos['api']} rev-parse HEAD", env) == commits["api"]
    assert run(f"git -C {ws.repos['spec']} rev-parse HEAD", env) == commits["spec"]
    agents = (root / "AGENTS.md").read_text()
    for text in (task.fixture.purpose, task.fixture.context, "The service.", "Field definitions.", *task.fixture.notes):
        assert text.strip() in agents
    assert ws.env["VMONO_ROOT"] == ws.workdir


def test_a_session_builds_from_repos_fetched_without_history(task_dir, vmono_bin, tmp_path):
    """Real fixtures arrive as one commit with no parents; vmono must make its
    worktrees from them all the same."""
    home = isolated_env(tmp_path / "home")
    upstream = tmp_path / "upstream"
    commit = "git -c user.name=a -c user.email=a@example.com commit -q -m"
    run(
        f"git init -q -b main {upstream} && cd {upstream} && printf 'def handle():\\n    return 1\\n' > api.py"
        f" && git add -A && {commit} one && echo '# two' >> api.py && {commit} two -a",
        home,
    )
    pinned = run(f"git -C {upstream} rev-parse HEAD", home)
    toml = task_dir.parent.parent / "fixtures" / "shop" / "fixture.toml"
    toml.write_text(toml.read_text().replace('path = "repos/api"', f'git = "{upstream}"\nrev = "{pinned}"'))
    task = load_task(task_dir, task_dir.parent.parent / "fixtures")

    path = f"{vmono_bin}:{os.environ['PATH']}"
    ws, layout, env, commits = build_workspace(task, vmono, tmp_path, env={"PATH": path})
    api = ws.repos["api"]
    assert commits["api"] == pinned
    assert run(f"git -C {api} branch --show-current", env) == "request-work"
    assert run(f"git -C {api} rev-list --count HEAD", env) == "1"
    assert run(f"git -C {layout.sources}/api rev-list --count HEAD", env) == "1"


@pytest.mark.parametrize("arm", list(ARMS))
def test_repos_with_an_import_path_are_importable_and_left_clean(task_dir, arm, vmono_bin, tmp_path):
    toml = task_dir.parent.parent / "fixtures" / "shop" / "fixture.toml"
    toml.write_text(toml.read_text().replace('path = "repos/api"', 'path = "repos/api"\nimport_path = "."'))
    task = load_task(task_dir, task_dir.parent.parent / "fixtures")

    path = f"{vmono_bin}:{os.environ['PATH']}"
    ws, layout, env, _ = build_workspace(task, ARMS[arm], tmp_path, env={"PATH": path})
    probe = f"import site; site.addsitedir({layout.site!r}); import api; print(api.__file__)"
    assert run(f"python3 -B -c {probe!r}", env, cwd=tmp_path) == f"{ws.repos['api']}/api.py"
    assert run(f"git -C {ws.repos['api']} status --porcelain --untracked-files=all", env) == ""
