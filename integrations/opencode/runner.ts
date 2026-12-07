/**
 * The one place the plugin starts a process: it runs the vmono CLI.
 */
import { execFile } from "node:child_process"

/** What a vmono command that ran to completion left behind. */
export interface RunResult {
  /** The exit status. Non-zero is a result, not an error: several commands use it to refuse. */
  code: number
  stdout: string
  stderr: string
}

/**
 * Why a command produced no result:
 *
 * - `unavailable`: vmono could not be found or started;
 * - `timeout`: it ran longer than allowed and was stopped;
 * - `cancelled`: the caller's signal stopped it;
 * - `output_limit`: it printed more than allowed and was stopped;
 * - `failed`: anything else, such as being killed from outside.
 */
export type RunFailure = "unavailable" | "timeout" | "cancelled" | "output_limit" | "failed"

/** The error a {@link Runner} rejects with. */
export class RunError extends Error {
  readonly reason: RunFailure

  constructor(reason: RunFailure, message: string) {
    super(message)
    this.name = "RunError"
    this.reason = reason
  }
}

export interface RunOptions {
  /** The directory the command runs in, which decides the session it is about. */
  cwd: string
  signal?: AbortSignal
  timeoutMs?: number
  /** The most either stdout or stderr may hold. */
  maxOutputBytes?: number
}

/** Runs vmono with the given arguments. Tests substitute their own. */
export type Runner = (args: readonly string[], options: RunOptions) => Promise<RunResult>

const defaultTimeoutMs = 20_000
const defaultMaxOutputBytes = 1024 * 1024

/**
 * Variables vmono sets inside a harness it launches. OpenCode's server can
 * outlive that launch and serve other directories, where VMONO_ROOT would make
 * vmono report a session the directory is not in, and VMONO_AUTHOR would credit
 * the user's own notes to the agent. Without them vmono goes by the working
 * directory alone.
 */
const launchVariables = ["VMONO_PACKAGE", "VMONO_SESSION", "VMONO_ROOT", "VMONO_BRANCH", "VMONO_AUTHOR", "VMONO_HARNESS"]

/**
 * Returns a runner for the given executable. Arguments are passed as a list
 * and no shell is involved, so nothing in them is interpreted.
 */
export function createRunner(binary = "vmono", env: NodeJS.ProcessEnv = process.env): Runner {
  return (args, { cwd, signal, timeoutMs = defaultTimeoutMs, maxOutputBytes = defaultMaxOutputBytes }) =>
    new Promise((resolve, reject) => {
      const childEnv = { ...env }
      for (const name of launchVariables) delete childEnv[name]

      const timeout = AbortSignal.timeout(timeoutMs)
      const command = `${binary} ${args.join(" ")}`
      const failure = (error: Error & { code?: unknown }): RunError => {
        if (signal?.aborted) return new RunError("cancelled", `${command}: cancelled`)
        if (timeout.aborted) return new RunError("timeout", `${command}: timed out after ${timeoutMs}ms`)
        if (error.code === "ERR_CHILD_PROCESS_STDIO_MAXBUFFER") {
          return new RunError("output_limit", `${command}: printed more than ${maxOutputBytes} bytes`)
        }
        if (error.code === "ENOENT" || error.code === "EACCES") {
          return new RunError("unavailable", `${binary} could not be started: ${error.message}`)
        }
        return new RunError("failed", `${command}: ${error.message}`)
      }

      try {
        const child = execFile(
          binary,
          [...args],
          {
            cwd,
            env: childEnv,
            encoding: "utf8",
            maxBuffer: maxOutputBytes,
            signal: signal ? AbortSignal.any([signal, timeout]) : timeout,
            windowsHide: true,
          },
          (error, stdout, stderr) => {
            if (!error) return resolve({ code: 0, stdout, stderr })
            if (typeof error.code === "number") return resolve({ code: error.code, stdout, stderr })
            reject(failure(error))
          },
        )
        child.stdin?.end()
      } catch (error) {
        reject(failure(error as Error))
      }
    })
}
