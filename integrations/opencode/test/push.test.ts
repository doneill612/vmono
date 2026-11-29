import assert from "node:assert/strict"
import { tmpdir } from "node:os"
import { test } from "node:test"
import { parsePushResult, type MemberPush, type PushResult } from "../model.ts"
import { createPusher } from "../push.ts"
import { RunError, type Runner, type RunOptions, type RunResult } from "../runner.ts"
import { sessionDirectory } from "./session-directory.ts"

const member = (fields: Partial<MemberPush> = {}): MemberPush => ({
  name: "api",
  branch: "fix",
  head: "aaa",
  remote: "origin",
  dest: "fix",
  status: "ready",
  commits: 1,
  ...fields,
})
const plan = (...members: MemberPush[]): PushResult => ({ package: "pay", session: "fix", members })
const printing = (result: PushResult, code = 0): RunResult => ({ code, stdout: JSON.stringify(result), stderr: "" })

/** A pusher over a vmono that answers with what `answers` holds next. */
function controlled(...answers: (RunResult | Error)[]) {
  const calls: { args: readonly string[]; options: RunOptions }[] = []
  const run: Runner = async (args, options) => {
    calls.push({ args, options })
    const answer = answers.shift()!
    if (answer instanceof Error) throw answer
    return answer
  }
  const clock = { time: 1_000 }
  let tokens = 0
  const pusher = createPusher(run, {
    now: () => clock.time,
    newToken: () => `token-${++tokens}`,
    tokenLifetimeMs: 100,
  })
  return { calls, clock, pusher, answers, directory: sessionDirectory() }
}

test("reviews with each member as its own argument, and issues a token", async () => {
  const { calls, pusher, directory } = controlled(printing(plan(member())))
  const outcome = await pusher.review(directory, ["api", "--force"])
  assert.deepEqual(outcome, { ok: true, value: { review: plan(member()), reviewedAt: 1_000, token: "token-1" } })
  assert.deepEqual(calls[0].args, ["session", "review", "--json", "--member", "api", "--member", "--force"])
  assert.equal(calls[0].options.cwd, directory)
})

test("takes a blocked review, which exits with 2, as a review", async () => {
  const blocked = plan(member({ status: "blocked", reason: "diverged" }))
  const { pusher, directory } = controlled(printing(blocked, 2))
  assert.deepEqual(await pusher.review(directory, undefined), {
    ok: true,
    value: { review: blocked, reviewedAt: 1_000 },
  })
})

test("says why there is no review", async () => {
  const { calls, pusher, directory } = controlled(
    { code: 0, stdout: "help text", stderr: "" },
    { code: 2, stdout: "", stderr: "refused: git is too old\n" },
    new RunError("unavailable", "not found"),
  )
  const types = async (members: unknown, where = directory) => {
    const outcome = await pusher.review(where, members)
    return outcome.ok ? "ok" : `${outcome.type}: ${outcome.message}`
  }
  for (const members of ["api", [1], [""], {}]) assert.match(await types(members), /^invalid_input/)
  assert.match(await types(undefined, tmpdir()), /^not_in_session/)
  assert.equal(calls.length, 0)

  assert.match(await types(undefined), /^invalid_output/)
  assert.equal(await types(undefined), "command_failed: refused: git is too old")
  assert.equal(await types(undefined), "unavailable: not found")
})

test("reads only a push result", () => {
  assert.deepEqual(parsePushResult(JSON.stringify(plan(member()))), plan(member()))
  for (const output of ["", "null", "{}", `{"package":"p","session":"s","members":[{}]}`]) {
    assert.equal(parsePushResult(output), undefined, output)
  }
})
