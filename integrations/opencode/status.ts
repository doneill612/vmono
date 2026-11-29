/**
 * The server half's view of the session's live state.
 */
import { parseStatus, type StatusResult } from "./model.ts"
import { RunError, type Runner } from "./runner.ts"

/** Why the state could not be read; each is an error of the `status` RPC method. */
export type StatusErrorType = "unavailable" | "invalid_output" | "command_failed"

export type StatusOutcome =
  | { ok: true; result: StatusResult }
  | { ok: false; type: StatusErrorType; message: string }

export interface StatusSourceOptions {
  directory: string
  signal?: AbortSignal
  /** How long a result is reused. */
  cacheMs?: number
  now?: () => number
}

const defaultCacheMs = 1_000

/**
 * Returns a function that reads the state of the session in a directory.
 * Reading runs git in every member, so callers that ask at once share one run,
 * and a result is reused for a moment afterwards. A failure is not reused. It
 * never rejects.
 */
export function createStatusSource(
  run: Runner,
  { directory, signal, cacheMs = defaultCacheMs, now = Date.now }: StatusSourceOptions,
): () => Promise<StatusOutcome> {
  let running: Promise<StatusOutcome> | undefined
  let cached: { result: StatusResult } | undefined

  const read = async (): Promise<StatusOutcome> => {
    try {
      const { code, stdout, stderr } = await run(["hook", "status"], { cwd: directory, signal })
      if (code !== 0) {
        const message = stderr.trim() || `vmono hook status exited with ${code}`
        return { ok: false, type: "command_failed", message }
      }
      const snapshot = parseStatus(stdout)
      if (!snapshot) {
        const message = "vmono did not print a status; it may be older than this plugin, so update it"
        return { ok: false, type: "invalid_output", message }
      }
      return { ok: true, result: { ...snapshot, refreshedAt: now() } }
    } catch (error) {
      const unavailable = error instanceof RunError && error.reason === "unavailable"
      return {
        ok: false,
        type: unavailable ? "unavailable" : "command_failed",
        message: error instanceof Error ? error.message : String(error),
      }
    }
  }

  return () => {
    if (cached && now() - cached.result.refreshedAt < cacheMs) {
      return Promise.resolve({ ok: true, result: cached.result })
    }
    running ??= read().then((outcome) => {
      running = undefined
      cached = outcome.ok ? outcome : undefined
      return outcome
    })
    return running
  }
}
