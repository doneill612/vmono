/**
 * The terminal half's wording of a push, planned or done, and the flow that
 * shows it.
 */
import type { Toast } from "@opencode/plugin/tui/context"
import { messageOf, type Line, type MemberPush, type PushResult, type PushReview } from "./model.ts"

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

export interface ReviewFlow {
  toast: Toast
  /** Asks the server half for a review. */
  fetch: () => Promise<PushReview>
  show: (review: PushReview) => void
}

/** Fetches a review and shows it. It never rejects. */
export async function showReview({ toast, fetch, show }: ReviewFlow): Promise<void> {
  toast.show({ message: "Reviewing the push…", variant: "info", duration: 2_000 })
  try {
    show(await fetch())
  } catch (error) {
    toast.show({ title: "The push could not be reviewed", message: messageOf(error), variant: "error" })
  }
}
