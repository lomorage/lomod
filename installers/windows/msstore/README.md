# Lomorage for Windows: Microsoft Store (MSIX) edition

This folder builds Lomorage for Windows (lomod plus a tray icon) as an MSIX package for the
Microsoft Store. The Store re-signs MSIX submissions, so no code-signing certificate is needed.
The existing PowerShell install (installers/windows/install.ps1 and the release zip) is not changed.

| Path | What it is |
|---|---|
| launcher/ | lomorage.exe: a Go launcher with a native tray (fyne.io/systray). It is a separate Go module, so the root module, its vendor/ and scripts/release-all.sh are unchanged. |
| launcher/cmd/msixver | Maps a release version to an MSIX version: 2026-12-07.12-22-30.0.7bb2713 becomes 2026.1207.1222.0 |
| AppxManifest.xml.in | Package manifest. **The Identity values are TODO placeholders for Partner Center.** |
| Assets/ | Tile and Store logos, generated from installers/windows/lomorage.ico |
| build-msix.ps1 | Stages the windows-cli zip under lomod\, drops the self-update and installer files, adds lomorage.exe and runs makeappx pack. The output is **unsigned**. |
| smoke-test.ps1 | CI: install, launch, upload a synthetic photo, check it is stored, uninstall, with screenshots |
| ../../../.github/workflows/build-windows-msix.yml | Cross-builds the launcher on Ubuntu, then packs and smoke-tests on windows-latest |

## How the Store edition differs from the PowerShell install

- **Entry point:** lomorage.exe, not powershell.exe -ExecutionPolicy Bypass -File lomorage-tray.ps1.
- **No self-update:** lomoupg.exe, lomorage-update.ps1, the LomorageUpdate scheduled task and the
  "Check for Updates" menu item are gone. The Store updates the app. The tray shows "Updates come
  from the Microsoft Store" instead.
- **Autostart:** the manifest's windows.startupTask (TaskId LomorageStartup) replaces the
  Startup-folder shortcut. Windows registers it after the first manual launch, and users can turn
  it off in Settings > Apps > Startup.
- **lomod arguments:** the same as lomod.args, built in code: --base <data> --exe-dir <package>\lomod --no-mdns --port 8000.
  The working directory is the data directory.
- **Port 8000 check:** before starting lomod, the launcher connects to 127.0.0.1:8000. It connects
  rather than listens, so this check can't trigger a firewall prompt.
  - If something answers /status the way lomod does (most likely the PowerShell install), the
    launcher does not start a second copy, and the tray and a dialog say so.
  - If another program holds the port, the dialog says so.
  - If lomod exits within 15 s (for example because port 8004 is taken or reserved), a dialog points to the logs.
  - Every case is also written to launcher.log.
- **Older install:** if %LOCALAPPDATA%\Lomorage\lomod\lomod.exe exists, the launcher shows a
  one-time notice recommending that the older version be uninstalled. It never stops or removes it (PLAN 5a.6).
- **Single instance:** a second launch opens the web page and exits.
- **Quit** also stops lomod, as in the PowerShell tray. The tray only stops the lomod it started
  itself, never every process named lomod.
- **Not carried over (yet):** "Reset to initial state". Starting the WebClient service before
  opening the WebDAV folder is also not done: the tray just opens \\localhost@8004\DavWWWRoot and
  falls back to the gallery.

## Where things are written (the install directory is read-only)

MSIX installs to C:\Program Files\WindowsApps\<package>, which is read-only. The findings below
come from reading the code at ba94b6b. The CI smoke test checks them on Windows: nothing in the
install directory may be newer than the install.

| What | Where | Code |
|---|---|---|
| Database, config (etc\admin.json), certs, logs (var\), previews, uploaded photos | lomod --base = %USERPROFILE%\Pictures\Lomorage | cmd/lomod/main.go initDirs (GetConfDir, GetCertDir, GetLogDir, dbx.GetDBFile), all derived from BaseDir |
| Default --base when it isn't passed | **the working directory** (os.Getwd). This is the one way lomod could write into the package, so the launcher always passes --base and runs lomod with the data directory as its working directory. resolvePaths also refuses a data directory inside the package. | cmd/lomod/main.go |
| Mount directory (Windows) | follows --base | resolveMountDir |
| Preview temp files | next to the destination preview, under --base | common/preview DecodeToTemp, WriteAtomically |
| Temp files (exiftool, login, decode) | %TEMP% (os.MkdirTemp / os.CreateTemp with "") | common/exif, common/user/login.go |
| --exe-dir | **read only**: ffmpeg, ffprobe and exiftool are looked up there and executed. rsync is a no-op on Windows. | handler/handler.go probe*, handler/backup_windows.go |
| /system/upgrade | no-op on Windows | handler/upgrade_windows.go |
| go.rice assets | read from the executable | vendor go.rice appended.go |
| Launcher log and markers | %LOCALAPPDATA%\Lomorage\Store. For a packaged app Windows may redirect this to %LOCALAPPDATA%\Packages\<PFN>\LocalCache\Local\..., which is removed on uninstall. | launcher/config.go |

The only writer of the install directory in the Windows product was lomoupg (the self-update),
and the Store package doesn't include it. Uninstalling leaves Pictures\Lomorage, the user's
library, in place.

## Before the first Store submission

1. Put the Partner Center Product identity values into AppxManifest.xml.in, or pass
   -IdentityName, -Publisher and -PublisherDisplayName to build-msix.ps1:
   - Identity Name
   - Identity Publisher (CN=...)
   - PublisherDisplayName
2. The version scheme YYYY.MMDD.HHMM.0 has to keep going up, so don't switch to small numbers later.
3. The Store listing needs the privacy policy URL https://lomorage.com/privacy.html, a note about
   the firewall prompt, and a note about the PowerShell-installed version.
