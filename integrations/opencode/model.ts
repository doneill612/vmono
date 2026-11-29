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
  /** The commit at the tip of the branch when the push was planned. */
  head?: string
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

/** A line of the panel's member table. */
export interface Line {
  text: string
  /** "base" is ordinary text. */
  tone: Tone | "base"
}

/** One member as the panel words it. */
interface Row {
  name: string
  mode: "active" | "read-only"
  /** The state of its worktree, or for a clean reference member, what it is checked out at. */
  worktree: string
  /** How far its branch is from published and merged, in full and without remote details. */
  published: string
  brief: string
  tone: Tone | "base"
  /** Why it cannot be read, shown on a line of its own. */
  detail?: string
  /** Rows sort by this: members in trouble, then active ones, then the rest. */
  rank: number
}

const nothing = "—"

const commits = (count: number) => (count === 1 ? "1 commit" : `${count} commits`)

/** An active member's publication in full and in brief. */
function publication(m: MemberStatus): [string, string] {
  switch (m.publish) {
    case "empty":
      return ["no commits yet", "no commits"]
    case "unpublished":
      return [`${commits(m.own_commits)}, not pushed`, `${m.own_commits} to push`]
    case "unpushed":
      return [`${m.unpushed} to push to ${m.remote_branch}`, `${m.unpushed} to push`]
    case "pushed":
      return [`pushed to ${m.remote_branch}`, "pushed"]
    case "behind":
      return [`${m.unpulled} behind ${m.remote_branch}`, `${m.unpulled} behind`]
    case "diverged":
      return [`diverged from ${m.remote_branch} (${m.unpushed} ahead, ${m.unpulled} behind)`, "diverged"]
    case "merged":
      return [`merged (${m.merged_by}) into ${m.merged_into}`, "merged"]
    case "remote-deleted":
      return [`${m.remote_branch} was deleted`, "remote deleted"]
    default:
      return [nothing, nothing]
  }
}

function describe(m: MemberStatus): Row {
  const mode = m.mode === "active" ? "active" : "read-only"
  const base = { name: m.name, mode, published: nothing, brief: nothing } as const
  if (m.missing || m.error) {
    return { ...base, worktree: m.missing ? "missing" : "error", detail: m.error, tone: "error", rank: 0 }
  }

  const changes = [m.dirty && `${m.dirty} modified`, m.untracked && `${m.untracked} untracked`].filter(Boolean)
  const checkedOut = [m.ref, `@ ${m.head}`].filter(Boolean).join(" ")
  const state = changes.join(", ") || (mode === "active" ? "clean" : checkedOut)
  const [published, brief] = mode === "active" ? publication(m) : [nothing, nothing]
  const behind = m.publish === "behind" || m.publish === "diverged" || m.publish === "remote-deleted"
  return {
    ...base,
    worktree: m.rebasing ? ["rebasing", ...changes].join(", ") : state,
    published,
    brief,
    tone: m.rebasing || behind ? "warning" : changes.length ? "info" : mode === "active" ? "base" : "muted",
    rank: m.rebasing ? 0 : mode === "active" ? 1 : 2,
  }
}

type Column = "name" | "mode" | "worktree" | "published" | "brief"

const headings: Record<Column, string> = {
  name: "MEMBER",
  mode: "MODE",
  worktree: "WORKTREE",
  published: "PUBLISHED",
  brief: "PUBLISHED",
}

/** The table's columns from the fullest layout to the leanest. */
const layouts: Column[][] = [
  ["name", "mode", "worktree", "published"],
  ["name", "worktree", "brief"],
]

const detailLines = (row: Row): Line[] => (row.detail ? [{ text: `  ${row.detail}`, tone: "error" }] : [])

function table(rows: Row[], columns: Column[]): Line[] {
  const widths = columns.map((c) => Math.max(headings[c].length, ...rows.map((row) => row[c].length)))
  const join = (cells: string[]) =>
    cells
      .map((cell, i) => cell.padEnd(widths[i]))
      .join("  ")
      .trimEnd()
  return [
    { text: join(columns.map((c) => headings[c])), tone: "muted" },
    ...rows.flatMap((row) => [{ text: join(columns.map((c) => row[c])), tone: row.tone }, ...detailLines(row)]),
  ]
}

/** Two lines a member, for a panel too narrow for any table. */
function stacked(rows: Row[]): Line[] {
  return rows.flatMap((row): Line[] => [
    { text: row.mode === "active" ? row.name : `${row.name} (${row.mode})`, tone: row.tone },
    { text: `  ${[row.worktree, row.brief].filter((cell) => cell !== nothing).join(" · ")}`, tone: row.tone },
    ...detailLines(row),
  ])
}

/**
 * Lays the members out in the given number of columns: the fullest table that
 * fits, which drops the mode and the remote details before anything else, or
 * two lines a member when none does. Member names and states are never cut.
 * Members that are missing, unreadable or rebasing come first, and read-only
 * members, which are drawn faded, come last.
 */
export function memberLines(session: SessionStatus, width: number): Line[] {
  const rows = session.members.map(describe).sort((a, b) => a.rank - b.rank)
  for (const columns of layouts) {
    const lines = table(rows, columns)
    // A detail line may wrap, so it does not decide the layout.
    if (lines.every((line) => line.text.length <= width || line.text.startsWith("  "))) return lines
  }
  return stacked(rows)
}

/** How far the session's work has got, such as "merged (squash)". */
export function progressLabel(session: SessionStatus): string {
  let label = session.state === "in-progress" ? "in progress" : (session.state ?? "")
  if (session.state === "merged" && session.merged_by?.length) label += ` (${session.merged_by.join(", ")})`
  if (session.remote_deleted?.length) label += ", remote branch deleted"
  return label
}

/**
 * What to do next with a session that looks finished. The plugin cannot remove
 * it, since OpenCode is working inside it, so this points elsewhere.
 */
export function nextStep(session: SessionStatus): string | undefined {
  const remove = "remove this session from the vmono TUI, outside OpenCode, and start a new one for more work."
  if (session.state === "merged") return `Everything has been merged: ${remove}`
  if (session.remote_deleted?.length) {
    const members = session.remote_deleted.join(", ")
    return `The remote branch of ${members} was deleted, probably because its pull request was merged. If it was, ${remove}`
  }
  return undefined
}

/** What the `reviewPush` RPC method returns. */
export interface PushReview {
  review: PushResult
  /** Milliseconds since the Unix epoch. */
  reviewedAt: number
  /** Stands for this review when pushing. Absent when nothing can be pushed. */
  token?: string
}

/** Reads what `vmono session review --json` and `push --json` print. */
export function parsePushResult(stdout: string): PushResult | undefined {
  let value: unknown
  try {
    value = JSON.parse(stdout)
  } catch {
    return undefined
  }
  const result = value as Partial<PushResult> | null
  const valid =
    typeof result?.package === "string" &&
    typeof result.session === "string" &&
    Array.isArray(result.members) &&
    result.members.every((m) => typeof m?.name === "string" && typeof m.status === "string")
  return valid ? (result as PushResult) : undefined
}

/** The message of whatever was thrown. OpenCode rejects RPC calls with plain objects. */
export function messageOf(error: unknown): string {
  return (error as { message?: string } | undefined)?.message ?? String(error)
}

/** What the `push` RPC method returns. */
export interface PushDone {
  /** What became of each member. */
  result: PushResult
  /** 0 when all went well, 1 when git refused a member, 2 when one was blocked. */
  exitCode: number
  /** The end of what vmono said on the way, when it did not exit with 0. */
  message?: string
}
