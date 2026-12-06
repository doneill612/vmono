import importlib

import yaml
from harbor.models.job.config import JobConfig

from vmonobench.arms import ARMS
from vmonobench.build import BENCH


def test_the_pilot_covers_every_arm_with_the_trusted_agent():
    config = JobConfig.model_validate(yaml.safe_load((BENCH / "jobs" / "pilot.yaml").read_text()))
    assert [d.path.as_posix() for d in config.datasets] == [f"bench/build/tasks/{arm}" for arm in ARMS]
    assert config.n_samples >= 5, "the analysis rules ask for at least 5 samples"
    [agent] = config.agents
    module, name = agent.import_path.split(":")
    assert getattr(importlib.import_module(module), name)
    assert agent.model_name


def test_the_smoke_job_runs_one_task_once_in_every_arm():
    smoke = JobConfig.model_validate(yaml.safe_load((BENCH / "jobs" / "smoke.yaml").read_text()))
    pilot = JobConfig.model_validate(yaml.safe_load((BENCH / "jobs" / "pilot.yaml").read_text()))
    paths = [t.path for t in smoke.tasks]
    assert [p.parent.name for p in paths] == list(ARMS)
    [task] = {p.name for p in paths}
    assert (BENCH / "tasks" / task).is_dir()
    assert smoke.n_samples == 1
    assert smoke.agents == pilot.agents
