/**
 * The server half of pushing. A push is reviewed first, and the review is kept
 * under a token so that what is later pushed can be held to what was shown.
 */
import { randomUUID } from "node:crypto"
import { parsePushResult, type PushResult, type PushReview } from "./model.ts"
import type { Runner } from "./runner.ts"
import { failureOf, inSession, type CommandFailureType } from "./status.ts"

/** Why there is no review; each is an RPC error. */
export type ReviewErrorType = "invalid_input" | "not_in_session" | "invalid_output" | CommandFailureType

export type ReviewOutcome = { ok: true; value: PushReview } | { ok: false; type: ReviewErrorType; message: string }

export interface PusherOptions {
  now?: () => number
  newToken?: () => string
  /** How long after a review its token can still be used. */
  tokenLifetimeMs?: number
}

/** A review of many members runs a good deal of git. */
const reviewTimeoutMs = 60_000
const defaultTokenLifetimeMs = 5 * 60_000

/** What was reviewed under a token. */
interface Reviewed {
  directory: string
  /** The members the review was limited to; empty for every active one. */
  members: string[]
  plan: PushResult
  expiresAt: number
}

/** The member filter of a request, or undefined when it is not a list of names. */
function memberNames(value: unknown): string[] | undefined {
  if (value === undefined) return []
  const valid = Array.isArray(value) && value.every((name) => typeof name === "string" && name !== "")
  return valid ? (value as string[]) : undefined
}

/**
 * Returns the push actions. One set serves every directory, and a token works
 * only for the directory it was issued in.
 */
export function createPusher(
  run: Runner,
  { now = Date.now, newToken = randomUUID, tokenLifetimeMs = defaultTokenLifetimeMs }: PusherOptions = {},
) {
  const reviews = new Map<string, Reviewed>()

  /**
   * Asks vmono what a push would do. It exits with 2 when a member is blocked,
   * which is a plan like any other.
   */
  const plan = async (
    directory: string,
    members: string[],
    signal?: AbortSignal,
  ): Promise<{ ok: true; plan: PushResult } | Extract<ReviewOutcome, { ok: false }>> => {
    const args = ["session", "review", "--json", ...members.flatMap((name) => ["--member", name])]
    try {
      const { code, stdout, stderr } = await run(args, { cwd: directory, signal, timeoutMs: reviewTimeoutMs })
      const result = code === 0 || code === 2 ? parsePushResult(stdout) : undefined
      if (result) return { ok: true, plan: result }
      if (code === 0) {
        const message = "vmono did not print a review; it may be older than this plugin, so update it"
        return { ok: false, type: "invalid_output", message }
      }
      return { ok: false, type: "command_failed", message: stderr.trim() || `vmono session review exited with ${code}` }
    } catch (error) {
      return { ok: false, ...failureOf(error) }
    }
  }

  /** Keeps a plan under a new token, unless nothing in it could be pushed. */
  const remember = (directory: string, members: string[], planned: PushResult): PushReview => {
    const reviewedAt = now()
    for (const [token, review] of reviews) {
      if (review.expiresAt <= reviewedAt) reviews.delete(token)
    }
    if (!planned.members.some((m) => m.status === "ready")) return { review: planned, reviewedAt }
    const token = newToken()
    reviews.set(token, { directory, members, plan: planned, expiresAt: reviewedAt + tokenLifetimeMs })
    return { review: planned, reviewedAt, token }
  }

  return {
    /** Reviews pushing the session in a directory, changing nothing. */
    async review(directory: string, members: unknown, signal?: AbortSignal): Promise<ReviewOutcome> {
      const names = memberNames(members)
      if (!names) return { ok: false, type: "invalid_input", message: "members must be a list of member names" }
      if (!inSession(directory)) {
        return { ok: false, type: "not_in_session", message: "this directory is not in a vmono session" }
      }
      const planned = await plan(directory, names, signal)
      return planned.ok ? { ok: true, value: remember(directory, names, planned.plan) } : planned
    },
  }
}
