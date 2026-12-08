// The hooks every session gets, which live with the code that writes them.
import { Plugin } from "@opencode/plugin"
import assert from "node:assert/strict"
import { test } from "node:test"
import openCode, { createPlugin, reportFor } from "../../../internal/render/plugins/opencode-conversations.ts"
import { createExtension, type Report } from "../../../internal/render/plugins/pi-conversations.ts"

/** Type-checks that the OpenCode plugin is one OpenCode would take. */
export const accepted: Parameters<typeof Plugin.define>[0] = openCode

test("OpenCode reports a new conversation of its own directory only", () => {
  const created = { sessionID: "ses_1", title: "t", location: { directory: "/s" } }
  assert.deepEqual(reportFor("/s", "session.created", created), { session_id: "ses_1", source: "new", title: "t" })
  assert.equal(reportFor("/other", "session.created", created), undefined)
  assert.equal(reportFor("/s", "session.created", { ...created, parentID: "ses_0" }), undefined)
  assert.equal(reportFor("/s", "session.deleted", created), undefined)
  assert.equal(reportFor("/s", "server.connected", undefined), undefined)
  assert.deepEqual(reportFor("/s", "session.renamed", { sessionID: "ses_1", title: "u" }), {
    session_id: "ses_1",
    source: "touch",
    title: "u",
  })
})

test("OpenCode plugin tells vmono of what it hears", async () => {
  const told: string[] = []
  const done = Promise.withResolvers<void>()
  const stop = createPlugin(async (directory, report) => {
    told.push(`${directory} ${report.source} ${report.session_id}`)
    if (told.length === 2) done.resolve()
  }).setup({
    location: { directory: "/s" },
    event: {
      async *subscribe() {
        yield { type: "session.created", data: { sessionID: "ses_1", location: { directory: "/s" } } }
        yield { type: "session.execution.succeeded", data: { sessionID: "ses_1" } }
      },
    },
  })
  await done.promise
  stop()
  assert.deepEqual(told, ["/s new ses_1", "/s touch ses_1"])
})

test("Pi reports saved conversations", () => {
  const told: [string, Report][] = []
  const handlers = new Map<string, (event: { reason?: string }, ctx: never) => void>()
  createExtension((cwd, report) => told.push([cwd, report]))({
    on: (event, handler) => handlers.set(event, handler as never),
  })
  const context = (file: string | undefined) =>
    ({
      cwd: "/s",
      sessionManager: { getSessionId: () => "abc", getSessionFile: () => file, getSessionName: () => undefined },
    }) as never
  handlers.get("session_start")!({ reason: "new" }, context(undefined))
  handlers.get("session_start")!({ reason: "new" }, context("/f"))
  handlers.get("session_info_changed")!({}, context("/f"))
  assert.deepEqual(
    told.map(([cwd, r]) => [cwd, r.session_id, r.transcript_path, r.source]),
    [
      ["/s", "abc", "/f", "new"],
      ["/s", "abc", "/f", "touch"],
    ],
  )
})
