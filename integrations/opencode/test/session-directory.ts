import { mkdirSync, mkdtempSync, writeFileSync } from "node:fs"
import { tmpdir } from "node:os"
import path from "node:path"

/** Makes a new directory that looks like a vmono session, and returns it. */
export function sessionDirectory(): string {
  const dir = mkdtempSync(path.join(tmpdir(), "vmono-session-"))
  mkdirSync(path.join(dir, ".vmono"))
  writeFileSync(path.join(dir, ".vmono", "session.toml"), "")
  return dir
}
