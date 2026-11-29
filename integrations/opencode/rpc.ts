/**
 * The contract between the two halves of the plugin. The server half runs
 * vmono; the terminal half only calls these methods, so a terminal connected to
 * a remote OpenCode server acts on the session over there.
 *
 * The schemas are JSON Schema, which needs nothing installed beside OpenCode.
 * They carry no TypeScript types, so the types of what crosses the boundary are
 * in model.ts and each side applies them.
 */
import { Rpc } from "@opencode/plugin/rpc"

const object = { type: "object" } as const

export const Vmono = Rpc.define({
  id: "vmono",
  methods: {
    /** The session in the called location: a StatusResult. */
    status: {
      input: { type: "object", properties: {}, additionalProperties: false },
      output: {
        type: "object",
        properties: {
          kind: { type: "string", enum: ["outside", "unreadable", "session"] },
          refreshedAt: { type: "number" },
          message: { type: "string" },
          session: object,
        },
        required: ["kind", "refreshedAt"],
      },
      errors: {
        /** vmono could not be started on the server. */
        unavailable: object,
        /** vmono printed something this plugin cannot read, as an older version does. */
        invalid_output: object,
        /** vmono started and did not finish properly. */
        command_failed: object,
      },
    },
    /** Records a note on the package of the session in the called location. */
    addNote: {
      input: {
        type: "object",
        properties: { text: { type: "string" } },
        required: ["text"],
        additionalProperties: false,
      },
      output: object,
      errors: {
        empty_note: object,
        not_in_session: object,
        unavailable: object,
        command_failed: object,
      },
    },
    /** What pushing the session in the called location would do: a PushReview. */
    reviewPush: {
      input: {
        type: "object",
        properties: { members: { type: "array", items: { type: "string" } } },
        additionalProperties: false,
      },
      output: {
        type: "object",
        properties: { review: object, reviewedAt: { type: "number" }, token: { type: "string" } },
        required: ["review", "reviewedAt"],
      },
      errors: {
        invalid_input: object,
        not_in_session: object,
        unavailable: object,
        invalid_output: object,
        command_failed: object,
      },
    },
    /**
     * Pushes what was reviewed under a token: a PushDone. A `plan_changed`
     * error carries the replacement PushReview.
     */
    push: {
      input: {
        type: "object",
        properties: { token: { type: "string" } },
        required: ["token"],
        additionalProperties: false,
      },
      output: {
        type: "object",
        properties: { result: object, exitCode: { type: "number" }, message: { type: "string" } },
        required: ["result", "exitCode"],
      },
      errors: {
        invalid_input: object,
        expired_token: object,
        plan_changed: object,
        unavailable: object,
        invalid_output: object,
        command_failed: object,
      },
    },
  },
  events: {
    /** An action taken through this plugin changed the session or its package. */
    changed: {
      schema: {
        type: "object",
        properties: { reason: { type: "string", enum: ["note", "push"] } },
        required: ["reason"],
      },
    },
  },
})
