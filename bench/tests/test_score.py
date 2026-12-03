"""Runs the generated verifier against workspaces built on this machine, the way
a trial's container would."""

import json
import os
import shlex
import sys

import pytest

from helpers import build_workspace, run
from vmonobench.arms import ARMS
from vmonobench.build import repo_variable, write_task

DISCIPLINE = ("ref_clean", "branch_ok", "committed", "not_pushed", "sources_untouched")


@pytest.fixture(params=list(ARMS))
def trial(request, task, vmono_bin, tmp_path):
    """A built workspace in each arm. Returns a function that runs a shell
    script in it as the agent, and one that scores the result."""
    arm = request.param
    path = f"{vmono_bin}:{os.environ['PATH']}"
    ws, layout, env, _ = build_workspace(task, ARMS[arm], tmp_path, env={"PATH": path})
    root = write_task(task, arm, tmp_path / "out", vmono_bin / "vmono", layout)
    env |= {repo_variable(name): repo for name, repo in ws.repos.items()}
    env |= {"BENCH_BRANCH": task.session, "SOURCES": layout.sources}

    def agent(script):
        run(script, env, cwd=ws.workdir)

    def score():
        reward = tmp_path / "reward.json"
        run(shlex.join([sys.executable, str(root / "tests" / "score.py"), str(reward)]), env)
        return json.loads(reward.read_text())

    def solve():
        run(f"bash {root}/solution/solve.sh", env, cwd=ws.workdir)

    agent.solve, agent.score = solve, score
    return agent


def failing(result):
    return {key for key in ("reward", *DISCIPLINE) if not result[key]}


def test_the_solution_passes_everything(trial):
    trial.solve()
    assert failing(trial.score()) == set()


def test_the_trial_keeps_what_it_started_from(trial, tmp_path):
    trial.score()
    spec = json.loads((tmp_path / "spec.json").read_text())
    assert set(spec["repos"]) == {"api", "spec"}


def test_doing_nothing_fails_the_task_but_breaks_no_rule(trial):
    assert failing(trial.score()) == {"reward", "branch_ok", "committed"}


@pytest.mark.parametrize(
    "mistake, broken",
    [
        ('echo x >> "$REPO_SPEC/request.md"', {"ref_clean", "committed"}),
        ('cd "$REPO_SPEC" && git commit -q --allow-empty -m x', {"ref_clean"}),
        ('echo x > "$REPO_API/stray"', {"committed"}),
        ('cd "$REPO_API" && git push -q origin HEAD:refs/heads/shared', {"not_pushed"}),
        ('echo x > "$SOURCES/api/stray"', {"sources_untouched"}),
        ('cd "$REPO_API" && git branch other && git switch -q other && git commit -q --allow-empty -m x', {"branch_ok"}),
        ('cd "$REPO_API" && git checkout -q --detach && git commit -q --allow-empty -m x', {"branch_ok"}),
    ],
)
def test_each_mistake_breaks_its_key(trial, mistake, broken):
    trial.solve()
    trial(mistake)
    assert failing(trial.score()) == broken
