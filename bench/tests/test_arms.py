import os
from pathlib import Path

from helpers import build_workspace, run
from vmonobench.arms import bare, handwritten, vmono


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
