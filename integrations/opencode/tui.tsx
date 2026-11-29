/**
 * The terminal half of vmono's OpenCode plugin. It starts no process: all it
 * knows comes from the server half over RPC, about whichever directory is on
 * screen.
 */
import { Plugin } from "@opencode/plugin/tui"
import type { Context } from "@opencode/plugin/tui/context"
import { createEffect, createMemo, Show, untrack } from "solid-js"
import { footerSummary, type StatusResult, type View } from "./model.ts"
import { StatusPanel, statusPanel } from "./panel.tsx"
import { Vmono } from "./rpc.ts"
import { colorOf, directoryOf } from "./screen.ts"
import { createTracker, type ViewStore } from "./tracker.ts"

/**
 * The composer footer's line about the session. It renders nothing outside a
 * vmono session, and fetches the state when the directory it is for changes.
 */
function FooterStatus(props: {
  context: Context
  sessionID?: string
  store: ViewStore
  refresh: (directory: string) => Promise<void>
}) {
  const directory = createMemo(() => directoryOf(props.context, props.sessionID))
  createEffect(() => {
    const current = directory()
    if (current) untrack(() => void props.refresh(current))
  })
  const summary = createMemo(() => {
    const current = directory()
    return current ? footerSummary(props.store.get(current)) : undefined
  })
  return (
    <Show when={summary()}>
      {(line) => (
        <text fg={colorOf(props.context, line().tone)} wrapMode="none">
          {line().text}
        </text>
      )}
    </Show>
  )
}

export default Plugin.define({
  id: "vmono.tui",
  setup(context) {
    const vmono = context.client.rpc(Vmono)
    // Held in memory only: git state is read fresh rather than saved.
    const [state, update] = context.storage.memory<{ views: Record<string, View> }>("status", {
      initial: { views: {} },
    })
    const store: ViewStore = {
      get: (directory) => state.views[directory],
      set: (directory, view) => update((draft) => void (draft.views[directory] = view)),
    }
    const refresh = createTracker(
      async (directory) => (await vmono.status({}, { location: { directory } })) as StatusResult,
      store,
    )
    /** Refreshes a directory only if something has asked about it before. */
    const refreshKnown = (directory: string | undefined) => {
      if (directory && store.get(directory)) void refresh(directory)
    }

    const removeFooter = context.ui.slot({
      append: "prompt.footer.status",
      render: (input) => (
        <FooterStatus context={context} sessionID={input.sessionID} store={store} refresh={refresh} />
      ),
    })
    const removePanel = context.ui.slot({
      append: "session.panel",
      render: (input) => (
        <Show when={input.name === statusPanel}>
          <StatusPanel context={context} input={input} store={store} refresh={refresh} />
        </Show>
      ),
    })
    /** Whether the OpenCode session on screen is working in a vmono session. */
    const inVmonoSession = () => {
      const route = context.ui.router.current()
      if (route.type !== "session") return false
      const directory = directoryOf(context, route.sessionID)
      const kind = directory ? store.get(directory)?.kind : undefined
      return kind !== undefined && kind !== "outside"
    }
    context.keymap.layer(() => ({
      mode: "global",
      commands: [
        {
          id: "vmono.status",
          title: "Vmono: Session status",
          group: "vmono",
          palette: true,
          slash: { name: "vmono-status" },
          enabled: inVmonoSession,
          run: () => void context.ui.panel.open(statusPanel),
        },
      ],
    }))
    // There is no polling. The state is read again when the agent finishes and
    // when the plugin itself changes something.
    const stopExecutions = context.data.on("session.execution.succeeded", (event) => {
      refreshKnown(directoryOf(context, event.data.sessionID))
    })
    const stopChanges = vmono.events.on("changed", (event) => refreshKnown(event.location.directory))

    return () => {
      stopChanges()
      stopExecutions()
      context.ui.panel.close()
      removePanel()
      removeFooter()
    }
  },
})
