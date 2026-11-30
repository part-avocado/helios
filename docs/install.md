# Install

## macOS, Linux, Git Bash on Windows

```
curl -fsSL https://raw.githubusercontent.com/part-avocado/helios/main/install.sh | sh
```

## Windows (PowerShell)

```
irm https://raw.githubusercontent.com/part-avocado/helios/main/install.ps1 | iex
```

## Installer steps

1. Downloads the binary for your computer.
2. Checks it against the release's `checksums.txt`. Needs `sha256sum`, `shasum`, or `openssl`; without one, it installs nothing.
3. Installs to `~/.local/bin`, or `%LOCALAPPDATA%\Programs\helios` on Windows. No admin rights.
4. Adds that folder to your PATH.
5. Runs `helios setup`.

After installing:

- **Shell installer:** open a new terminal before running `helios`.
- **PowerShell installer:** `helios` works at once in that window. Restart other open terminals.

## Update

| Command | Action |
| --- | --- |
| `helios update` | Install the latest version. Same as running the installer again. |
| `helios update -check` | Only report whether a newer version is out. |
| `helios update v0.5.0` | Install one version, even an older one. |

Both `helios update` and the installer rerun `helios setup` to refresh hooks and plugins.

### Automatic updates

A background sync checks for a new release once a day. By default `helios` prints one line about it and installs nothing.

`helios update -auto on` makes the daily check:

- install each new release, once it matches the release's checksums and runs as that version;
- keep the replaced version beside it, with `.old` on the end;
- report the update for three days.

After an automatic update, run `helios setup` to refresh hooks and plugins.

`helios update -auto off` stops it.

The checksums come from the same release as the binary. Auto-update trusts GitHub and the release workflow, as the installer does.

## Installer options

Optional environment variables:

| Variable | Effect |
| --- | --- |
| `HELIOS_VERSION` | Install one release, such as `v0.1.0`. |
| `HELIOS_INSTALL_DIR` | Install to another folder. |
| `HELIOS_NO_MODIFY_PATH` | Leave your shell profile and PATH alone. Print the line to add. |
| `HELIOS_NO_SETUP` | Skip `helios setup`. |
| `HELIOS_CLOUD` | `1` in a cloud environment, Codespace, or dev container. Sets up every tool found, without asking. Also set `HELIOS_SERVER` and `HELIOS_KEY`; see [Claude Code in the cloud](claude-code.md#claude-code-in-the-cloud-codespaces-and-remote-machines). |
| `HELIOS_BASE_URL` | Download the binary and `checksums.txt` from this URL, such as a mirror. |

## Install with Go

Needs Go 1.25 or later:

```
go install github.com/part-avocado/helios/cmd/helios@latest
```
