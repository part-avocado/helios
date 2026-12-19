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
2. Checks it against the release's `checksums.txt`. Needs `sha256sum`, `shasum`, or `openssl`; without one, nothing is installed.
3. Installs to `~/.local/bin`, or `%LOCALAPPDATA%\Programs\helios` on Windows. No admin rights needed.
4. Adds that folder to your PATH.
5. Runs `helios setup`.

Then open a new terminal. On Windows, the PowerShell window you installed from works right away.

## Update

| Command | Action |
| --- | --- |
| `helios update` | Install the latest version. |
| `helios update -check` | Only check for a newer version. |
| `helios update v0.5.0` | Install a specific version, even an older one. |

Both `helios update` and the installer rerun `helios setup`.

<a id="automatic-updates"></a>
### Automatic updates

helios checks for a new release once a day, in the background. It installs one only if it matches the release's checksums. The old version is kept beside it, ending in `.old`.

If your site needs a newer helios, it checks at the next sync instead of waiting a day.

To be told about new releases instead: `helios setup -auto-update off` (or `helios update -auto off`). `-auto-update on` turns it back on. `helios doctor` shows whether it's on and when it last checked.

Automatic updates trust GitHub and the release workflow, as the installer does.

## Installer options

Optional environment variables:

| Variable | Effect |
| --- | --- |
| `HELIOS_VERSION` | Install a specific release, such as `v0.1.0`. |
| `HELIOS_INSTALL_DIR` | Install to another folder. |
| `HELIOS_NO_MODIFY_PATH` | Don't change your shell profile or PATH; print the line to add instead. |
| `HELIOS_NO_SETUP` | Skip `helios setup`. |
| `HELIOS_SERVER` | The helios site `helios setup` signs in to, so it doesn't ask for it. |
| `HELIOS_CLOUD` | `1` in a cloud environment, Codespace, or dev container. Sets up every tool found without asking. Also set `HELIOS_SERVER` and `HELIOS_KEY`: without the key, setup can't sign in and sets up nothing; see [Remote sessions](cloud.md#claude-code-in-the-cloud-codespaces-and-remote-machines). |
| `HELIOS_BASE_URL` | Download the binary and `checksums.txt` from this URL, such as a mirror. |

## Install with Go

Needs Go 1.25 or later:

```
go install github.com/part-avocado/helios/cmd/helios@latest
```
