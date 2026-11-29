import assert from "node:assert/strict"
import { test } from "node:test"
import { footerSummary, summarize, type MemberStatus, type SessionStatus } from "../model.ts"

const member = (fields: Partial<MemberStatus> = {}): MemberStatus => ({
  name: "api",
  mode: "active",
  path: "api",
  dirty: 0,
  untracked: 0,
  ahead: 0,
  behind: 0,
  own_commits: 0,
  unpushed: 0,
  unpulled: 0,
  publish: "empty",
  ...fields,
})

const session = (members: MemberStatus[], state: SessionStatus["state"] = "in-progress"): SessionStatus => ({
  package: "payments",
  session: "token-refresh",
  path: "/p/token-refresh",
  branch: "fix/token-refresh",
  state,
  members,
})

test("counts uncommitted files and commits to push", () => {
  const status = session([
    member({ dirty: 1, untracked: 1, publish: "unpushed", unpushed: 2, own_commits: 5 }),
    member({ publish: "unpublished", own_commits: 1 }),
  ])
  assert.deepEqual(summarize(status), { text: "vmono token-refresh · 2 dirty · 3 to push", tone: "info" })
})

test("names the two most pressing things, in order", () => {
  const status = session([
    member({ publish: "unpushed", unpushed: 4, dirty: 3 }),
    member({ publish: "diverged", unpushed: 1, unpulled: 1 }),
    member({ rebasing: true }),
    member({ missing: true, publish: undefined }),
  ])
  assert.deepEqual(summarize(status), { text: "vmono token-refresh · 1 missing · 1 rebasing", tone: "error" })
})

for (const [name, fields, text, tone] of [
  ["an unreadable member", { error: "bad", publish: undefined }, "1 unreadable", "error"],
  ["a member behind", { publish: "behind", unpulled: 2 }, "1 behind", "warning"],
  ["a diverged member", { publish: "diverged", unpushed: 2 }, "1 diverged", "warning"],
  ["a deleted remote branch", { publish: "remote-deleted" }, "1 remote deleted", "warning"],
  ["a modified reference", { mode: "reference", publish: undefined, dirty: 1 }, "1 dirty", "info"],
] as const) {
  test(`reports ${name}`, () => {
    assert.deepEqual(summarize(session([member(fields)])), { text: `vmono token-refresh · ${text}`, tone })
  })
}

test("calls a settled session pushed, merged or unchanged", () => {
  for (const [state, text, tone] of [
    ["pushed", "pushed", "success"],
    ["merged", "merged", "success"],
    ["in-progress", "no changes", "muted"],
  ] as const) {
    assert.deepEqual(summarize(session([member()], state)), { text: `vmono token-refresh · ${text}`, tone })
  }
})

test("shows nothing in the footer until a session is known", () => {
  assert.equal(footerSummary(undefined), undefined)
  assert.equal(footerSummary({ kind: "outside", refreshedAt: 0 }), undefined)
  assert.equal(footerSummary({ kind: "failed", message: "x" })?.text, "vmono unavailable")
  assert.equal(footerSummary({ kind: "unreadable", message: "x", refreshedAt: 0 })?.tone, "error")
})
