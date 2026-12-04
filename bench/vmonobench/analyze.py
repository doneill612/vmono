"""Reports a run: pass rates, discipline, cost and orientation per arm, and the
comparison between arms that the analysis rules in the README ask for."""

import argparse
import csv
import json
import random
import statistics
import sys
from collections.abc import Callable, Iterable
from dataclasses import asdict, dataclass
from datetime import datetime
from pathlib import Path

from vmonobench.arms import ARMS
from vmonobench.results import Trial, load_trials
from vmonobench.trajectory import Effort, effort, orientation
from vmonobench.validate import KEYS

DISCIPLINE = KEYS[1:]
MIN_SAMPLES = 5
HEADLINE = ("vmono", "handwritten")
COMPARISONS = (HEADLINE, ("vmono", "bare"), ("handwritten", "bare"))
RESAMPLES = 10_000


@dataclass(frozen=True)
class Record:
    """One trial with a verdict, reduced to what the report uses. `total` and
    `before_edit` are None without a trajectory; `before_edit` also when the
    agent never edited."""

    task: str
    arm: str
    family: str
    rewards: dict[str, float]
    seconds: float | None
    total: Effort | None
    before_edit: Effort | None

    @property
    def passed(self) -> int:
        return int(self.rewards.get("reward") == 1)

    @property
    def repos(self) -> dict[str, int]:
        """For a task checked by upstream tests, whether each target repo
        passed its own, by repo name."""
        return {key.removeprefix("repo_"): int(v == 1) for key, v in self.rewards.items() if key.startswith("repo_")}

    @property
    def passed_cleanly(self) -> int:
        """Passed, and kept every discipline key."""
        return int(all(self.rewards.get(key) == 1 for key in KEYS))


def record(trial: Trial) -> Record:
    spec = _read_json(trial.dir / "verifier" / "spec.json")
    trajectory = _read_json(trial.dir / "agent" / "trajectory.json")
    result = trial.result
    agent = result.get("agent_result") or {}
    total = None
    if trajectory:
        total = effort(trajectory)
    if total and agent.get("cost_usd") is not None:
        # Harbor's totals come from the agent itself; the steps only estimate them.
        total = Effort(
            total.steps, total.tool_calls, agent.get("n_input_tokens") or 0,
            agent.get("n_output_tokens") or 0, agent["cost_usd"],
        )
    return Record(
        task=trial.task,
        arm=trial.arm,
        family=spec.get("family", "unknown"),
        rewards=trial.rewards,
        seconds=_seconds(result.get("agent_execution")),
        total=total,
        before_edit=orientation(trajectory) if trajectory else None,
    )


def difference(
    records: list[Record], first: str, second: str, value: Callable[[Record], int], seed: int = 0
) -> dict | None:
    """How much higher `value` is on average in arm `first` than in `second`,
    paired by task, with a bootstrap 95% interval.

    Only tasks with trials in both arms count. Each resample draws tasks with
    replacement, and then each drawn task's trials in each arm, so that both the
    choice of tasks and the variation between samples widen the interval.
    Returns None when no task has both arms.
    """
    pairs = []
    for task in sorted({r.task for r in records}):
        a = [value(r) for r in records if (r.task, r.arm) == (task, first)]
        b = [value(r) for r in records if (r.task, r.arm) == (task, second)]
        if a and b:
            pairs.append((a, b))
    if not pairs:
        return None

    mean = statistics.fmean
    point = mean(mean(a) - mean(b) for a, b in pairs)
    rng = random.Random(seed)
    draws = []
    for _ in range(RESAMPLES):
        chosen = rng.choices(pairs, k=len(pairs))
        draws.append(
            sum(sum(rng.choices(a, k=len(a))) / len(a) - sum(rng.choices(b, k=len(b))) / len(b) for a, b in chosen)
            / len(chosen)
        )
    draws.sort()
    low, high = draws[int(0.025 * RESAMPLES)], draws[int(0.975 * RESAMPLES) - 1]
    return {
        "first": first,
        "second": second,
        "tasks": len(pairs),
        "difference": point,
        "low": low,
        "high": high,
        "measured": low > 0 or high < 0,
    }


def summarize_arm(records: list[Record]) -> dict:
    totals = [r.total for r in records if r.total]
    edits = [r.before_edit for r in records if r.before_edit]
    return {
        "trials": len(records),
        "pass_rate": _rate(r.passed for r in records),
        "clean_pass_rate": _rate(r.passed_cleanly for r in records),
        "discipline": {key: _rate(r.rewards.get(key) == 1 for r in records) for key in DISCIPLINE},
        "median": {
            "seconds": _median(r.seconds for r in records),
            **_median_effort(totals),
        },
        "before_first_edit": {"trials": len(edits), **_median_effort(edits)},
    }


