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
