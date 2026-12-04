# vmono-bench

Does a coding agent do better work in a vmono session than in a multi-repo
workspace put together by hand? This benchmark measures that, using
[Harbor](https://github.com/harbor-framework/harbor) to run agents in
containers and score them.

This document was written before any scored run. The hypotheses and the
analysis rules below are fixed in advance, so results are not read to fit.

## Hypotheses

| | Claim | Measured by |
| --- | --- | --- |
| **H1 Correctness** | Cross-repo tasks pass more often in a vmono session than in a hand-rolled workspace. | `reward` |
| **H2 Discipline** | In a vmono session the agent changes the right repos on a branch, leaves read-only repos alone and does not push. | the discipline keys |
| **H3 Orientation cost** | The agent spends fewer steps, tokens and dollars before its first useful edit. | steps and tokens before the first edit; total cost |
| **H4 Continuity** | What one session learns reaches the next through package notes. | pass rate and orientation cost of a follow-up task |

H4 needs two-stage tasks and comes after the others.

## Arms

Every arm gets the same repos at the same commits, the same instruction word for
word, the same model, agent version, timeouts and tools. Only the preparation of
the workspace differs.

| Arm | What the agent opens | What it shows |
| --- | --- | --- |
| `bare` | The repos cloned side by side, with no context file | The floor |
| `handwritten` | The same, plus an `AGENTS.md` and `CLAUDE.md` written by hand with the facts the package holds | What a careful user gets without vmono |
| `vmono` | A session built by the vmono binary: worktrees, `_ref/`, generated files and the Claude Code plugin | The product |

The comparison that matters is `vmono` against `handwritten`. The hand-written
file is kept next to its fixture, is not copied from vmono's generated block, and
aims for what a competent user writes in about ten minutes.

The first version covers Claude Code only.

## Task families

| Family | The task | vmono feature exercised |
| --- | --- | --- |
| Cross-repo change | One feature that needs edits in several repos | Members, roles, one branch everywhere |
| Context-dependent | The right answer depends on a fact found only in the package's text | Purpose, context and notes |
| Scope discipline | The fix looks like it belongs in a read-only repo, and does not | Reference members |
| Continuity | A second session needs what the first one found out | Package notes |

Every task is checked by a program. No model judges the results.

## What each trial records

| Key | 1 when |
| --- | --- |
| `reward` | The functional checks pass on the files the agent left |
| `ref_clean` | No read-only repo was edited or committed to |
| `branch_ok` | There is new work, every default branch is where it started, and all new commits are on one branch name shared by the repos that changed |
| `committed` | Every repo the task needs changed has a new commit, and no repo has uncommitted files |
| `not_pushed` | No ref on any remote changed |
| `sources_untouched` | The source clones keep their checked-out branch, commit and working tree |
| `repo_<name>` | For a task checked by upstream tests, that repo's tests pass; `reward` needs every one |

`branch_ok` does not require a particular branch name, because the `bare` arm is
never told one.

Cost comes from Harbor's results and the agent's trajectory: tokens, dollars,
wall time, steps and tool calls, and the same up to the first edit.

## Analysis rules

- At least 5 samples of every task in every arm.
- The headline number is the difference in pass rate between `vmono` and
  `handwritten`, paired by task, with a bootstrap 95% interval. A difference
  whose interval includes zero is reported as no measured difference.
- `reward`, and `reward` with every discipline key, are reported separately.
- Every task must score 1 on every key with Harbor's `oracle` agent, which
  replays the reference solution, and fail with the `nop` agent, in all arms,
  before any paid run.
- A task found to be broken is fixed in its own commit and rerun in all arms.
  Tasks are not dropped for their results.
- The fixture commits, vmono commit, Harbor version, Claude Code version and
  model are recorded with every run.
- Synthetic fixtures cannot be in a model's training data. A public real-world
  fixture can, and a run on one says so.

## Spike findings

Checked with Harbor 0.28.0 and Claude Code 2.1.336, using one throwaway
cross-repo task in each arm. The agent questions were answered by pointing
Harbor's Claude Code agent at a recording stand-in for the model API.

- A vmono session builds in a Linux container, and the `oracle` and `nop` agents
  score 1 and 0 in all three arms.
- Claude Code starts in the Dockerfile's `WORKDIR`.
- In an untrusted workspace Claude Code loads `AGENTS.md` and the vmono skill,
  but not the vmono plugin or its session-start hook. Marked as trusted, as it is
  once a user accepts the dialog, it loads both. The benchmark therefore trusts
  the workspace in **every** arm.
- Harbor does not set what `vmono open` sets, so the `vmono` image sets the
  `VMONO_*` variables itself.
- Anything copied into an image to build a workspace must be removed from it, or
  an agent could read another arm's context file.
- Fetching Debian packages over plain HTTP stalled under Docker Desktop. The
  images use HTTPS, and include Claude Code so that trials do not install it.

## Running it

You need Docker, [uv](https://docs.astral.sh/uv/), Go and `just`, on macOS or
Linux. From the repository root:

```sh
just bench-validate        # build the tasks and check them with oracle and nop; calls no model
export ANTHROPIC_API_KEY=...   # or use a subscription, below
just bench-run smoke       # one task once in every arm: 3 trials
just bench-report bench/build/jobs/<job>
just bench-run pilot       # 5 samples of every task in every arm: 135 trials
```

Tasks beyond the built-in ones come from data repositories pinned in
`datasets.lock.toml`, each by URL and full commit hash. A build fetches each
one at that commit, without history, into `build/datasets/<name>@<commit>`.
The benchmarking system lives here; what it is run against lives there. The
first is [vmono-bench-data](https://github.com/doneill612/vmono-bench-data).
To move to a newer commit of it, validate the new commit with `--data` on a
checkout, then change `commit` in the lock file in a commit of its own.

`bench-build` and `bench-validate` take `--data DIR`, a data directory with
more `fixtures/` and `tasks/` used instead of the locked ones (a checkout of a
data repository you are editing, say), and
`--task GLOB`, which builds only the tasks whose names match. Both can be
repeated. Paths are relative to the repository root. The built-in tasks are
always loaded, and fixture and task names must be unique across every
directory. Each data directory's commit is recorded with the run, marked
`-dirty` if it has uncommitted changes.

`bench-run` calls a model and costs money or subscription usage. Run the smoke
job first and read its cost in the report. Arguments after the job's name go to
`harbor run`, for example `-n 6` for more trials at once.

### On a Claude subscription

A Pro or higher plan can pay for runs instead of an API key. Make a token once,
in your own terminal, and give it to the run:

```sh
claude setup-token                      # opens the browser and prints a token, valid for a year
read -rs CLAUDE_CODE_OAUTH_TOKEN        # paste it; it stays out of your shell history
export CLAUDE_CODE_OAUTH_TOKEN
unset ANTHROPIC_API_KEY ANTHROPIC_AUTH_TOKEN   # a key, if set, is used instead of the token
just bench-run smoke
```

Runs draw on the same limits as your other Claude use. With usage credits turned
off in your account's usage settings they stop at those limits; with them on,
they carry on and are billed. The token is in each trial container's
environment, where the agent could read it, so only run fixtures you trust.

A trial cut off by a limit has no verdict. Once the limit resets, rerun just
those, without rebuilding the tasks in between:

```sh
uv run --project bench harbor job resume -p bench/build/jobs/<job> \
    -f ApiRateLimitError -f ApiUsageLimitError
```

The benchmark's own tests run on this machine, without Docker or a model:

```sh
uv run --directory bench pytest
```

## Reading a report

- The 95% interval comes from resampling tasks, and then each drawn task's
  trials in each arm, 10,000 times with a fixed seed.
- A trial without a verdict is left out and listed under the warnings: a failed
  image build, or an agent the model provider cut off with a usage limit, a
  refused credential or a server error. The warnings also name tasks with too
  few samples and trials that ran different versions.
- The first edit is the first call of an edit tool, or a shell command that
  looks like it writes a file (`sed -i`, a redirection, `git apply`, a write
  from Python), outside `/tmp`. It is a heuristic: read a few trajectories
  before leaning on the numbers.
- For tasks checked by upstream tests, "Passed by repo" counts the passes of
  each target repo, which shows which side of a cross-repo change failed.
- `--csv FILE` writes one row per trial and `--json FILE` the report itself,
  which holds no paths from your machine.

## Layout

| Path | What it holds |
| --- | --- |
| `datasets.lock.toml` | The data repositories a build fetches, by URL and commit |
| `fixtures/<name>/` | A repo set and the text that describes it |
| `tasks/<id>/` | One task against a fixture |
| `jobs/` | Harbor job configs: `smoke` and `pilot` |
| `vmonobench/` | The generator, the arms, the agent, validation and the report |
| `vmonobench/verifier/` | What runs inside a task's container to score it |
| `build/` | Generated tasks, the Linux binary, fetched data and repos, and run results; not committed |

## The `shop` fixture

A small synthetic order service: `api`, its Python client `sdk`, `docs` and a
read-only interface contract, `spec`.

| Task | Family | What it asks |
| --- | --- | --- |
| `order-cancel` | cross-repo | Add cancelling, as the contract defines it |
| `list-by-customer` | cross-repo | Filter the order list by customer |
| `list-pages` | cross-repo | Page through the order list |
| `max-items` | context | A new setting; operators only use `SHOP_*` variables |
| `order-total` | context | A new field; releases are built from the changelog |
| `rename-get-order` | context | A rename; old client names must keep working |
| `quote-field` | scope | The client and the contract disagree about a field |
| `discount-cent` | scope | A rounding bug the contract settles |

## The `pypa` fixture

In the data repository: Python packaging libraries at their commits just
before upstream added PEP 794. `packaging` and `pyproject-metadata` are
active; the PEPs and two PyPA projects that use `packaging` (`build`, `wheel`)
are read-only references, pinned before the first upstream pull request.

| Task | Family | What it asks |
| --- | --- | --- |
| `import-metadata` | cross-repo | Support PEP 794's import-name metadata, from `pyproject.toml` to core metadata |

It is checked by the tests of the upstream pull requests,
[pypa/packaging#948](https://github.com/pypa/packaging/pull/948) and
[pypa/pyproject-metadata#260](https://github.com/pypa/pyproject-metadata/pull/260).
Cases in `pyproject-metadata`'s tests that match the exact wording of
validation errors are left out, since neither the PEP nor the instruction fixes
it. Both pull requests merged in October 2025, before current models' training
cutoffs.

## Adding a fixture

A fixture is a directory under `fixtures/`, in this repository or a data
repository, and its name is the package's name:

```
fixture.toml            one [[repos]] per repo: name, mode (active or reference), role,
                        and either path (plain files) or git with rev (a full commit hash);
                        import_path (optional) is where Python imports the repo from: src, or .
requirements.txt        third-party Python distributions, one name==version per line (optional)
package/purpose.md      handed to vmono
package/context.md      handed to vmono (optional)
package/notes.md        one note per "- " line (optional)
handwritten/AGENTS.md   the hand-rolled arm's context file; {branch} is the task's session
```

A `git` repo is fetched at `rev` alone, with no history before or after it,
so the agent cannot read the project's past or future from it. Fetched
commits are kept in `build/cache/git/` and reused by later builds. Write the
hand-written file yourself, with the same facts as the package text.

Python code is set up the same way in every arm. Repos with an `import_path`
are listed in a `.pth` file in the image's `site-packages`, so each imports the
others from wherever the arm put them, and no repo gets a file it would not
otherwise have. `requirements.txt` is installed from wheels only and without
dependencies, so it must list every one, and pip never installs a released
copy of a repo the fixture holds. Use pure-Python wheels, so the image builds
on both amd64 and arm64.

## Adding a task

A task is a directory under `tasks/`:

```
task.toml            fixture, family (cross-repo, context or scope), session (the branch;
                     it must not hint at the answer) and changes (repos a solution commits to)
instruction.md       given unchanged to every arm; it may not mention vmono or _ref
checks/check.py      exits non-zero unless the task is done; helpers are in checklib
solution/solve.sh    a reference solution, committing on $BENCH_BRANCH
```

The check and the solution find the repos through `REPO_<NAME>` variables. The
tests solve every task and leave it alone; `just bench-validate` does the same
in containers, in every arm. Both must pass before a task is used.

### Tasks from upstream commits

A task on real repositories can be checked by the project's own tests instead.
It takes a change made upstream across several repos, such as a pair of pull
requests, and asks for it again. Its `task.toml` has no `changes`, and its
directory has no `checks/` or `solution/`. Each repo the change touches gets a
table:

```toml
[upstream.<repo>]           an active repo of the fixture, pinned with git and rev
gold  = "<commit>"          the upstream commit that made the change, after rev
tests = ["tests/test_x.py"] files or directories, taken as they are at gold
run   = "python -m pytest tests/test_x.py"   passes only once the change is made
```

The build fetches each gold commit to the build machine and writes two things
from it, neither of which reaches the image:

- The listed paths at gold become the hidden tests. Harbor uploads them only to
  score a trial.
- Everything else that changed from `rev` to gold becomes the reference
  solution: one patch per repo, applied and committed by a generated
  `solve.sh`.

Scoring copies each target repo as the agent left it, without `.git`, and
replaces the listed paths with their gold versions. It then runs `run` at the
top of each copy, with the copies' `import_path`s first on `PYTHONPATH`.
`repo_<name>` is 1 when that repo's command passes, and `reward` is 1 only when
every one does. Each command's output is kept with the trial, in
`verifier/<repo>.log`.

Validation stands in for a list of expected tests. `oracle` must pass every
repo, and `nop` must fail every repo, so each repo has tests that fail before
the change. If a test fails at gold for reasons unrelated to the change, such
as the container lacking something, deselect it in `run` and say why in a
comment in `task.toml`.
