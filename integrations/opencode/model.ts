/**
 * The JSON vmono prints, as the plugin reads it. These mirror Go types in
 * internal/core and must change with them.
 */

/** How far an active member's branch is from published and merged. */
export type Publish =
  | "empty"
  | "unpublished"
  | "unpushed"
  | "pushed"
  | "behind"
  | "diverged"
  | "merged"
  | "remote-deleted"

/** The live git state of one member: core.MemberStatus. */
export interface MemberStatus {
  name: string
  mode: "active" | "reference"
  path: string
  role?: string
  branch?: string
  ref?: string
  head?: string
  upstream?: string
  missing?: boolean
  dirty: number
  untracked: number
  ahead: number
  behind: number
  built_on?: string
  own_commits: number
  /** Absent for reference members, and when it cannot be told. */
  publish?: Publish
  remote_branch?: string
  unpushed: number
  unpulled: number
  merged_by?: "merge" | "squash" | "rebase"
  merged_into?: string
  rebasing?: boolean
  error?: string
}

/** The live state of one session: core.SessionStatus. */
export interface SessionStatus {
  package: string
  session: string
  path: string
  branch: string
  state?: "in-progress" | "pushed" | "merged"
  merged_by?: string[]
  remote_deleted?: string[]
  members: MemberStatus[]
}

/** What pushing a session does, or did, for one member: core.MemberPush. */
export interface MemberPush {
  name: string
  branch: string
  remote?: string
  dest?: string
  status: "nothing" | "ready" | "pushed" | "merged" | "blocked" | "failed"
  commits: number
  new?: boolean
  sets_upstream?: boolean
  reason?: string
  notes?: string[]
}

/** A push, or the plan of one: core.PushResult. */
export interface PushResult {
  package: string
  session: string
  members: MemberPush[]
}

/** What a directory turned out to hold. */
export type StatusSnapshot =
  /** No session: the plugin has nothing to show. */
  | { kind: "outside" }
  /** A session whose state cannot be read, and vmono's reason. */
  | { kind: "unreadable"; message: string }
  | { kind: "session"; session: SessionStatus }

/** What the `status` RPC method returns: a snapshot and when it was read. */
export type StatusResult = StatusSnapshot & {
  /** Milliseconds since the Unix epoch. */
  refreshedAt: number
}

/**
 * Reads what `vmono hook status` prints. Returns undefined for anything else,
 * such as the help text a vmono without that command prints.
 */
export function parseStatus(stdout: string): StatusSnapshot | undefined {
  let value: unknown
  try {
    value = JSON.parse(stdout)
  } catch {
    return undefined
  }
  if (typeof value !== "object" || value === null || Array.isArray(value)) return undefined
  const fields = value as Record<string, unknown>
  if (typeof fields.error === "string") return { kind: "unreadable", message: fields.error }
  if (Object.keys(fields).length === 0) return { kind: "outside" }
  const isSession =
    typeof fields.package === "string" && typeof fields.session === "string" && Array.isArray(fields.members)
  return isSession ? { kind: "session", session: value as SessionStatus } : undefined
}

/** What the terminal knows about one directory. */
export type View =
  | StatusResult
  /** The state of a session could not be fetched; the server says why. */
  | { kind: "failed"; message: string }

/** How much attention a summary asks for, named after OpenCode's theme colors. */
export type Tone = "error" | "warning" | "info" | "success" | "muted"

/** One line about a session. */
export interface Summary {
  text: string
  tone: Tone
}

/** The footer holds one line, so only the most pressing things are named. */
const footerItems = 2

/**
 * Says how a session stands in a few words: its name, then the most pressing
 * things about it. In order, those are members that are missing or cannot be
 * read, rebases under way, uncommitted files, members whose branch cannot
 * simply be pushed, and commits waiting to be. Only a session with none of
 * these is called pushed or merged. The tone is that of the first thing named.
 */
export function summarize(session: SessionStatus): Summary {
  const active = session.members.filter((m) => m.mode === "active")
  const items: Summary[] = []
  const add = (count: number, label: string, tone: Tone) => {
    if (count > 0) items.push({ text: `${count} ${label}`, tone })
  }
  const total = (members: MemberStatus[], of: (m: MemberStatus) => number) =>
    members.reduce((sum, m) => sum + of(m), 0)
  const publishing = (publish: Publish) => active.filter((m) => m.publish === publish).length

  add(session.members.filter((m) => m.missing).length, "missing", "error")
  add(session.members.filter((m) => !m.missing && m.error).length, "unreadable", "error")
  add(session.members.filter((m) => m.rebasing).length, "rebasing", "warning")
  add(total(session.members, (m) => m.dirty + m.untracked), "dirty", "info")
  add(publishing("diverged"), "diverged", "warning")
  add(publishing("behind"), "behind", "warning")
  add(publishing("remote-deleted"), "remote deleted", "warning")
  add(
    total(active, (m) => (m.publish === "unpushed" ? m.unpushed : m.publish === "unpublished" ? m.own_commits : 0)),
    "to push",
    "info",
  )

  if (items.length === 0) {
    const done = session.state === "pushed" || session.state === "merged"
    items.push(done ? { text: session.state!, tone: "success" } : { text: "no changes", tone: "muted" })
  }
  const named = items.slice(0, footerItems)
  return {
    text: [`vmono ${session.session}`, ...named.map((item) => item.text)].join(" · "),
    tone: named[0].tone,
  }
}

/** The footer's line for a directory, or nothing where the plugin should not show. */
export function footerSummary(view: View | undefined): Summary | undefined {
  switch (view?.kind) {
    case "session":
      return summarize(view.session)
    case "unreadable":
      return { text: "vmono: session unreadable", tone: "error" }
    case "failed":
      return { text: "vmono unavailable", tone: "error" }
    default:
      return undefined
  }
}
