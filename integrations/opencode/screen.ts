/**
 * What both of the terminal half's views read from OpenCode.
 */
import type { Context } from "@opencode/plugin/tui/context"
import type { Line } from "./model.ts"

/** The directory an OpenCode session works in, or else the one on screen. */
export function directoryOf(context: Context, sessionID: string | undefined): string | undefined {
  const session = sessionID ? context.data.session.get(sessionID) : undefined
  return (session?.location ?? context.location ?? context.data.location.default())?.directory
}

/** The theme's color for a tone. */
export function colorOf(context: Context, tone: Line["tone"]) {
  if (tone === "base" || tone === "muted") return context.theme.text[tone]
  return context.theme.text.feedback[tone].base
}
