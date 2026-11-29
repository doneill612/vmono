/**
 * The terminal half's wording of a push, planned or done, and the flow from a
 * review through a confirmation to the results.
 */
import type { Dialog, Toast } from "@opencode/plugin/tui/context"
import { messageOf, type Line, type MemberPush, type PushDone, type PushResult, type PushReview } from "./model.ts"

/** One member's part of a push, in words. */
function outcome(m: MemberPush): Line {
  const commits = m.commits === 1 ? "1 commit" : `${m.commits} commits`
  const to = `${commits} of ${m.branch} to ${m.remote}/${m.dest}${m.new ? ", creating the branch" : ""}`
  switch (m.status) {
    case "ready":
      return { text: `would push ${to}${m.sets_upstream ? ", and track it" : ""}`, tone: "base" }
    case "pushed":
      return { text: `pushed ${to}${m.sets_upstream ? ", now tracking it" : ""}`, tone: "success" }
    case "nothing":
      return { text: "nothing to push", tone: "muted" }
    case "merged":
      return { text: m.reason ?? "already merged", tone: "success" }
    default:
      return { text: `${m.status}: ${m.reason}`, tone: "error" }
  }
}

/** Every member of a push: its name, what happens to it and any warnings. */
export function pushLines(result: PushResult): Line[] {
  return result.members.flatMap((m): Line[] => {
    const line = outcome(m)
    return [
      { text: m.name, tone: "base" },
      { text: `  ${line.text}`, tone: line.tone },
      ...(m.notes ?? []).map((note): Line => ({ text: `  warning: ${note}`, tone: "warning" })),
    ]
  })
}

/** How many branches a reviewed push would publish. */
export const readyCount = (result: PushResult) => result.members.filter((m) => m.status === "ready").length

export const branches = (count: number) => (count === 1 ? "1 branch" : `${count} branches`)

/** What a review amounts to, with what it leaves out. */
export function reviewSummary(result: PushResult): Line[] {
  const ready = readyCount(result)
  return [
    ready
      ? { text: `${branches(ready)} ready to push.`, tone: "info" }
      : { text: "Nothing can be pushed.", tone: "warning" },
    { text: "Uncommitted work is not included. Remote state is as of the last fetch.", tone: "muted" },
  ]
}

/** What became of a push, and anything vmono added. */
export function resultSummary({ result, message }: PushDone): Line[] {
  const count = (status: MemberPush["status"]) => result.members.filter((m) => m.status === status).length
  const pushed = count("pushed")
  const counts = [`${branches(pushed)} pushed`]
  for (const status of ["failed", "blocked"] as const) {
    if (count(status)) counts.push(`${count(status)} ${status}`)
  }
  const tone = count("failed") || count("blocked") || message ? "warning" : "success"
  return [{ text: `${counts.join(", ")}.`, tone }, ...(message ? [{ text: message, tone: "error" } as const] : [])]
}

/** The confirmation's question: every branch and where it goes. */
function question(result: PushResult): string {
  const destinations = result.members
    .filter((m) => m.status === "ready")
    .map((m) => `${m.name}: ${m.branch} to ${m.remote}/${m.dest}`)
  return [...destinations, "", "Uncommitted work is not included."].join("\n")
}

export interface PushFlow {
  toast: Toast
  confirm: Dialog["confirm"]
  /** Whether the agent is working, when actions that change things wait. */
  busy: () => boolean
  /** Asks the server half for a review. */
  fetch: () => Promise<PushReview>
  /** Asks the server half to push what a token stands for. */
  push: (token: string) => Promise<PushDone>
  /** Shows a review. `onPush` is absent when there is nothing to push. */
  show: (review: PushReview, onPush?: () => void) => void
  showResult: (done: PushDone) => void
}

/** Shows a review, offering to push it when the server issued a token for it. */
function present(flow: PushFlow, review: PushReview) {
  const { token } = review
  flow.show(review, token ? () => void confirmPush(flow, review.review, token) : undefined)
}

/**
 * Asks once more, naming the branches, and pushes. If the session changed since
 * the review, nothing is pushed and the new review is shown, to be confirmed in
 * its turn. It never rejects.
 */
async function confirmPush(flow: PushFlow, planned: PushResult, token: string): Promise<void> {
  const waiting = () => {
    if (!flow.busy()) return false
    const message = "The agent is working. Push once it has finished."
    flow.toast.show({ message, variant: "warning" })
    return true
  }
  if (waiting()) return

  const confirmed = await flow.confirm({
    title: `Push ${branches(readyCount(planned))}?`,
    message: question(planned),
    label: { confirm: "Push" },
  })
  if (!confirmed || waiting()) return

  flow.toast.show({ message: "Pushing…", variant: "info", duration: 3_000 })
  try {
    flow.showResult(await flow.push(token))
  } catch (error) {
    const { type, data } = (error ?? {}) as { type?: string; data?: PushReview }
    if (type === "plan_changed" && data?.review) {
      const message = "The session changed since that review, so nothing was pushed. Check this one."
      flow.toast.show({ message, variant: "warning" })
      present(flow, data)
    } else if (type === "expired_token") {
      flow.toast.show({ message: "That review expired, so nothing was pushed.", variant: "warning" })
      await showReview(flow)
    } else {
      flow.toast.show({ title: "The push did not complete", message: messageOf(error), variant: "error" })
    }
  }
}

/**
 * Fetches a review and shows it, from which the push can be confirmed. It never
 * rejects.
 */
export async function showReview(flow: PushFlow): Promise<void> {
  flow.toast.show({ message: "Reviewing the push…", variant: "info", duration: 2_000 })
  try {
    present(flow, await flow.fetch())
  } catch (error) {
    flow.toast.show({ title: "The push could not be reviewed", message: messageOf(error), variant: "error" })
  }
}
