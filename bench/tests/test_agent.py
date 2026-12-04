import json
import subprocess
import sys

from vmonobench.agent import TRUST, TrustedClaudeCode


def test_trust_marks_the_working_directory(tmp_path):
    work = tmp_path / "work"
    work.mkdir()
    config = tmp_path / "logs" / "sessions"
    subprocess.run([sys.executable, "-c", TRUST, str(config)], cwd=work, check=True)
    data = json.loads((config / ".claude.json").read_text())
    assert data["projects"][str(work.resolve())] == {"hasTrustDialogAccepted": True}


def test_the_agent_can_be_constructed(tmp_path):
    agent = TrustedClaudeCode(logs_dir=tmp_path, model_name="anthropic/claude-sonnet-5-5")
    assert agent.environment_logs_dir.as_posix()
