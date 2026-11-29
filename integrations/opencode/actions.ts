/**
 * The server half's actions that change something, each a vmono command run
 * because the user asked for it. The model has no part in them.
 */
import type { Runner } from "./runner.ts"
import { failureOf, inSession, type CommandFailureType } from "./status.ts"

/** Why an action did nothing, or did not finish; each is an RPC error. */
export type ActionErrorType = "empty_note" | "not_in_session" | CommandFailureType

export type ActionOutcome = { ok: true } | { ok: false; type: ActionErrorType; message: string }

/** Recording a note rewrites generated files in every session, so it gets longer than a read. */
const noteTimeoutMs = 60_000

/** Runs tasks one at a time, in the order they were asked for. */
export type Lock = <T>(task: () => Promise<T>) => Promise<T>

export function createLock(): Lock {
  let last: Promise<unknown> = Promise.resolve()
  return (task) => {
    const result = last.then(task)
    last = result.catch(() => {})
    return result
  }
}

/**
 * Records a note on the package of the session in a directory. `vmono note`
 * also works from a package directory, so this checks for a session first, the
 * only place the plugin acts.
 *
 * Once started the command is left to finish, even if the caller goes away or
 * the plugin unloads, since stopping it part way could leave sessions out of
 * step.
 */
export async function addNote(run: Runner, directory: string, text: unknown): Promise<ActionOutcome> {
  const note = typeof text === "string" ? text.trim() : ""
  if (!note) return { ok: false, type: "empty_note", message: "the note is empty" }
  if (!inSession(directory)) {
    return { ok: false, type: "not_in_session", message: "this directory is not in a vmono session" }
  }
  try {
    // "--" keeps a note that starts with a dash from being read as a flag.
    const { code, stderr } = await run(["note", "--", note], { cwd: directory, timeoutMs: noteTimeoutMs })
    if (code === 0) return { ok: true }
    return { ok: false, type: "command_failed", message: stderr.trim() || `vmono note exited with ${code}` }
  } catch (error) {
    return { ok: false, ...failureOf(error) }
  }
}
