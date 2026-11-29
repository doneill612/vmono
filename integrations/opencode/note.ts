/**
 * The terminal half's flow for recording a package note: ask for the text if
 * none was given, confirm, record it and say how that went.
 */
import type { Dialog, Toast } from "@opencode/plugin/tui/context"

export interface NoteFlow {
  dialog: Pick<Dialog, "prompt" | "confirm">
  toast: Toast
  packageName: string
  /** The note typed after the command, if any. */
  text?: string
  /** Whether the agent is working, when actions that change things wait. */
  busy: () => boolean
  save: (text: string) => Promise<unknown>
}

/**
 * Records a note only once the user has confirmed it. Closing either dialog,
 * or leaving the note empty, records nothing. It never rejects.
 */
export async function recordNote({ dialog, toast, packageName, text, busy, save }: NoteFlow): Promise<void> {
  const waiting = () => {
    if (!busy()) return false
    toast.show({ message: "The agent is working. Add the note once it has finished.", variant: "warning" })
    return true
  }
  if (waiting()) return

  let note = text?.trim()
  if (!note) {
    const answer = await dialog.prompt({
      title: `Note for ${packageName}`,
      description: "Every session of this package reads its notes.",
      placeholder: "What should every future session know?",
    })
    note = answer?.trim()
  }
  if (!note) return

  const confirmed = await dialog.confirm({
    title: "Record package note?",
    message: `Record this note for every current and future session of ${packageName}?\n\n${note}`,
    label: { confirm: "Record" },
  })
  if (!confirmed || waiting()) return

  try {
    await save(note)
    toast.show({ message: `Note recorded for ${packageName}.`, variant: "success" })
  } catch (error) {
    // OpenCode rejects with a plain object carrying the server's message.
    const message = (error as { message?: string } | undefined)?.message ?? String(error)
    toast.show({ title: "The note was not recorded", message, variant: "error" })
  }
}
