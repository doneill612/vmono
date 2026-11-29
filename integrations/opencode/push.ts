/**
 * The server half of pushing. A push is reviewed first, and the review is kept
 * under a token. Pushing takes the token, reviews again, and goes ahead only if
 * nothing differs from what was shown. It never forces: `vmono session push`
 * has no way to.
 */
import { randomUUID } from "node:crypto"
import { parsePushResult, type PushDone, type PushResult, type PushReview } from "./model.ts"
import type { Runner } from "./runner.ts"
import { failureOf, inSession, type CommandFailureType } from "./status.ts"

/** Why there is no review; each is an RPC error. */
export type ReviewErrorType = "invalid_input" | "not_in_session" | "invalid_output" | CommandFailureType

export type ReviewOutcome = { ok: true; value: PushReview } | { ok: false; type: ReviewErrorType; message: string }

/** What asking vmono for a plan gave. */
type Planned =
  | { ok: true; plan: PushResult }
  | { ok: false; type: Exclude<ReviewErrorType, "not_in_session">; message: string }

/** Why a push was not made, or did not report back; each is an RPC error. */
export type PushErrorType = "expired_token" | "plan_changed" | Exclude<ReviewErrorType, "not_in_session">

export type PushOutcome =
  | { ok: true; value: PushDone }
  /** `review` replaces the one that no longer holds, with `plan_changed`. */
  | { ok: false; type: PushErrorType; message: string; review?: PushReview }

export interface PusherOptions {
  now?: () => number
  newToken?: () => string
  /** How long after a review its token can still be used. */
  tokenLifetimeMs?: number
}

/** A review of many members runs a good deal of git. */
const reviewTimeoutMs = 60_000
const defaultTokenLifetimeMs = 5 * 60_000
/** Pushing waits on remotes, and on the package's post_push hook. */
const pushTimeoutMs = 10 * 60_000
/** A hook can be talkative, and running over the limit would stop the push part way. */
const pushOutputBytes = 16 * 1024 * 1024
/** How many of the last lines of a failed push's output are passed on. */
const messageLines = 5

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

/** A value with every object's keys in one order, so that equal values print alike. */
function ordered(value: unknown): unknown {
  if (Array.isArray(value)) return value.map(ordered)
  if (typeof value !== "object" || value === null) return value
  const entries = Object.entries(value).sort(([a], [b]) => a.localeCompare(b))
  return Object.fromEntries(entries.map(([key, field]) => [key, ordered(field)]))
}

/**
 * Whether two plans would do the same thing and say the same about it: the same
 * members at the same commits, going to the same places, with the same
 * warnings. The order members are listed in does not matter.
 */
export function samePlan(a: PushResult, b: PushResult): boolean {
  const print = (plan: PushResult) =>
    JSON.stringify(ordered({ ...plan, members: [...plan.members].sort((x, y) => x.name.localeCompare(y.name)) }))
  return print(a) === print(b)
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
  ): Promise<Planned> => {
    const args = ["session", "review", "--json", ...members.flatMap((name) => ["--member", name])]
    try {
      const { code, stdout, stderr } = await run(args, { cwd: directory, signal, timeoutMs: reviewTimeoutMs })
      const result = code === 0 || code === 2 ? parsePushResult(stdout) : undefined
      // Without each commit, a later review could not tell that a branch moved.
      const complete = result?.members.every((m) => m.status !== "ready" || m.head)
      if (result && complete) return { ok: true, plan: result }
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

  /** Runs the push itself and reads back what it did. */
  const execute = async (directory: string, members: string[]): Promise<PushOutcome> => {
    const args = ["session", "push", "--json", ...members.flatMap((name) => ["--member", name])]
    const unsure = "Some branches may have been pushed; check the session's status."
    try {
      // No signal: a push under way is left to finish.
      const options = { cwd: directory, timeoutMs: pushTimeoutMs, maxOutputBytes: pushOutputBytes }
      const { code, stdout, stderr } = await run(args, options)
      const said = stderr.trim().split("\n").slice(-messageLines).join("\n")
      // It exits with 1 when git refused a member and 2 when one is blocked,
      // having pushed the others and printed what became of each.
      const result = code <= 2 ? parsePushResult(stdout) : undefined
      if (result) {
        return { ok: true, value: { result, exitCode: code, ...(code !== 0 && said ? { message: said } : {}) } }
      }
      if (code === 0) {
        return { ok: false, type: "invalid_output", message: `vmono did not say what it pushed. ${unsure}` }
      }
      return { ok: false, type: "command_failed", message: said || `vmono session push exited with ${code}` }
    } catch (error) {
      const failure = failureOf(error)
      const message = failure.type === "unavailable" ? failure.message : `${failure.message}. ${unsure}`
      return { ok: false, type: failure.type, message }
    }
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

    /**
     * Pushes what was reviewed under a token. A token is good for one attempt.
     * Callers must not run two pushes at once.
     */
    async push(directory: string, token: unknown): Promise<PushOutcome> {
      if (typeof token !== "string") return { ok: false, type: "invalid_input", message: "a review token is needed" }
      const reviewed = reviews.get(token)
      if (reviewed?.directory === directory) reviews.delete(token)
      if (!reviewed || reviewed.directory !== directory || reviewed.expiresAt <= now()) {
        const message = "this review can no longer be pushed; review again"
        return { ok: false, type: "expired_token", message }
      }
      const current = await plan(directory, reviewed.members)
      if (!current.ok) return current
      if (!samePlan(current.plan, reviewed.plan)) {
        const message = "the session changed since the review, so nothing was pushed"
        return { ok: false, type: "plan_changed", message, review: remember(directory, reviewed.members, current.plan) }
      }
      return execute(directory, reviewed.members)
    },
  }
}
