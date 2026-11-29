import assert from "node:assert/strict"
import { test } from "node:test"
import type { MemberPush, PushResult, PushReview } from "../model.ts"
import { pushLines, reviewSummary, showReview } from "../review.ts"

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

test("shows a review, or says why there is none", async () => {
  const shown: PushReview[] = []
  const toasts: string[] = []
  const toast = { show: (t: { message: string; variant?: string }) => void toasts.push(`${t.variant}: ${t.message}`) }
  const review = { review: result, reviewedAt: 0 }
  await showReview({ toast, fetch: async () => review, show: (r) => void shown.push(r) })
  assert.deepEqual(shown, [review])

  await showReview({
    toast,
    fetch: () => Promise.reject({ type: "command_failed", message: "refused" }),
    show: (r) => void shown.push(r),
  })
  assert.equal(shown.length, 1)
  assert.equal(toasts.at(-1), "error: refused")
})
