# Install

## macOS, Linux, Git Bash on Windows

```
curl -fsSL https://raw.githubusercontent.com/part-avocado/helios/main/install.sh | sh
```

## Windows (PowerShell)

```
irm https://raw.githubusercontent.com/part-avocado/helios/main/install.ps1 | iex
```

## What the installer does

1. Downloads the binary for your computer.
2. Checks it against the release's `checksums.txt`. This needs `sha256sum`, `shasum`, or `openssl`; without one, nothing is installed.
3. Installs to `~/.local/bin`, or `%LOCALAPPDATA%\Programs\helios` on Windows. No admin rights needed.
4. Adds that folder to your PATH.
5. Runs `helios setup`.

Then open a new terminal before running `helios`. On Windows, the PowerShell window you installed from works right away.

## Update

| Command | Action |
| --- | --- |
| `helios update` | Install the latest version. Same as running the installer again. |
| `helios update -check` | Only check for a newer version. |
| `helios update v0.5.0` | Install a specific version, even an older one. |

Both `helios update` and the installer rerun `helios setup` to refresh hooks and plugins.

<a id="automatic-updates"></a>
### Automatic updates

helios updates itself. Once a day, the first hook that runs, at a prompt or the end of a turn, starts a background check for a new release. Nothing waits for it, and you don't need to be logged in. A failed check is silent and tries again the next day.

A new release is installed once it matches the release's checksums and runs as that version. The old version is kept beside it with `.old` on the end, and `helios` mentions the update for three days. Run `helios setup` afterwards to refresh hooks and plugins.

If your site needs a newer helios than you have, the next background sync checks right away instead of waiting for the next day.

To only be told about new releases, turn it off with `helios setup -auto-update off` (or `helios update -auto off`). `-auto-update on` turns it back on. `helios doctor` shows whether it's on and when it last checked.

The checksums come from the same release as the binary, so automatic updates trust GitHub and the release workflow, as the installer does.

## Installer options

Optional environment variables:

| Variable | Effect |
| --- | --- |
| `HELIOS_VERSION` | Install a specific release, such as `v0.1.0`. |
| `HELIOS_INSTALL_DIR` | Install to another folder. |
| `HELIOS_NO_MODIFY_PATH` | Don't change your shell profile or PATH; print the line to add instead. |
| `HELIOS_NO_SETUP` | Skip `helios setup`. |
| `HELIOS_CLOUD` | `1` in a cloud environment, Codespace, or dev container. Sets up every tool found without asking. Also set `HELIOS_SERVER` and `HELIOS_KEY`; see [Claude Code in the cloud](claude-code.md#claude-code-in-the-cloud-codespaces-and-remote-machines). |
| `HELIOS_BASE_URL` | Download the binary and `checksums.txt` from this URL, such as a mirror. |

## Install with Go

Needs Go 1.25 or later:

```
go install github.com/part-avocado/helios/cmd/helios@latest
```
