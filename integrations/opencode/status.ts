/**
 * The server half's view of the session's live state.
 */
import { existsSync } from "node:fs"
import path from "node:path"
import { parseStatus, type StatusResult } from "./model.ts"
import { RunError, type Runner } from "./runner.ts"

/** Why a vmono command gave nothing: it could not be started, or did not finish properly. */
export type CommandFailureType = "unavailable" | "command_failed"

/** Why the state could not be read; each is an error of the `status` RPC method. */
export type StatusErrorType = CommandFailureType | "invalid_output"

/** Words what a {@link Runner} rejected with as an RPC error. */
export function failureOf(error: unknown): { type: CommandFailureType; message: string } {
  const unavailable = error instanceof RunError && error.reason === "unavailable"
  return {
    type: unavailable ? "unavailable" : "command_failed",
    message: error instanceof Error ? error.message : String(error),
  }
}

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

/**
 * Whether a directory is in a vmono session: it or a parent holds
 * .vmono/session.toml. vmono answers this itself; the plugin asks only when
 * vmono gave no answer, to know whether that is worth reporting.
 */
export function inSession(directory: string): boolean {
  for (let dir = directory; ; dir = path.dirname(dir)) {
    if (existsSync(path.join(dir, ".vmono", "session.toml"))) return true
    if (path.dirname(dir) === dir) return false
  }
}

const defaultCacheMs = 1_000

/**
 * Returns a function that reads the state of the session in a directory.
 * Reading runs git in every member, so callers that ask at once share one run,
 * and a result is reused for a moment afterwards. A failure is not reused. It
 * never rejects.
 *
 * A failure outside a session is reported as being outside one, so that a
 * missing or old vmono shows nowhere but where it matters.
 *
 * `invalidate` is for when something is known to have changed: later calls read
 * again, whatever was cached or under way.
 */
export function createStatusSource(
  run: Runner,
  { directory, signal, cacheMs = defaultCacheMs, now = Date.now }: StatusSourceOptions,
): (() => Promise<StatusOutcome>) & { invalidate: () => void } {
  let running: Promise<StatusOutcome> | undefined
  let cached: { result: StatusResult } | undefined
  /** Counts invalidations, so that a run started before one is not kept. */
  let generation = 0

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
      return { ok: false, ...failureOf(error) }
    }
  }

  const readWhereItMatters = async (): Promise<StatusOutcome> => {
    const outcome = await read()
    if (outcome.ok || inSession(directory)) return outcome
    return { ok: true, result: { kind: "outside", refreshedAt: now() } }
  }

  const status = (): Promise<StatusOutcome> => {
    if (cached && now() - cached.result.refreshedAt < cacheMs) {
      return Promise.resolve({ ok: true, result: cached.result })
    }
    if (running) return running
    const started = generation
    const reading = readWhereItMatters().then((outcome) => {
      if (started === generation) {
        running = undefined
        cached = outcome.ok ? outcome : undefined
      }
      return outcome
    })
    running = reading
    return reading
  }
  return Object.assign(status, {
    invalidate: () => {
      generation++
      running = undefined
      cached = undefined
    },
  })
}
