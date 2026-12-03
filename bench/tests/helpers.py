"""Builds fixture workspaces on this machine, standing in for an image build."""

import os
import subprocess
from pathlib import Path

from vmonobench.fixtures import Fixture
from vmonobench.image import Layout
from vmonobench.repos import materialize


def isolated_env(home: Path, **extra: str) -> dict[str, str]:
    """An environment with its own HOME and nothing from this shell but PATH,
    so that no git or vmono state of this machine is read or written."""
    home.mkdir(parents=True, exist_ok=True)
    return {"PATH": os.environ["PATH"], "HOME": str(home), "XDG_CONFIG_HOME": str(home / ".config"), **extra}


def run(script: str, env: dict[str, str], cwd: Path | None = None) -> str:
    done = subprocess.run(["bash", "-c", script], env=env, cwd=cwd, capture_output=True, text=True)
    assert done.returncode == 0, done.stderr
    return done.stdout.strip()


def layout_for(tmp_path: Path) -> Layout:
    return Layout(root=str(tmp_path / "image"), context=str(tmp_path / "context"))


def seed(fixture: Fixture, layout: Layout) -> dict[str, str]:
    """Write the bare seed repos into the layout's context, returning their commits."""
    seed_dir = Path(layout.context) / "seed"
    seed_dir.mkdir(parents=True)
    return {r.name: materialize(r, seed_dir / f"{r.name}.git") for r in fixture.repos}
