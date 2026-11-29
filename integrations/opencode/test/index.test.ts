import assert from "node:assert/strict"
import { test } from "node:test"
import { createPlugin } from "../index.ts"
import { RunError, type Runner, type RunOptions, type RunResult } from "../runner.ts"
import { sessionDirectory } from "./session-directory.ts"

/**
 * Loads the plugin against just enough of OpenCode's context, with `answer`
 * standing in for vmono. Returns the calls made and ways to use what it
 * registered. The context holds only what the plugin may use: reaching for
 * anything else, such as the session or tool hooks, fails.
 */
async function load(answer: () => Promise<RunResult>, directory = "/pkg/session") {
  const calls: { args: readonly string[]; options: RunOptions }[] = []
  const run: Runner = (args, options) => {
    calls.push({ args, options })
    return answer()
  }
  const methods = new Map<string, (input: unknown, call: unknown) => Promise<unknown>>()
  const events: unknown[] = []
  const ctx = {
    location: { directory },
    rpc: {
      register: async (_definition: unknown, handlers: Record<string, never>) => {
        for (const [name, handler] of Object.entries(handlers)) methods.set(name, handler)
        return {
          dispose: async () => methods.clear(),
          events: { emit: async (...event: unknown[]) => void events.push(event) },
        }
      },
    },
  }
  const guarded = new Proxy(ctx, {
    get(target, key) {
      assert.ok(key in target, `the plugin reached for ctx.${String(key)}`)
      return target[key as keyof typeof target]
    },
  })
  const cleanup = await createPlugin(run).setup(guarded as never)
  return {
    calls,
    methods,
    events,
    cleanup: cleanup!,
    /** Calls an RPC method; a declared error comes back as its type and message. */
    call: (name: string, input: unknown = {}) =>
      methods.get(name)!(input, { error: (type: string, message: string) => ({ type, message }) }),
  }
}

const printing = (stdout: string, code = 0) => async () => ({ code, stdout, stderr: "" })

test("takes no part in model requests", async () => {
  // Loading fails if the plugin so much as looks for a hook or tool API.
  const plugin = await load(printing("{}"))
  assert.equal(plugin.calls.length, 0, "nothing runs until the terminal asks")
})

test("cancels its reads and removes its methods on unload", async () => {
  const plugin = await load(printing("{}"))
  await plugin.call("status")
  await plugin.cleanup()
  assert.equal(plugin.calls[0].options.signal?.aborted, true)
  assert.equal(plugin.methods.size, 0)
})

test("answers the status method with the session in its directory", async () => {
  const plugin = await load(printing("{}\n"))
  const result = (await plugin.call("status")) as { kind: string }
  assert.equal(result.kind, "outside")
  assert.equal(plugin.calls[0].options.cwd, "/pkg/session")
})

test("answers the status method with a declared error when vmono is missing", async () => {
  const plugin = await load(() => Promise.reject(new RunError("unavailable", "not found")), sessionDirectory())
  assert.deepEqual(await plugin.call("status"), { type: "unavailable", message: "not found" })
})

test("announces a change only once a note is recorded", async () => {
  let code = 1
  const plugin = await load(async () => ({ code, stdout: "", stderr: "refused" }), sessionDirectory())
  assert.deepEqual(await plugin.call("addNote", { text: "x" }), { type: "command_failed", message: "refused" })
  assert.deepEqual(plugin.events, [])

  code = 0
  assert.deepEqual(await plugin.call("addNote", { text: "x" }), {})
  assert.deepEqual(plugin.events, [["changed", { reason: "note" }]])
})

test("announces a change after any attempt to push", async () => {
  const plugin = await load(printing("{}"), sessionDirectory())
  const outcome = (await plugin.call("push", { token: "unknown" })) as { type: string }
  assert.equal(outcome.type, "expired_token")
  assert.deepEqual(plugin.events, [["changed", { reason: "push" }]])
})
