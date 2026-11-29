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