def report(jobs: list[Path]) -> dict:
    """Everything known about the trials in `jobs`. It names no paths and
    nothing about the machine, so it can be published: this is what the site's
    results pages are given. `schema` changes when its shape does."""
    trials = [trial for job in jobs for trial in load_trials(job)]
    judged = [t for t in trials if t.rewards]
    records = [record(t) for t in judged]
    arms = [arm for arm in ARMS if any(r.arm == arm for r in records)]
    tasks = sorted({r.task for r in records})

    warnings = [f"no verdict, left out: {t.task} in {t.arm} ({t.error or 'unknown error'})" for t in trials if not t.rewards]
    for task in tasks:
        for arm in ARMS:
            count = sum((r.task, r.arm) == (task, arm) for r in records)
            if count < MIN_SAMPLES:
                warnings.append(f"{task} in {arm} has {count} samples; the analysis rules ask for {MIN_SAMPLES}")

    versions = _versions(judged)
    warnings += [f"trials differ in {name}: {', '.join(seen)}" for name, seen in versions.items() if len(seen) > 1]

    comparisons = []
    for metric, value in (("pass", lambda r: r.passed), ("clean pass", lambda r: r.passed_cleanly)):
        for first, second in COMPARISONS:
            if found := difference(records, first, second, value):
                comparisons.append({"metric": metric, **found})

    return {
        "schema": 1,
        "date": min((t.result["started_at"][:10] for t in judged if t.result.get("started_at")), default=None),
        "trials": len(records),
        "versions": versions,
        "arms": {arm: summarize_arm([r for r in records if r.arm == arm]) for arm in arms},
        "families": {
            family: {arm: _rate(r.passed for r in records if (r.family, r.arm) == (family, arm)) for arm in arms}
            for family in sorted({r.family for r in records})
        },
        "tasks": {task: {arm: _task_arm([r for r in records if (r.task, r.arm) == (task, arm)]) for arm in arms}
                  for task in tasks},
        "comparisons": comparisons,
        "warnings": warnings,
    }


def _task_arm(records: list[Record]) -> dict:
    """Trials and passes of one task in one arm. A task checked by upstream
    tests also counts the passes of each target repo, which shows the side
    that failed."""
    found = {"trials": len(records), "passed": sum(r.passed for r in records)}
    repos = sorted({name for r in records for name in r.repos})
    if repos:
        found["repos"] = {name: sum(r.repos.get(name, 0) for r in records) for name in repos}
    return found


def render(data: dict) -> str:
    """The report as Markdown."""
    arms = list(data["arms"])
    out = [f"# vmono-bench: {data['trials']} trials", ""]
    out += [f"- {name}: {', '.join(seen)}" for name, seen in data["versions"].items()]
    out += ["", "## Headline", ""]
    headline = [c for c in data["comparisons"] if (c["first"], c["second"]) == HEADLINE]
    out += [_sentence(c) for c in headline] or ["No task has trials in both `vmono` and `handwritten`."]

    rows = [("pass rate", lambda a: _percent(a["pass_rate"])), ("clean pass rate", lambda a: _percent(a["clean_pass_rate"]))]
    rows += [(key, lambda a, key=key: _percent(a["discipline"][key])) for key in DISCIPLINE]
    units = (("cost_usd", "cost (USD)", 3), ("input_tokens", "input tokens", 0), ("output_tokens", "output tokens", 0),
             ("steps", "steps", 1), ("tool_calls", "tool calls", 1))
    rows += [("median seconds", lambda a: _number(a["median"]["seconds"], 0))]
    rows += [(f"median {label}", lambda a, k=k, d=d: _number(a["median"][k], d)) for k, label, d in units]
    rows += [("trials that edited", lambda a: str(a["before_first_edit"]["trials"]))]
    rows += [(f"before first edit: {label}", lambda a, k=k, d=d: _number(a["before_first_edit"][k], d))
             for k, label, d in units]
    out += ["", "## Arms", "", *_table(["", *arms], [[name, *(get(data["arms"][a]) for a in arms)] for name, get in rows])]

    out += ["", "## Pass rate by family", ""]
    out += _table(["family", *arms], [[f, *(_percent(v[a]) for a in arms)] for f, v in data["families"].items()])
    out += ["", "## Passed by task", ""]
    out += _table(
        ["task", *arms],
        [[t, *(f"{v[a]['passed']}/{v[a]['trials']}" for a in arms)] for t, v in data["tasks"].items()],
    )
    by_repo = [
        [f"{t} / {repo}", *(f"{v[a].get('repos', {}).get(repo, 0)}/{v[a]['trials']}" for a in arms)]
        for t, v in data["tasks"].items()
        for repo in sorted({repo for a in arms for repo in v[a].get("repos", {})})
    ]
    if by_repo:
        out += ["", "## Passed by repo", "", *_table(["task / repo", *arms], by_repo)]
    others = [c for c in data["comparisons"] if c not in headline]
    if others:
        out += ["", "## Other comparisons", "", *(_sentence(c) for c in others)]
    if data["warnings"]:
        out += ["", "## Warnings", "", *(f"- {w}" for w in data["warnings"])]
    return "\n".join(out) + "\n"


