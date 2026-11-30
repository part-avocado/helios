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

### Automatic updates

helios checks for a new release once a day. By default it only prints a line about it.

`helios update -auto on` installs each new release instead, once it matches the release's checksums and runs. The old version is kept beside it with `.old` on the end, and `helios` mentions the update for three days. Run `helios setup` afterwards to refresh hooks and plugins.

`helios update -auto off` turns it off.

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
