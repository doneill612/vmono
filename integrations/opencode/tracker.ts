/**
 * The terminal half's record of each directory's session, kept apart from how
 * it is drawn.
 */
import type { StatusResult, View } from "./model.ts"
import type { StatusErrorType } from "./status.ts"

/** Where views are kept. The terminal half backs it with reactive state. */
export interface ViewStore {
  get(directory: string): View | undefined
  set(directory: string, view: View): void
}

/** The errors the `status` method declares, which the server raises only in a session. */
const statusErrors: Record<StatusErrorType, true> = {
  unavailable: true,
  invalid_output: true,
  command_failed: true,
}

/**
 * Returns a function that fetches a directory's session state into the store.
 * When requests overlap, only the latest one's answer is kept.
 *
 * An error the server declares shows as a failure. Any other, such as the
 * server half not being there to answer, says nothing about whether the
 * directory is a session, so it shows only where a session was already known.
 * It never rejects.
 */
export function createTracker(fetch: (directory: string) => Promise<StatusResult>, store: ViewStore) {
  const latest = new Map<string, number>()

  return async function refresh(directory: string): Promise<void> {
    const request = (latest.get(directory) ?? 0) + 1
    latest.set(directory, request)

    let view: View
    try {
      view = await fetch(directory)
    } catch (error) {
      if (latest.get(directory) !== request) return
      // OpenCode rejects with a plain object carrying the error's type.
      const { type, message } = (error ?? {}) as { type?: string; message?: string }
      const known = store.get(directory)
      const declared = type !== undefined && Object.hasOwn(statusErrors, type)
      if (!declared && (!known || known.kind === "outside")) return
      view = { kind: "failed", message: message ?? String(error) }
    }
    if (latest.get(directory) === request) store.set(directory, view)
  }
}
