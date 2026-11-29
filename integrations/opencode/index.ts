/**
 * The server half of vmono's OpenCode plugin.
 */
import { Plugin } from "@opencode/plugin"
import { addNote, createLock } from "./actions.ts"
import { createPusher } from "./push.ts"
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
  /**
   * OpenCode sets the plugin up once for each directory it serves, and several
   * of those can be sessions of one package, so they share the lock that keeps
   * actions from overlapping.
   */
  const exclusive = createLock()
  const pusher = createPusher(run)

  return Plugin.define({
    id: "vmono",
    async setup(ctx) {
      const unload = new AbortController()
      const status = createStatusSource(run, { directory: ctx.location.directory, signal: unload.signal })
      /** Tells terminals to read the state again. Set once the registration exists. */
      let announce = async (_reason: "note" | "push"): Promise<void> => {}
      /** Forgets the cached state and says so. The action stands even if nobody hears. */
      const changed = async (reason: "note" | "push") => {
        status.invalidate()
        await announce(reason).catch(() => {})
      }
      const rpc = await ctx.rpc.register(Vmono, {
        status: async (_input, call) => {
          const outcome = await status()
          return outcome.ok ? outcome.result : call.error(outcome.type, outcome.message, {})
        },
        addNote: async (input, call) => {
          const { text } = input as { text?: unknown }
          const outcome = await exclusive(() => addNote(run, ctx.location.directory, text))
          if (!outcome.ok) return call.error(outcome.type, outcome.message, {})
          await changed("note")
          return {}
        },
        reviewPush: async (input, call) => {
          const { members } = input as { members?: unknown }
          const outcome = await pusher.review(ctx.location.directory, members, unload.signal)
          return outcome.ok ? outcome.value : call.error(outcome.type, outcome.message, {})
        },
        push: async (input, call) => {
          const { token } = input as { token?: unknown }
          const outcome = await exclusive(() => pusher.push(ctx.location.directory, token))
          // Even a push that failed may have moved some branches.
          await changed("push")
          if (outcome.ok) return outcome.value
          return call.error(outcome.type, outcome.message, outcome.review ?? {})
        },
      })
      announce = (reason) => rpc.events.emit("changed", { reason })

      return async () => {
        unload.abort()
        await rpc.dispose()
      }
    },
  })
}

export default createPlugin(createRunner())
