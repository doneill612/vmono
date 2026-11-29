/**
 * The session panel: every member's state, beside the conversation.
 */
import type { Context, PanelInput } from "@opencode/plugin/tui/context"
import { createEffect, createMemo, For, Match, onMount, Show, Switch, untrack } from "solid-js"
import { memberLines, nextStep, progressLabel, type SessionStatus, type View } from "./model.ts"
import { colorOf, directoryOf } from "./screen.ts"
import type { ViewStore } from "./tracker.ts"

/** The panel's name in OpenCode's session panel slot. */
export const statusPanel = "vmono.status"

/** The columns the panel's own padding takes. */
const padding = 2

/** A session's heading, its members and what to do next. */
function Session(props: { context: Context; session: SessionStatus; refreshedAt: number; width: number }) {
  const lines = createMemo(() => memberLines(props.session, props.width))
  return (
    <box flexDirection="column">
      <box flexDirection="row" flexWrap="wrap" justifyContent="space-between">
        <text fg={colorOf(props.context, "base")}>
          <b>
            {props.session.package} / {props.session.session}
          </b>
        </text>
        <text fg={colorOf(props.context, "muted")}>{props.session.branch}</text>
      </box>
      <text fg={colorOf(props.context, "muted")}>
        {progressLabel(props.session)} · remote state as of last fetch · refreshed{" "}
        {new Date(props.refreshedAt).toLocaleTimeString()}
      </text>
      <box flexDirection="column" marginTop={1}>
        <For each={lines()}>
          {(line) => <text fg={colorOf(props.context, line.tone)}>{line.text}</text>}
        </For>
      </box>
      <Show when={nextStep(props.session)}>
        {(step) => (
          <box marginTop={1}>
            <text fg={colorOf(props.context, "success")}>{step()}</text>
          </box>
        )}
      </Show>
    </box>
  )
}

/**
 * The panel's content. It takes focus when opened, reads the state afresh, and
 * binds its keys only while focused.
 */
export function StatusPanel(props: {
  context: Context
  input: PanelInput
  store: ViewStore
  refresh: (directory: string) => Promise<void>
  addNote: (directory: string, sessionID: string) => Promise<void>
  reviewPush: (directory: string, sessionID: string) => Promise<void>
}) {
  const directory = createMemo(() => directoryOf(props.context, props.input.sessionID))
  const view = createMemo(() => {
    const current = directory()
    return current ? props.store.get(current) : undefined
  })
  const as = <Kind extends View["kind"]>(kind: Kind) => {
    const current = view()
    return current?.kind === kind ? (current as Extract<View, { kind: Kind }>) : undefined
  }
  const refresh = () => {
    const current = directory()
    if (current) void props.refresh(current)
  }

  const addNote = () => {
    const current = directory()
    if (current) void props.addNote(current, props.input.sessionID)
  }

  const reviewPush = () => {
    const current = directory()
    if (current) void props.reviewPush(current, props.input.sessionID)
  }

  createEffect(() => {
    directory()
    untrack(refresh)
  })
  onMount(() => props.input.focus())
  // The layer keeps to the default input mode, so that the keys go to a dialog
  // opened over the panel rather than to these commands.
  props.context.keymap.layer(() => ({
    priority: 1,
    enabled: props.input.focused,
    commands: [
      { title: "Refresh vmono status", bind: "r", run: refresh },
      { title: "Review push", bind: "p", run: reviewPush },
      { title: "Add package note", bind: "n", run: addNote },
      { title: "Toggle full screen", bind: "f", run: () => props.input.toggleFullscreen() },
      { title: "Close vmono status", bind: "escape", run: () => props.input.close() },
    ],
  }))

  return (
    <box flexDirection="column" flexGrow={1} paddingLeft={1} paddingRight={1}>
      <scrollbox flexGrow={1}>
        <Switch fallback={<text fg={colorOf(props.context, "muted")}>Reading the session…</text>}>
          <Match when={as("session")}>
            {(current) => (
              <Session
                context={props.context}
                session={current().session}
                refreshedAt={current().refreshedAt}
                width={props.input.width - padding}
              />
            )}
          </Match>
          <Match when={as("unreadable")}>
            {(current) => (
              <text fg={colorOf(props.context, "error")}>This session cannot be read: {current().message}</text>
            )}
          </Match>
          <Match when={as("failed")}>
            {(current) => (
              <box flexDirection="column">
                <text fg={colorOf(props.context, "error")}>vmono is unavailable: {current().message}</text>
                <text fg={colorOf(props.context, "muted")}>
                  Check that vmono is installed, up to date and on the PATH of the OpenCode server, then press r.
                </text>
              </box>
            )}
          </Match>
          <Match when={as("outside")}>
            <text fg={colorOf(props.context, "muted")}>This directory is not in a vmono session.</text>
          </Match>
        </Switch>
      </scrollbox>
      <text fg={colorOf(props.context, "muted")}>r refresh · p push · n note · f full screen · esc close</text>
    </box>
  )
}
