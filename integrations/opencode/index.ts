/**
 * The server half of vmono's OpenCode plugin.
 */
import { Plugin } from "@opencode/plugin"
import { Vmono } from "./rpc.ts"
import { createRunner, type Runner } from "./runner.ts"
import { createStatusSource } from "./status.ts"

/**
 * Builds the server plugin, which answers the terminal half over RPC.
 *
 * It takes no part in the model's requests: it registers no session or tool
 * hooks and adds no tools, so it cannot disturb the provider's prompt cache.
 * An agent learns how a session stands by running vmono, as the skill tells it.
 *
 * It is loaded in every OpenCode project, and outside a vmono session reports
 * only that there is none.
 */
export function createPlugin(run: Runner) {
  return Plugin.define({
    id: "vmono",
    async setup(ctx) {
      const unload = new AbortController()
      const status = createStatusSource(run, { directory: ctx.location.directory, signal: unload.signal })
      const rpc = await ctx.rpc.register(Vmono, {
        status: async (_input, call) => {
          const outcome = await status()
          return outcome.ok ? outcome.result : call.error(outcome.type, outcome.message, {})
        },
      })

      return async () => {
        unload.abort()
        await rpc.dispose()
      }
    },
  })
}

export default createPlugin(createRunner())
