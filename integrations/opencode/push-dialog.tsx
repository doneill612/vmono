/**
 * The dialog that shows a push, planned or done.
 */
import type { Context } from "@opencode/plugin/tui/context"
import { For } from "solid-js"
import type { Line } from "./model.ts"
import { colorOf } from "./screen.ts"

export function PushDialog(props: {
  context: Context
  title: string
  members: Line[]
  summary: Line[]
  /** The keys that do something here. */
  hint: string
}) {
  const lines = (shown: () => Line[]) => (
    <box flexDirection="column" marginTop={1}>
      <For each={shown()}>{(line) => <text fg={colorOf(props.context, line.tone)}>{line.text}</text>}</For>
    </box>
  )
  return (
    <box flexDirection="column" paddingLeft={2} paddingRight={2} paddingBottom={1}>
      <text fg={colorOf(props.context, "base")}>
        <b>{props.title}</b>
      </text>
      {lines(() => props.members)}
      {lines(() => props.summary)}
      <box marginTop={1}>
        <text fg={colorOf(props.context, "muted")}>{props.hint}</text>
      </box>
    </box>
  )
}
