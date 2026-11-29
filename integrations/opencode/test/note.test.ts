import assert from "node:assert/strict"
import { test } from "node:test"
import { recordNote, type NoteFlow } from "../note.ts"

/** Runs the flow with scripted answers, collecting what it did. */
async function flow(
  options: Partial<NoteFlow> & { typed?: string; confirmed?: boolean; failure?: unknown; running?: boolean[] } = {},
) {
  const saved: string[] = []
  const asked: string[] = []
  const toasts: string[] = []
  const running = [...(options.running ?? [])]
  await recordNote({
    dialog: {
      prompt: async () => {
        asked.push("prompt")
        return options.typed
      },
      confirm: async ({ message }) => {
        asked.push(message)
        return options.confirmed
      },
    },
    toast: { show: (toast) => void toasts.push(`${toast.variant}: ${toast.message}`) },
    packageName: "payments",
    text: options.text,
    busy: () => running.shift() ?? false,
    save: async (text) => {
      if (options.failure) throw options.failure
      saved.push(text)
    },
  })
  return { saved, asked, toasts }
}

test("confirms a note given with the command, then records it", async () => {
  const result = await flow({ text: " freeze v3 ", confirmed: true })
  assert.deepEqual(result.saved, ["freeze v3"])
  assert.deepEqual(result.asked, [
    "Record this note for every current and future session of payments?\n\nfreeze v3",
  ])
  assert.deepEqual(result.toasts, ["success: Note recorded for payments."])
})

test("asks for the text when the command had none", async () => {
  const result = await flow({ text: "", typed: "from the dialog", confirmed: true })
  assert.deepEqual(result.saved, ["from the dialog"])
  assert.equal(result.asked[0], "prompt")
})

test("records nothing when either dialog is closed or the note is empty", async () => {
  for (const options of [{ typed: undefined }, { typed: "   " }, { text: "x" }, { text: "x", confirmed: false }]) {
    const result = await flow(options)
    assert.deepEqual(result.saved, [], JSON.stringify(options))
    assert.deepEqual(result.toasts, [])
  }
})

test("waits for the agent, whether it is working at the start or by the end", async () => {
  const early = await flow({ text: "x", confirmed: true, running: [true] })
  assert.deepEqual([early.saved, early.asked], [[], []])
  const late = await flow({ text: "x", confirmed: true, running: [false, true] })
  assert.deepEqual(late.saved, [])
  assert.match(late.toasts[0], /^warning: /)
})

test("says why the server did not record it", async () => {
  const result = await flow({ text: "x", confirmed: true, failure: { type: "command_failed", message: "refused" } })
  assert.deepEqual(result.toasts, ["error: refused"])
})
