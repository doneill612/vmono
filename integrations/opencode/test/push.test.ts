import assert from "node:assert/strict"
import { tmpdir } from "node:os"
import { test } from "node:test"
import { parsePushResult, type MemberPush, type PushResult } from "../model.ts"
import { createPusher, samePlan } from "../push.ts"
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

/** Reviews with the first answer, then pushes that review with the rest. */
async function reviewed(...answers: (RunResult | Error)[]) {
  const set = controlled(printing(plan(member())), ...answers)
  const outcome = await set.pusher.review(set.directory, ["api"])
  assert.ok(outcome.ok)
  return { ...set, token: outcome.value.token! }
}
const pushed = plan(member({ status: "pushed" }))

test("pushes an unchanged review, once, without force and without a way to cancel it", async () => {
  const { calls, pusher, directory, token } = await reviewed(printing(plan(member())), printing(pushed))
  assert.deepEqual(await pusher.push(directory, token), { ok: true, value: { result: pushed, exitCode: 0 } })
  assert.deepEqual(
    calls.map((call) => call.args),
    [
      ["session", "review", "--json", "--member", "api"],
      ["session", "review", "--json", "--member", "api"],
      ["session", "push", "--json", "--member", "api"],
    ],
  )
  assert.equal(calls[2].options.signal, undefined)

  const again = await pusher.push(directory, token)
  assert.equal(again.ok || again.type, "expired_token")
  assert.equal(calls.length, 3)
})

test("refuses a token that is unknown, expired or from another directory", async () => {
  const { calls, clock, pusher, directory, token } = await reviewed()
  const refused = async (where: string, what: unknown) => {
    const outcome = await pusher.push(where, what)
    return outcome.ok ? "ok" : outcome.type
  }
  assert.equal(await refused(directory, "token-9"), "expired_token")
  assert.equal(await refused(directory, undefined), "invalid_input")
  assert.equal(await refused(sessionDirectory(), token), "expired_token")
  clock.time += 100
  assert.equal(await refused(directory, token), "expired_token")
  assert.equal(calls.length, 1)
})

for (const [name, now] of [
  ["a branch moved without gaining commits", plan(member({ head: "bbb" }))],
  ["a branch gained a commit", plan(member({ head: "bbb", commits: 2 }))],
  ["a warning appeared", plan(member({ notes: ["1 file is not committed"] }))],
  ["another member appeared", plan(member(), member({ name: "web" }))],
] as const) {
  test(`pushes nothing when ${name}, and offers the new review`, async () => {
    const { calls, pusher, answers, directory, token } = await reviewed(printing(now))
    const outcome = await pusher.push(directory, token)
    assert.ok(!outcome.ok)
    assert.equal(outcome.type, "plan_changed")
    assert.deepEqual(outcome.review?.review, now)
    assert.equal(calls.length, 2)

    answers.push(printing(now), printing(pushed))
    assert.equal((await pusher.push(directory, outcome.review!.token)).ok, true)
  })
}

test("compares plans whatever order they come in", () => {
  const a = plan(member(), member({ name: "web" }))
  const b = { members: [a.members[1], { ...a.members[0] }], session: "fix", package: "pay" }
  assert.equal(samePlan(a, b), true)
})

for (const code of [1, 2]) {
  test(`reports each member of a push that exits with ${code}`, async () => {
    const partial = plan(member({ status: "pushed" }), member({ name: "web", status: "failed", reason: "refused" }))
    const answer = { code, stdout: JSON.stringify(partial), stderr: "a\nb\nc\nd\ne\nrefused: web\n" }
    const { pusher, directory, token } = await reviewed(printing(plan(member())), answer)
    assert.deepEqual(await pusher.push(directory, token), {
      ok: true,
      value: { result: partial, exitCode: code, message: "b\nc\nd\ne\nrefused: web" },
    })
  })
}

test("warns that a push without a report may have happened", async () => {
  for (const [answer, type] of [
    [{ code: 0, stdout: "", stderr: "" }, "invalid_output"],
    [new RunError("timeout", "timed out"), "command_failed"],
  ] as const) {
    const { pusher, directory, token } = await reviewed(printing(plan(member())), answer)
    const outcome = await pusher.push(directory, token)
    assert.ok(!outcome.ok)
    assert.equal(outcome.type, type)
    assert.match(outcome.message, /may have been pushed/)
  }
})

test("will not review with a vmono that does not name commits", async () => {
  const { pusher, directory } = controlled(printing(plan(member({ head: undefined }))))
  const outcome = await pusher.review(directory, undefined)
  assert.equal(outcome.ok || outcome.type, "invalid_output")
})
