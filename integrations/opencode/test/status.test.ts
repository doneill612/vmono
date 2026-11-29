import assert from "node:assert/strict"
import { test } from "node:test"
import { parseStatus } from "../model.ts"
import { RunError, type Runner, type RunResult } from "../runner.ts"
import { createStatusSource } from "../status.ts"

const session = { package: "pay", session: "fix", path: "/p/fix", branch: "fix", state: "in-progress", members: [] }

test("reads each shape vmono hook status prints", () => {
  assert.deepEqual(parseStatus("{}\n"), { kind: "outside" })
  assert.deepEqual(parseStatus(`{"error": "bad session.toml"}`), { kind: "unreadable", message: "bad session.toml" })
  assert.deepEqual(parseStatus(JSON.stringify(session)), { kind: "session", session })
})

test("rejects anything else", () => {
  for (const output of ["", "Entry points that harness integrations call\n", "[]", "null", `{"package": "pay"}`]) {
    assert.equal(parseStatus(output), undefined, JSON.stringify(output))
  }
})

/** A source whose runs finish when the test says, on a clock the test moves. */
function controlled() {
  const runs: PromiseWithResolvers<RunResult>[] = []
  const run: Runner = () => {
    const pending = Promise.withResolvers<RunResult>()
    runs.push(pending)
    return pending.promise
  }
  const clock = { time: 0 }
  const read = createStatusSource(run, { directory: "/p/fix", cacheMs: 100, now: () => clock.time })
  const finish = (stdout: string, code = 0, stderr = "") => runs.at(-1)!.resolve({ code, stdout, stderr })
  return { runs, clock, read, finish }
}

test("shares a run between callers and reuses its result briefly", async () => {
  const { runs, clock, read, finish } = controlled()
  const first = read()
  const second = read()
  assert.equal(runs.length, 1)
  finish("{}")
  const expected = { ok: true, result: { kind: "outside", refreshedAt: 0 } }
  assert.deepEqual(await first, expected)
  assert.deepEqual(await second, expected)

  clock.time = 99
  assert.deepEqual(await read(), expected)
  assert.equal(runs.length, 1)

  clock.time = 100
  const later = read()
  finish("{}")
  assert.deepEqual(await later, { ok: true, result: { kind: "outside", refreshedAt: 100 } })
  assert.equal(runs.length, 2)
})

test("says why a read failed, and tries again next time", async () => {
  const { runs, read, finish } = controlled()
  const refused = read()
  finish("", 1, "boom\n")
  assert.deepEqual(await refused, { ok: false, type: "command_failed", message: "boom" })

  const old = read()
  finish("help text")
  assert.equal((await old as { type: string }).type, "invalid_output")

  for (const [reason, type] of [["unavailable", "unavailable"], ["timeout", "command_failed"]] as const) {
    const pending = read()
    runs.at(-1)!.reject(new RunError(reason, reason))
    assert.deepEqual(await pending, { ok: false, type, message: reason })
  }
  assert.equal(runs.length, 4)
})
