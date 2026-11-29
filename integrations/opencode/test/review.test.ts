import assert from "node:assert/strict"
import { test } from "node:test"
import type { MemberPush, PushDone, PushResult, PushReview } from "../model.ts"
import { pushLines, resultSummary, reviewSummary, showReview, type PushFlow } from "../review.ts"

const member = (name: string, fields: Partial<MemberPush>): MemberPush => ({
  name,
  branch: "fix",
  status: "ready",
  commits: 2,
  remote: "origin",
  dest: "fix",
  ...fields,
})
const result: PushResult = {
  package: "pay",
  session: "fix",
  members: [
    member("api", { new: true, sets_upstream: true, notes: ["1 modified file is not committed"] }),
    member("web", { status: "blocked", reason: "fix has diverged" }),
    member("docs", { status: "nothing" }),
    member("cli", { status: "merged", reason: "already merged into origin/main" }),
  ],
}

test("shows every member's destination, commits, warnings and blockers", () => {
  assert.deepEqual(
    pushLines(result).map((line) => `${line.tone}|${line.text}`),
    [
      "base|api",
      "base|  would push 2 commits of fix to origin/fix, creating the branch, and track it",
      "warning|  warning: 1 modified file is not committed",
      "base|web",
      "error|  blocked: fix has diverged",
      "base|docs",
      "muted|  nothing to push",
      "base|cli",
      "success|  already merged into origin/main",
    ],
  )
})

test("says how many branches would be pushed and what is left out", () => {
  const [count, caveat] = reviewSummary(result)
  assert.equal(count.text, "1 branch ready to push.")
  assert.match(caveat.text, /Uncommitted work is not included/)
  assert.equal(reviewSummary({ ...result, members: [] })[0].text, "Nothing can be pushed.")
})

test("sums up a push, passing on what vmono added", () => {
  const done = (statuses: MemberPush["status"][], message?: string): PushDone => ({
    result: { ...result, members: statuses.map((status, i) => member(`m${i}`, { status })) },
    exitCode: 0,
    message,
  })
  assert.deepEqual(resultSummary(done(["pushed", "pushed"])), [{ text: "2 branches pushed.", tone: "success" }])
  assert.deepEqual(resultSummary(done(["pushed", "failed", "blocked"], "refused")), [
    { text: "1 branch pushed, 1 failed, 1 blocked.", tone: "warning" },
    { text: "refused", tone: "error" },
  ])
})

const review: PushReview = { review: result, reviewedAt: 0, token: "t1" }
const done: PushDone = { result, exitCode: 0 }

/** The flow with scripted answers. `confirm` lets the pending steps settle. */
async function flow(overrides: Partial<PushFlow> = {}) {
  const log: string[] = []
  const offers: ((() => void) | undefined)[] = []
  const full: PushFlow = {
    toast: { show: (t) => void log.push(`${t.variant}: ${t.message}`) },
    confirm: async ({ title, message }) => {
      log.push(`${title} ${message}`)
      return true
    },
    busy: () => false,
    fetch: async () => review,
    push: async (token) => {
      log.push(`push ${token}`)
      return done
    },
    show: (_review, onPush) => void offers.push(onPush),
    showResult: () => void log.push("results"),
    ...overrides,
  }
  await showReview(full)
  const press = async () => {
    offers.at(-1)!()
    await new Promise(setImmediate)
  }
  return { log, offers, press }
}
const pushes = (log: string[]) => log.filter((line) => line.startsWith("push "))

test("pushes only after the review and a confirmation that names the branches", async () => {
  const { log, press } = await flow()
  assert.deepEqual(pushes(log), [], "showing a review pushes nothing")
  await press()
  assert.deepEqual(log.slice(1), [
    "Push 1 branch? api: fix to origin/fix\n\nUncommitted work is not included.",
    "info: Pushing…",
    "push t1",
    "results",
  ])
})

test("offers no push for a review without a token", async () => {
  const { offers } = await flow({ fetch: async () => ({ review: result, reviewedAt: 0 }) })
  assert.deepEqual(offers, [undefined])
})

for (const answer of [false, undefined]) {
  test(`pushes nothing when the confirmation answers ${answer}`, async () => {
    const { log, press } = await flow({ confirm: async () => answer })
    await press()
    assert.deepEqual(pushes(log), [])
  })
}

test("waits for the agent, whether it is working before or after the confirmation", async () => {
  for (const running of [[true], [false, true]]) {
    const { log, press } = await flow({ busy: () => running.shift() ?? false })
    await press()
    assert.deepEqual(pushes(log), [])
    assert.match(log.at(-1)!, /^warning: The agent is working/)
  }
})

test("shows a changed plan to be confirmed again", async () => {
  const tokens: string[] = []
  const { offers, press } = await flow({
    push: async (token) => {
      tokens.push(token)
      if (token === "t1") throw { type: "plan_changed", message: "changed", data: { ...review, token: "t2" } }
      return done
    },
  })
  await press()
  assert.equal(offers.length, 2)
  assert.deepEqual(tokens, ["t1"], "the new review is not pushed by itself")
  await press()
  assert.deepEqual(tokens, ["t1", "t2"])
})

test("reviews again when the review expired", async () => {
  const { offers, press } = await flow({ push: () => Promise.reject({ type: "expired_token", message: "old" }) })
  await press()
  assert.equal(offers.length, 2)
})

test("says why a review or a push failed", async () => {
  const failed = await flow({ fetch: () => Promise.reject({ type: "command_failed", message: "refused" }) })
  assert.equal(failed.log.at(-1), "error: refused")
  assert.equal(failed.offers.length, 0)

  const push = await flow({ push: () => Promise.reject({ type: "command_failed", message: "timed out" }) })
  await push.press()
  assert.equal(push.log.at(-1), "error: timed out")
})
