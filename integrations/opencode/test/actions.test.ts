import assert from "node:assert/strict"
import { tmpdir } from "node:os"
import { test } from "node:test"
import { addNote, createLock } from "../actions.ts"
import { RunError, type Runner, type RunOptions } from "../runner.ts"
import { sessionDirectory } from "./session-directory.ts"

test("runs one task at a time, and carries on after one fails", async () => {
  const lock = createLock()
  const order: string[] = []
  const gate = Promise.withResolvers<void>()
  const first = lock(async () => {
    order.push("first starts")
    await gate.promise
    order.push("first ends")
    throw new Error("first failed")
  })
  const second = lock(async () => {
    order.push("second runs")
    return 2
  })
  await new Promise(setImmediate)
  assert.deepEqual(order, ["first starts"])

  gate.resolve()
  await assert.rejects(first, /first failed/)
  assert.equal(await second, 2)
  assert.deepEqual(order, ["first starts", "first ends", "second runs"])
})

const recording = (code = 0, stderr = "") => {
  const calls: { args: readonly string[]; options: RunOptions }[] = []
  const run: Runner = async (args, options) => {
    calls.push({ args, options })
    return { code, stdout: "", stderr }
  }
  return { calls, run }
}

test("records a trimmed note, even one that looks like a flag, and lets it finish", async () => {
  const dir = sessionDirectory()
  const { calls, run } = recording()
  assert.deepEqual(await addNote(run, dir, "  --force is never safe\n"), { ok: true })
  assert.deepEqual(calls[0].args, ["note", "--", "--force is never safe"])
  assert.equal(calls[0].options.cwd, dir)
  assert.equal(calls[0].options.signal, undefined)
})

test("runs nothing for an empty note or outside a session", async () => {
  const { calls, run } = recording()
  for (const text of ["", "  \n", undefined, 4]) {
    assert.equal((await addNote(run, sessionDirectory(), text) as { type: string }).type, "empty_note")
  }
  assert.equal((await addNote(run, tmpdir(), "x") as { type: string }).type, "not_in_session")
  assert.equal(calls.length, 0)
})

test("says why a note was not recorded", async () => {
  const dir = sessionDirectory()
  const refused = await addNote(recording(2, "refused: no\n").run, dir, "x")
  assert.deepEqual(refused, { ok: false, type: "command_failed", message: "refused: no" })
  const missing: Runner = () => Promise.reject(new RunError("unavailable", "not found"))
  assert.deepEqual(await addNote(missing, dir, "x"), { ok: false, type: "unavailable", message: "not found" })
})
