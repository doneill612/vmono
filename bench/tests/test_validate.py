import json

import pytest

from vmonobench.results import load_trials
from vmonobench.validate import EXPECTED, expected, problems


def write(job, name, rewards=None, error=None):
    trial = job / name.rsplit("/", 1)[-1]
    trial.mkdir(parents=True)
    result = {
        "task_name": name,
        "verifier_result": {"rewards": rewards} if rewards else None,
        "exception_info": {"exception_type": error} if error else None,
    }
    (trial / "result.json").write_text(json.dumps(result))


def test_trials_are_named_by_task_and_arm(tmp_path):
    write(tmp_path, "vmono-bench/add-timeout--vmono", {"reward": 1})
    write(tmp_path, "someone-else/task", {"reward": 1})
    (tmp_path / "result.json").write_text("{}")
    [trial] = load_trials(tmp_path)
    assert (trial.task, trial.arm, trial.rewards) == ("add-timeout", "vmono", {"reward": 1})


@pytest.mark.parametrize(
    "extra, log_status, error",
    [
        ({"reward_valid": False, "exception_info": {"exception_type": "ApiRateLimitError"}}, None, "ApiRateLimitError"),
        # A limit worded in a way Harbor does not recognize is only in the agent's own log.
        ({"reward_valid": True, "exception_info": {"exception_type": "NonZeroAgentExitCodeError"}}, 429,
         "NonZeroAgentExitCodeError"),
        ({}, 529, "API error 529"),
    ],
)
def test_a_trial_the_provider_cut_off_has_no_verdict(tmp_path, extra, log_status, error):
    write(tmp_path, "vmono-bench/a--bare", {"reward": 0})
    trial = tmp_path / "a--bare"
    result = json.loads((trial / "result.json").read_text()) | extra
    (trial / "result.json").write_text(json.dumps(result))
    if log_status:
        (trial / "agent").mkdir()
        event = {"type": "result", "is_error": True, "api_error_status": log_status}
        (trial / "agent" / "claude-code.txt").write_text("warning\n" + json.dumps(event) + "\n")
    [loaded] = load_trials(tmp_path)
    assert (loaded.rewards, loaded.error) == ({}, error)


def test_an_agent_that_failed_on_its_own_keeps_its_verdict(tmp_path):
    write(tmp_path, "vmono-bench/a--bare", {"reward": 0}, error="AgentTimeoutError")
    trial = tmp_path / "a--bare"
    (trial / "agent").mkdir()
    event = {"type": "result", "is_error": True, "api_error_status": 400}
    (trial / "agent" / "claude-code.txt").write_text(json.dumps(event) + "\n")
    [loaded] = load_trials(tmp_path)
    assert loaded.rewards == {"reward": 0}


def test_expected_results_are_no_problem(tmp_path):
    for agent, rewards in EXPECTED.items():
        write(tmp_path / agent, "vmono-bench/a--bare", rewards)
        assert problems(agent, "bare", {"a": ()}, load_trials(tmp_path / agent)) == []


def test_reports_wrong_missing_and_failed_trials(tmp_path):
    write(tmp_path, "vmono-bench/a--bare", EXPECTED["oracle"])
    write(tmp_path, "vmono-bench/b--bare", error="BuildError")
    found = problems("nop", "bare", {"a": (), "b": (), "c": ()}, load_trials(tmp_path))
    assert "nop bare a: reward is 1, want 0" in found
    assert any(line.startswith("nop bare b: no verdict (BuildError)") for line in found)
    assert "nop bare c: no trial" in found


def test_every_upstream_repo_must_pass_with_oracle_and_fail_with_nop(tmp_path):
    assert expected("oracle", ("lib", "app"))["repo_app"] == 1
    assert expected("nop", ("lib", "app"))["repo_app"] == 0
    write(tmp_path, "vmono-bench/a--bare", {**EXPECTED["nop"], "repo_lib": 0, "repo_app": 1})
    found = problems("nop", "bare", {"a": ("lib", "app")}, load_trials(tmp_path))
    assert found == ["nop bare a: repo_app is 1, want 0"]
