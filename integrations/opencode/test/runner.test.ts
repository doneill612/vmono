import assert from "node:assert/strict"
import { mkdtempSync, realpathSync } from "node:fs"
import { tmpdir } from "node:os"
import path from "node:path"
import { test } from "node:test"
import { createRunner, RunError, type RunFailure } from "../runner.ts"

/** A runner whose "vmono" is Node itself, so each test supplies a script. */
const run = createRunner(process.execPath)
const cwd = process.cwd()
const script = (source: string, ...args: string[]) => ["-e", source, "--", ...args]

const failsWith = (reason: RunFailure) => (error: unknown) => error instanceof RunError && error.reason === reason

test("keeps stdout, stderr and the exit status apart", async () => {
  const result = await run(script(`process.stdout.write("out"); process.stderr.write("err"); process.exit(2)`), { cwd })
  assert.deepEqual(result, { code: 2, stdout: "out", stderr: "err" })
})

test("passes arguments through without a shell", async () => {
  const hostile = ["a b", "$(echo no)", "; exit 3", `"quoted"`, "*"]
  const result = await run(script(`process.stdout.write(JSON.stringify(process.argv.slice(1)))`, ...hostile), { cwd })
  assert.equal(result.code, 0)
  assert.deepEqual(JSON.parse(result.stdout), hostile)
})

test("runs in the given directory", async () => {
  const dir = realpathSync(mkdtempSync(path.join(tmpdir(), "vmono-runner-")))
  const result = await run(script(`process.stdout.write(process.cwd())`), { cwd: dir })
  assert.equal(result.stdout, dir)
})

test("drops the variables vmono sets in a harness, and keeps the rest", async () => {
  const env = {
    ...process.env,
    VMONO_PACKAGE: "p",
    VMONO_SESSION: "s",
    VMONO_ROOT: "/elsewhere",
    VMONO_BRANCH: "b",
    VMONO_AUTHOR: "agent:opencode",
    VMONO_HARNESS: "opencode",
    VMONO_CONFIG_DIR: "/config",
  }
  const source = `process.stdout.write(Object.keys(process.env).filter((k) => k.startsWith("VMONO_")).sort().join())`
  const result = await createRunner(process.execPath, env)(script(source), { cwd })
  assert.equal(result.stdout, "VMONO_CONFIG_DIR")
  assert.equal(env.VMONO_ROOT, "/elsewhere", "the caller's environment is left alone")
})

test("reports a missing executable", async () => {
  await assert.rejects(createRunner("vmono-is-not-installed")(["status"], { cwd }), failsWith("unavailable"))
})

test("stops a command that runs too long", async () => {
  await assert.rejects(run(script(`setTimeout(() => {}, 60_000)`), { cwd, timeoutMs: 100 }), failsWith("timeout"))
})

test("stops a command when cancelled", async () => {
  const cancel = new AbortController()
  const pending = run(script(`setTimeout(() => {}, 60_000)`), { cwd, signal: cancel.signal })
  cancel.abort()
  await assert.rejects(pending, failsWith("cancelled"))
})

test("stops a command that prints too much", async () => {
  await assert.rejects(
    run(script(`process.stdout.write("x".repeat(4096))`), { cwd, maxOutputBytes: 1024 }),
    failsWith("output_limit"),
  )
})
