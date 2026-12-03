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
