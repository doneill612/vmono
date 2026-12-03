# Installation

[← vmono](../README.md)

## Install script

macOS and Linux:

```sh
curl -fsSL https://github.com/doneill612/vmono/releases/latest/download/install.sh | sh
```

Windows (PowerShell):

```powershell
irm https://github.com/doneill612/vmono/releases/latest/download/install.ps1 | iex
```

The script downloads the archive for your OS and CPU from the latest [release](https://github.com/doneill612/vmono/releases), checks it against the release's `checksums.txt`, and installs `vmono` to `~/.local/bin` (`%LOCALAPPDATA%\Programs\vmono\bin` on Windows, which it adds to your user `PATH`). On macOS and Linux, make sure `~/.local/bin` is on your `PATH`. Requires git 2.30 or newer.

| Variable | Does |
| --- | --- |
| `VMONO_VERSION` | Install a specific release, e.g. `v0.1.0`, instead of the latest. On macOS and Linux you can also pass it as an argument: `... \| sh -s v0.1.0` |
| `VMONO_INSTALL_DIR` | Install somewhere else |
| `VMONO_DOWNLOAD_BASE` | Download from a mirror of the releases page. [`vmono update`](#updating) reads it too |

To check what you have, run `vmono --version`.

Releases from `v0.1.0` are immutable, and GitHub signs an attestation of their files. To check an archive you downloaded yourself, use the [GitHub CLI](https://cli.github.com):

```sh
gh release verify-asset v0.1.0 vmono_linux_amd64.tar.gz --repo doneill612/vmono
```

A tarball downloaded in a browser on macOS is quarantined by Gatekeeper; clear it with `xattr -d com.apple.quarantine vmono`. The install script doesn't need this.

## Updating

```sh
vmono update              # install the latest release, if it is newer
vmono update v0.2.0       # install exactly this one, older or a prerelease included
vmono update --check      # only report what is available
```

`vmono update` downloads the archive for your OS and CPU, checks it against the release's `checksums.txt`, makes sure the new binary runs, and then puts it where the running one is. If any step fails, the binary you have is left as it was. Releases from before this command existed don't have it, so to go back to one and update again later, use the install script.

`--check` exits `0` whether or not there is an update. In a script, read `update_available` from `vmono update --check --json`, which also reports `current`, `target` and `method` (`release`, `go-install` or `source`). It is `false` when the running version is a `dev` build, which can't be compared.

| Situation | What to do |
| --- | --- |
| Installed with `go install` | `vmono update` refuses; run `go install github.com/doneill612/vmono/cmd/vmono@latest`. `--force` installs the release build instead |
| Built from source | `vmono update` refuses; pull and run `just install`. `--force` installs the release build instead |
| The binary's folder isn't writable | Run it with `sudo` (an administrator terminal on Windows), or reinstall with the install script and `VMONO_INSTALL_DIR` |
| Windows | A running program can't be overwritten, so the old binary is renamed to `vmono.exe.old` and deleted by a later run |
| A mirror | Set `VMONO_DOWNLOAD_BASE`. Besides `download/<tag>/<file>`, the mirror must redirect `latest` to a URL ending in `tag/<tag>` |

The [TUI](tui.md#update-notice) says in its top bar when a newer release is out.

### Auto-update

Auto-update is off by default. Turn it on or off from the command line, or with the switch on the TUI's config screen (`c` on the packages view):

```sh
vmono update --auto on
vmono update --auto off
```

When it is on, running `vmono` to open the TUI first looks for a newer release. If there is one, it installs it as `vmono update` would, then restarts into the new version and opens the TUI.

- Only opening the TUI this way updates. Other commands never do, nor does `vmono` outside a terminal, so scripts and agents don't have the binary replaced under them.
- Only release builds update themselves. A `go install` or source build is left alone.
- The lookup waits at most five seconds and reuses the answer for a day, so a new release can take that long to be picked up. If it can't find out, for lack of a connection or otherwise, the TUI just opens.
- `ctrl+c` during the update skips it and opens the TUI.
- If installing fails, the binary you have is left as it was, the TUI opens and says why, and that release isn't tried again for a day. `vmono update` tries whenever you ask.
- `check_for_updates = false` turns auto-update off too.

Updating without asking means running whatever the latest release is. The download is checked against that release's `checksums.txt`, which catches a damaged or mismatched file but not a compromised release.

## From source

Requires [Go](https://go.dev/dl/) 1.25 or newer, git 2.30 or newer and [`just`](https://github.com/casey/just) 1.56 or newer (`brew install just`, or `winget install --id Casey.Just --exact` on Windows). The commands are the same on every system:

```sh
git clone https://github.com/doneill612/vmono
cd vmono
just install
```

This builds the binary, stamped with the git version, and installs it:

| System | Installs to | `PATH` |
| --- | --- | --- |
| macOS, Linux, WSL | `~/.local/bin/vmono` | Make sure the folder is on it |
| Windows | `%LOCALAPPDATA%\Programs\vmono\bin\vmono.exe` | The folder is added to your user `PATH`; open a new terminal afterwards |

Set `PREFIX` or `BINDIR` in the environment to change the location (`BINDIR=/usr/local/bin just install`, or `$env:BINDIR = 'C:\tools'; just install` in PowerShell). On Windows the default is the same place as the install script, so either one can replace the other.

**Without cloning**, with `go install`, which needs only Go and git:

```sh
go install github.com/doneill612/vmono/cmd/vmono@latest
```

Go puts the binary in `$(go env GOPATH)/bin` (`%USERPROFILE%\go\bin` on Windows), which must be on your `PATH`. The version is read from the module, so `vmono --version` reports the tag.

The other `just` recipes are in [Development](development.md).

## Uninstalling

Delete the `vmono` binary. For a source install, `just uninstall` from a clone of the repo does that; on Windows it also removes the folder from your user `PATH` if nothing else is left in it. Pass the same `PREFIX` or `BINDIR` you installed with.

If you used the install script on Windows, remove the binary and its folder from your user `PATH`, in PowerShell:

```powershell
$dir = Join-Path $env:LOCALAPPDATA 'Programs\vmono\bin'
Remove-Item (Join-Path $dir 'vmono.exe') -ErrorAction SilentlyContinue
$userPath = [Environment]::GetEnvironmentVariable('Path', 'User')
$newPath = (($userPath -split ';') | Where-Object { $_ -and $_ -ne $dir }) -join ';'
[Environment]::SetEnvironmentVariable('Path', $newPath, 'User')
```

If you installed somewhere else with `VMONO_INSTALL_DIR`, set `$dir` to that folder first.
