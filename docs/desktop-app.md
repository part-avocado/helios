# Desktop app

The [Helios desktop app](https://github.com/part-avocado/helios-sdk) shows your time on this computer, by day and by project, updated as you work. It installs and sets up helios for you.

## Install

On your site, the setup page links the installer next to the install command. Or download it from the [latest release](https://github.com/part-avocado/helios-sdk/releases/latest):

| System | File |
| --- | --- |
| Windows | `helios-app_windows_<arch>_setup.exe`. No admin rights needed. |
| macOS | `helios-app_macos.dmg`. Drag Helios to Applications. |
| Debian, Ubuntu | `helios-app_<arch>.deb` |
| Other Linux | `helios-app_linux_<arch>.tar.gz`. Run `helios-app` from the folder. |

> [!NOTE]
> The installers aren't signed yet. On Windows, choose **More info**, then **Run anyway**. On macOS, open Helios once, then allow it under System Settings, Privacy & Security.

## Set up

On first start, choose **Start tracking**. The app installs the `helios` command where the [installer](install.md) puts it and runs `helios setup -yes`.

Time counts whether the app is open or not.

The app doesn't connect to your site. To sync, open a new terminal and run `helios login -server https://your-site`; see [Sync](sync.md).

## Use

The app shows today, your streak, your day by tool, a year of days, and your projects. A line at the top lights up while an agent works.

The About dialog shows the app and helios versions. **Set up again** reruns setup; **Open in browser** opens the same page in your browser.

If the app bundles a newer helios than the one installed, it installs it on start. It never replaces a newer one.