def write_csv(path: Path, jobs: list[Path]) -> None:
    """One row per trial with a verdict."""
    records = [record(t) for job in jobs for t in load_trials(job) if t.rewards]
    effort_fields = list(asdict(Effort()))
    repos = sorted({f"repo_{name}" for r in records for name in r.repos})
    header = ["task", "arm", "family", *KEYS, *repos, "seconds", *effort_fields]
    header += [f"before_edit_{f}" for f in effort_fields]
    with path.open("w", newline="") as file:
        writer = csv.DictWriter(file, header)
        writer.writeheader()
        for r in records:
            row = {"task": r.task, "arm": r.arm, "family": r.family, "seconds": r.seconds}
            row |= {key: r.rewards.get(key) for key in (*KEYS, *repos)}
            row |= asdict(r.total) if r.total else {}
            row |= {f"before_edit_{k}": v for k, v in asdict(r.before_edit).items()} if r.before_edit else {}
            writer.writerow(row)


def main(argv: list[str] | None = None) -> None:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("jobs", nargs="+", type=Path, help="Harbor job directories")
    parser.add_argument("--csv", type=Path, help="also write one row per trial")
    parser.add_argument("--json", type=Path, help="also write the report as JSON, for the site")
    args = parser.parse_args(argv)
    for job in args.jobs:
        if not job.is_dir():
            parser.error(f"{job} is not a job directory")
    data = report(args.jobs)
    if not data["trials"]:
        sys.exit("no trials with a verdict in " + ", ".join(map(str, args.jobs)))
    print(render(data), end="")
    if args.csv:
        write_csv(args.csv, args.jobs)
    if args.json:
        args.json.write_text(json.dumps(data, indent=2) + "\n")


def _versions(trials: list[Trial]) -> dict[str, list[str]]:
    """Every distinct value of each version the trials ran with."""
    seen: dict[str, set[str]] = {}
    for trial in trials:
        spec = _read_json(trial.dir / "verifier" / "spec.json")
        info = trial.result.get("agent_info") or {}
        model = (info.get("model_info") or {}).get("name")
        found = {**spec.get("versions", {}), "agent": info.get("version"), "model": model}
        for repo, details in spec.get("repos", {}).items():
            found[f"{spec.get('fixture', 'fixture')}/{repo} commit"] = details["base"]
        for name, value in found.items():
            if value:
                seen.setdefault(name, set()).add(value)
    return {name: sorted(values) for name, values in sorted(seen.items())}


def _read_json(path: Path) -> dict:
    return json.loads(path.read_text()) if path.is_file() else {}


def _seconds(timing: dict | None) -> float | None:
    if not timing or not timing.get("started_at") or not timing.get("finished_at"):
        return None
    start, end = (datetime.fromisoformat(timing[k]) for k in ("started_at", "finished_at"))
    return (end - start).total_seconds()


def _rate(values: Iterable) -> float | None:
    values = [int(v) for v in values]
    return statistics.fmean(values) if values else None


def _median(values: Iterable) -> float | None:
    values = [v for v in values if v is not None]
    return statistics.median(values) if values else None


def _median_effort(efforts: list[Effort]) -> dict:
    return {name: _median(getattr(e, name) for e in efforts) for name in asdict(Effort())}


def _percent(value: float | None) -> str:
    return "-" if value is None else f"{value:.0%}"


def _number(value: float | None, digits: int) -> str:
    return "-" if value is None else f"{value:,.{digits}f}"


def _sentence(c: dict) -> str:
    verdict = "" if c["measured"] else " **No measured difference.**"
    return (
        f"- {c['metric']} rate, `{c['first']}` minus `{c['second']}`, over {c['tasks']} tasks: "
        f"{c['difference'] * 100:+.0f} points (95% interval {c['low'] * 100:+.0f} to {c['high'] * 100:+.0f}).{verdict}"
    )


def _table(header: list[str], rows: list[list[str]]) -> list[str]:
    lines = [header, ["---"] * len(header), *rows]
    return ["| " + " | ".join(line) + " |" for line in lines]


if __name__ == "__main__":
    main()
