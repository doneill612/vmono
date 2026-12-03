"""Every task shipped with the benchmark, solved and left alone, on this
machine. `just bench-validate` does the same in containers, for every arm."""

import json
import os

import pytest

from helpers import build_workspace, run
from vmonobench.arms import ARMS
from vmonobench.build import BENCH, repo_variable, write_task
from vmonobench.tasks import load_tasks
from vmonobench.validate import EXPECTED

TASKS = load_tasks(BENCH / "tasks", BENCH / "fixtures") if (BENCH / "tasks").is_dir() else []


@pytest.mark.parametrize("agent", list(EXPECTED))
@pytest.mark.parametrize("task", TASKS, ids=lambda t: t.id)
def test_task_can_be_solved_and_not_idled_through(task, agent, vmono_bin, tmp_path):
    path = f"{vmono_bin}:{os.environ['PATH']}"
    ws, layout, env, _ = build_workspace(task, ARMS["vmono"], tmp_path, env={"PATH": path})
    root = write_task(task, "vmono", tmp_path / "out", vmono_bin / "vmono", layout)
    env |= {repo_variable(name): repo for name, repo in ws.repos.items()}
    if agent == "oracle":
        run(f"bash {root}/solution/solve.sh", {**env, "BENCH_BRANCH": task.session}, cwd=ws.workdir)

    reward = tmp_path / "reward.json"
    run(f"python3 {root}/tests/score.py {reward}", env)

    assert json.loads(reward.read_text()) == EXPECTED[agent]
