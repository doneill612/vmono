from pathlib import Path

from helpers import build_workspace, run
from vmonobench.arms import bare, handwritten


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
