import assert from "node:assert/strict"
import { test } from "node:test"
import {
  footerSummary,
  memberLines,
  nextStep,
  progressLabel,
  summarize,
  type MemberStatus,
  type SessionStatus,
} from "../model.ts"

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

const panel = session([
  member({ name: "api", dirty: 2, publish: "unpushed", unpushed: 2, remote_branch: "origin/fix/token-refresh" }),
  member({ name: "contracts", mode: "reference", publish: undefined, ref: "v2", head: "a1b2c3d" }),
  member({ name: "web", publish: "pushed", remote_branch: "origin/fix/token-refresh" }),
])
const texts = (status: SessionStatus, width: number) => memberLines(status, width).map((line) => line.text)

test("lays members out in a full table when it fits", () => {
  assert.deepEqual(texts(panel, 100), [
    "MEMBER     MODE       WORKTREE      PUBLISHED",
    "api        active     2 modified    2 to push to origin/fix/token-refresh",
    "web        active     clean         pushed to origin/fix/token-refresh",
    "contracts  read-only  v2 @ a1b2c3d  —",
  ])
  assert.deepEqual(
    memberLines(panel, 100).map((line) => line.tone),
    ["muted", "info", "base", "muted"],
  )
})

test("drops the mode and remote details to fit a narrower panel", () => {
  assert.deepEqual(texts(panel, 50), [
    "MEMBER     WORKTREE      PUBLISHED",
    "api        2 modified    2 to push",
    "web        clean         pushed",
    "contracts  v2 @ a1b2c3d  —",
  ])
})

test("gives each member two lines when no table fits", () => {
  assert.deepEqual(texts(panel, 24), [
    "api",
    "  2 modified · 2 to push",
    "web",
    "  clean · pushed",
    "contracts (read-only)",
    "  v2 @ a1b2c3d",
  ])
})

test("puts members in trouble first and says why one cannot be read", () => {
  const status = session([
    member({ name: "api" }),
    member({ name: "web", rebasing: true, dirty: 1, publish: undefined }),
    member({ name: "contracts", mode: "reference", publish: undefined, error: "a long reason ".repeat(8).trim() }),
    member({ name: "docs", missing: true, publish: undefined }),
  ])
  const lines = memberLines(status, 60)
  assert.deepEqual(
    lines.slice(1).map((line) => [line.text.split(/\s+/)[0] || "detail", line.tone]),
    [
      ["web", "warning"],
      ["contracts", "error"],
      ["detail", "error"],
      ["docs", "error"],
      ["api", "base"],
    ],
  )
  assert.match(lines[1].text, /rebasing, 1 modified/)
  assert.match(lines[0].text, /^MEMBER/, "a long reason does not change the layout")
})

test("says how far the session has got and what to do with a finished one", () => {
  assert.equal(progressLabel(panel), "in progress")
  assert.equal(nextStep(panel), undefined)
  const merged = { ...session([member()], "merged"), merged_by: ["squash"] }
  assert.equal(progressLabel(merged), "merged (squash)")
  assert.match(nextStep(merged)!, /merged.*vmono TUI/)
  const deleted = { ...panel, remote_deleted: ["api"] }
  assert.equal(progressLabel(deleted), "in progress, remote branch deleted")
  assert.match(nextStep(deleted)!, /branch of api was deleted/)
})
