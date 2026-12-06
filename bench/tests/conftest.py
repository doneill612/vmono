import shutil
import subprocess
from pathlib import Path

import pytest

from vmonobench.tasks import load_task


@pytest.fixture
def fixture_dir(tmp_path: Path) -> Path:
    """A small valid fixture, `shop`, with an active and a reference repo."""
    root = tmp_path / "fixtures" / "shop"
    files = {
        "fixture.toml": (
            '[[repos]]\nname = "api"\nmode = "active"\nrole = "The service."\npath = "repos/api"\n\n'
            '[[repos]]\nname = "spec"\nmode = "reference"\nrole = "Field definitions."\npath = "repos/spec"\n'
        ),
        "package/purpose.md": "A small service.\n",
        "package/context.md": "Document every option.\n",
        "package/notes.md": "- Timeouts are milliseconds.\n\n- spec is owned elsewhere.\n",
        "handwritten/AGENTS.md": "Work on branch {branch}. spec is read-only.\n",
        "repos/api/api.py": "def handle():\n    return 1\n",
        "repos/spec/request.md": "path: string\n",
    }
    for name, text in files.items():
        path = root / name
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_text(text)
    return root


@pytest.fixture
def task_dir(tmp_path: Path, fixture_dir: Path) -> Path:
    """A valid task, `add-timeout`, against the `shop` fixture."""
    root = tmp_path / "tasks" / "add-timeout"
    files = {
        "task.toml": 'fixture = "shop"\nfamily = "cross-repo"\nsession = "request-work"\nchanges = ["api"]\n',
        "instruction.md": "Make handle return 2. Commit your work.\n",
        "checks/check.py": (
            "import os, sys\nsys.path.insert(0, os.environ['REPO_API'])\nimport api\nassert api.handle() == 2\n"
        ),
        "solution/solve.sh": (
            "#!/bin/bash\nset -euo pipefail\ncd \"$REPO_API\"\n"
            "printf 'def handle():\\n    return 2\\n' > api.py\n"
            "git checkout -q -B \"$BENCH_BRANCH\"\ngit commit -qam 'return 2'\n"
        ),
    }
    for name, text in files.items():
        path = root / name
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_text(text)
    return root


@pytest.fixture
def task(task_dir: Path):
    return load_task(task_dir, task_dir.parent.parent / "fixtures")


@pytest.fixture(scope="session")
def vmono_bin(tmp_path_factory) -> Path:
    """A directory holding vmono built from this checkout, for this machine."""
    if shutil.which("go") is None:
        pytest.skip("go is not installed")
    out = tmp_path_factory.mktemp("bin")
    repo = Path(__file__).resolve().parents[2]
    subprocess.run(["go", "build", "-o", str(out / "vmono"), "./cmd/vmono"], cwd=repo, check=True)
    return out
