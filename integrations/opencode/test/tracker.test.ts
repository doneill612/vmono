import assert from "node:assert/strict"
import { test } from "node:test"
import type { StatusResult, View } from "../model.ts"
import { createTracker } from "../tracker.ts"

/** A tracker whose fetches finish when the test says. */
function controlled() {
  const fetches: PromiseWithResolvers<StatusResult>[] = []
  const views = new Map<string, View>()
  const refresh = createTracker(
    () => {
      const pending = Promise.withResolvers<StatusResult>()
      fetches.push(pending)
      return pending.promise
    },
    { get: (d) => views.get(d), set: (d, v) => void views.set(d, v) },
  )
  return { fetches, views, refresh }
}

const outside = (refreshedAt: number): StatusResult => ({ kind: "outside", refreshedAt })
const unreadable = (refreshedAt: number): StatusResult => ({ kind: "unreadable", message: "x", refreshedAt })

test("keeps only the latest request's answer", async () => {
  const { fetches, views, refresh } = controlled()
  const first = refresh("/a")
  const second = refresh("/a")
  fetches[1].resolve(outside(2))
  await second
  fetches[0].resolve(outside(1))
  await first
  assert.deepEqual(views.get("/a"), outside(2))

  const third = refresh("/a")
  const fourth = refresh("/a")
  fetches[2].reject({ type: "unavailable", message: "stale" })
  fetches[3].resolve(outside(4))
  await Promise.all([third, fourth])
  assert.deepEqual(views.get("/a"), outside(4))
})

test("shows an error the server declares", async () => {
  const { fetches, views, refresh } = controlled()
  const pending = refresh("/a")
  fetches[0].reject({ type: "invalid_output", message: "update vmono" })
  await pending
  assert.deepEqual(views.get("/a"), { kind: "failed", message: "update vmono" })
})

test("shows any other error only where a session was known", async () => {
  const { fetches, views, refresh } = controlled()
  const unknown = refresh("/a")
  fetches[0].reject({ type: "rpc.unavailable", message: "no server half" })
  await unknown
  assert.equal(views.has("/a"), false)

  for (const [before, shows] of [[outside(0), false], [unreadable(0), true]] as const) {
    views.set("/a", before)
    const pending = refresh("/a")
    fetches.at(-1)!.reject(new Error("connection lost"))
    await pending
    assert.deepEqual(views.get("/a"), shows ? { kind: "failed", message: "connection lost" } : before)
  }
})
