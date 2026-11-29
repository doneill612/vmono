/**
 * The terminal half of vmono's OpenCode plugin. It starts no process: all it
 * knows comes from the server half over RPC, about whichever directory is on
 * screen.
 */
import { Plugin } from "@opencode/plugin/tui"
import type { Context } from "@opencode/plugin/tui/context"
import { createEffect, createMemo, Show, untrack } from "solid-js"
import {
  footerSummary,
  type Line,
  type PushDone,
  type PushResult,
  type PushReview,
  type StatusResult,
  type View,
} from "./model.ts"
import { recordNote } from "./note.ts"
import { StatusPanel, statusPanel } from "./panel.tsx"
import { PushDialog } from "./push-dialog.tsx"
import { branches, pushLines, readyCount, resultSummary, reviewSummary, showReview } from "./review.ts"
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

/**
 * Runs the note flow for the session in a directory. `sessionID` is the
 * OpenCode session on screen, if any, and `text` what followed the command.
 */
type AddNote = (directory: string, sessionID: string | undefined, text?: string) => Promise<void>

/**
 * Shows what pushing the session in a directory would do, from which it can be
 * confirmed. `sessionID` is the OpenCode session on screen, if any.
 */
type ReviewPush = (directory: string, sessionID: string | undefined) => Promise<void>

/**
 * The plugin's commands, which OpenCode takes from a component, so this one
 * renders nothing and lives as long as the app does. They are offered only
 * where the directory on screen is in a vmono session, which it reads for
 * itself, whether or not a footer is showing.
 */
function Commands(props: {
  context: Context
  store: ViewStore
  refresh: (directory: string) => Promise<void>
  addNote: AddNote
  reviewPush: ReviewPush
}) {
  const sessionID = () => {
    const route = props.context.ui.router.current()
    return route.type === "session" ? route.sessionID : undefined
  }
  const directory = createMemo(() => {
    if (props.context.ui.router.current().type === "plugin") return undefined
    return directoryOf(props.context, sessionID())
  })
  createEffect(() => {
    const current = directory()
    if (current) untrack(() => void props.refresh(current))
  })
  const viewOnScreen = () => {
    const current = directory()
    return current ? props.store.get(current) : undefined
  }
  const inVmonoSession = () => {
    const kind = viewOnScreen()?.kind
    return kind !== undefined && kind !== "outside"
  }
  const openStatus = () => {
    if (props.context.ui.panel.open(statusPanel)) return
    props.context.ui.toast.show({
      message: "vmono status opens beside a conversation. Send a first message, then try again.",
      variant: "info",
    })
  }

  // OpenCode redoes the layer when what this reads changes, so availability is
  // given as a value worked out here.
  props.context.keymap.layer(() => ({
    mode: "global",
    commands: [
      {
        id: "vmono.status",
        title: "Vmono: Session status",
        group: "vmono",
        palette: true,
        slash: { name: "vmono-status" },
        enabled: inVmonoSession(),
        run: openStatus,
      },
      {
        id: "vmono.note",
        title: "Vmono: Add package note",
        group: "vmono",
        palette: true,
        slash: { name: "vmono-note", arguments: true },
        enabled: viewOnScreen()?.kind === "session",
        run: (text) => {
          const current = directory()
          if (current) void props.addNote(current, sessionID(), text)
        },
      },
      {
        id: "vmono.push",
        title: "Vmono: Review and push",
        group: "vmono",
        palette: true,
        slash: { name: "vmono-push" },
        enabled: viewOnScreen()?.kind === "session",
        run: () => {
          const current = directory()
          if (current) void props.reviewPush(current, sessionID())
        },
      },
    ],
  }))
  return null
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

    const addNote: AddNote = async (directory, sessionID, text) => {
      const view = store.get(directory)
      if (view?.kind !== "session") return
      await recordNote({
        dialog: context.ui.dialog,
        toast: context.ui.toast,
        packageName: view.session.package,
        text,
        busy: () => sessionID !== undefined && context.data.session.status(sessionID) === "running",
        save: (note) => vmono.addNote({ text: note }, { location: { directory } }),
      })
    }

    const showPush = (title: string, result: PushResult, summary: Line[], onConfirm?: () => void) => {
      const hint = onConfirm ? `enter push ${branches(readyCount(result))} · esc close` : "esc close"
      context.ui.dialog.show(() => (
        <PushDialog
          context={context}
          title={`${title}: ${result.package} / ${result.session}`}
          members={pushLines(result)}
          summary={summary}
          hint={hint}
          onConfirm={onConfirm}
        />
      ))
      context.ui.dialog.set({ size: "large" })
    }
    const reviewPush: ReviewPush = (directory, sessionID) =>
      showReview({
        toast: context.ui.toast,
        confirm: (options) => context.ui.dialog.confirm(options),
        busy: () => sessionID !== undefined && context.data.session.status(sessionID) === "running",
        fetch: async () => (await vmono.reviewPush({}, { location: { directory } })) as PushReview,
        push: async (token) => (await vmono.push({ token }, { location: { directory } })) as PushDone,
        show: ({ review }, onPush) => showPush("Push review", review, reviewSummary(review), onPush),
        showResult: (done) => showPush("Push results", done.result, resultSummary(done)),
      })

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
          <StatusPanel
            context={context}
            input={input}
            store={store}
            refresh={refresh}
            addNote={addNote}
            reviewPush={reviewPush}
          />
        </Show>
      ),
    })
    const removeCommands = context.ui.slot({
      append: "app",
      render: () => (
        <Commands context={context} store={store} refresh={refresh} addNote={addNote} reviewPush={reviewPush} />
      ),
    })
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
      removeCommands()
      removePanel()
      removeFooter()
    }
  },
})
