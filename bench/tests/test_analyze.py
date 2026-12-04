import csv
import json

import pytest

from vmonobench.analyze import Record, difference, main, render, report
from vmonobench.validate import KEYS


def records(task, arm, passes):
    return [Record(task, arm, "cross-repo", {"reward": p}, None, None, None) for p in passes]


def passed(r):
    return r.passed


def test_a_difference_is_paired_by_task():
    data = records("a", "vmono", [1] * 5) + records("a", "handwritten", [0] * 5)
    data += records("b", "vmono", [1] * 5) + records("b", "handwritten", [0] * 5)
    data += records("only-one-arm", "vmono", [0] * 5)
    found = difference(data, "vmono", "handwritten", passed)
    assert (found["tasks"], found["difference"], found["low"], found["high"]) == (2, 1.0, 1.0, 1.0)
    assert found["measured"]


def test_noise_is_no_measured_difference():
    data = []
    for task, ours, theirs in (("a", [1, 0, 1, 0, 1], [0, 1, 0, 1, 0]), ("b", [0, 1, 0, 1, 0], [1, 0, 1, 0, 1])):
        data += records(task, "vmono", ours) + records(task, "handwritten", theirs)
    found = difference(data, "vmono", "handwritten", passed)
    assert found["low"] < 0 < found["high"]
    assert not found["measured"]
    assert difference(data, "vmono", "bare", passed) is None


def write_trial(job, task, arm, n, reward, version="v1", repos=None):
    trial = job / f"{task}__{arm}{n}"
    (trial / "verifier").mkdir(parents=True)
    (trial / "agent").mkdir()
    rewards = {**dict.fromkeys(KEYS, 1), "reward": reward, **(repos or {})} if reward is not None else None
    result = {
        "task_name": f"vmono-bench/{task}--{arm}",
        "verifier_result": {"rewards": rewards} if rewards else None,
        "exception_info": None if rewards else {"exception_type": "BuildError"},
        "agent_info": {"version": "2.0.0", "model_info": {"name": "some-model"}},
        "agent_result": {"cost_usd": 0.5, "n_input_tokens": 1000, "n_output_tokens": 10},
        "agent_execution": {"started_at": "2026-01-01T00:00:00Z", "finished_at": "2026-01-01T00:00:30Z"},
    }
    (trial / "result.json").write_text(json.dumps(result))
    spec = {"family": "scope", "fixture": "shop", "versions": {"vmono": version}, "repos": {"api": {"base": "abc"}}}
    (trial / "verifier" / "spec.json").write_text(json.dumps(spec))
    edit = {"function_name": "Edit", "arguments": {"file_path": "/work/api/a.py"}}
    steps = [{"source": "agent", "tool_calls": [], "metrics": {"prompt_tokens": 400, "cost_usd": 0.1}},
             {"source": "agent", "tool_calls": [edit], "metrics": {"prompt_tokens": 600}}]
    (trial / "agent" / "trajectory.json").write_text(json.dumps({"steps": steps}))


@pytest.fixture
def job(tmp_path):
    root = tmp_path / "job"
    for n in range(5):
        write_trial(root, "a", "vmono", n, 1)
        write_trial(root, "a", "handwritten", n, 0)
    write_trial(root, "a", "bare", 0, None)
    return root


def test_reports_arms_cost_and_orientation(job):
    data = report([job])
    assert data["trials"] == 10
    vmono = data["arms"]["vmono"]
    assert (vmono["pass_rate"], vmono["clean_pass_rate"]) == (1.0, 1.0)
    assert (vmono["median"]["seconds"], vmono["median"]["cost_usd"], vmono["median"]["steps"]) == (30.0, 0.5, 2)
    assert (vmono["before_first_edit"]["steps"], vmono["before_first_edit"]["input_tokens"]) == (1, 400)
    assert data["families"] == {"scope": {"handwritten": 0.0, "vmono": 1.0}}
    assert data["tasks"]["a"]["vmono"] == {"trials": 5, "passed": 5}
    assert data["versions"]["model"] == ["some-model"]
    assert data["versions"]["shop/api commit"] == ["abc"]
    assert "no verdict, left out: a in bare (BuildError)" in data["warnings"]
    assert str(job.parent) not in json.dumps(data)


def test_warns_when_trials_ran_different_versions(job):
    write_trial(job, "a", "vmono", 9, 1, version="v2")
    assert "trials differ in vmono: v1, v2" in report([job])["warnings"]


def test_prints_markdown_and_writes_rows(job, tmp_path, capsys):
    main([str(job), "--csv", str(tmp_path / "trials.csv")])
    text = capsys.readouterr().out
    assert "pass rate, `vmono` minus `handwritten`, over 1 tasks: +100 points" in text
    assert "| pass rate | 0% | 100% |" in text
    assert text == render(report([job]))
    rows = list(csv.DictReader((tmp_path / "trials.csv").open()))
    assert len(rows) == 10 and rows[0]["before_edit_input_tokens"] == "400"


def test_exports_the_report_without_anything_about_this_machine(job, tmp_path, capsys):
    for path in job.glob("*/result.json"):
        result = json.loads(path.read_text())
        result |= {"started_at": "2026-01-02T03:04:05Z", "trial_uri": path.parent.as_uri()}
        path.write_text(json.dumps(result))
    out = tmp_path / "run.json"
    main([str(job), "--json", str(out)])
    capsys.readouterr()
    exported = json.loads(out.read_text())
    assert (exported["schema"], exported["date"]) == (1, "2026-01-02")
    assert exported == report([job])
    assert str(tmp_path) not in out.read_text()


def test_a_task_checked_upstream_reports_each_repo(job, tmp_path, capsys):
    for n in range(2):
        write_trial(job, "pair", "vmono", n, 0, repos={"repo_lib": 1, "repo_app": 0})
    write_trial(job, "pair", "handwritten", 0, 1, repos={"repo_lib": 1, "repo_app": 1})
    data = report([job])
    assert data["tasks"]["pair"]["vmono"] == {"trials": 2, "passed": 0, "repos": {"app": 0, "lib": 2}}
    assert "repos" not in data["tasks"]["a"]["vmono"]
    main([str(job), "--csv", str(tmp_path / "trials.csv")])
    text = capsys.readouterr().out
    assert "| pair / app | 1/1 | 0/2 |" in text and "| a / " not in text
    rows = list(csv.DictReader((tmp_path / "trials.csv").open()))
    assert {(r["task"], r["repo_app"]) for r in rows} >= {("pair", "0"), ("a", "")}
