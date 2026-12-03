from pathlib import Path

import pytest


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
