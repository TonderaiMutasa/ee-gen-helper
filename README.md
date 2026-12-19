# EE Generation Helper

Runs FET on a school computer for **enduringeducation.org**, so a school's timetable is generated when someone presses
*The timetable › Generate* on the website. Stage 97 of the website (route C2 to C4 in the website project's
`claude/PLAN-FET-SCREENS-AND-GENERATION.md`; the website side is stage 96).

## How it works
1. The school administrator downloads the installer from the website's Generate page and runs it.
2. At the end it shows a code such as `ABCD-EFGH` and opens the website's *Approve a computer* page. An administrator,
   signed in, checks the code and approves. The helper receives its own key and keeps it in the computer's key store
   (Windows Credential Manager or the macOS Keychain). Only a SHA-256 of the key is stored on the website.
3. From then on it runs in the background whenever that person is signed in to the computer. It asks the website for
   work every 30 seconds. The website never connects to the computer.
4. When there is a job, it downloads the timetable (.fet), runs `fet-cl` with the job's time limit, keeps the computer
   awake while FET works, tells the website every 30 seconds that it is still working (and stops FET if the job was
   cancelled), and uploads the finished .fet, or FET's log if FET could not place every lesson.
5. Disconnect (open the helper again) or uninstall: it tells the website, deletes its key and stops.

It never runs anything the website sends: only the bundled `fet-cl`, with fixed options.

## Files
| File | What it is |
|---|---|
| `main.go` | Commands (open, setup, run, uninstall, pair, status), connecting, disconnecting |
| `site.go` | The website's helper API (`api/genw.php`): JSON calls, download, upload; spots a bot-check page |
| `run.go` | The background loop and running FET |
| `conf.go` | Settings file, log, one-copy lock |
| `ui.go`, `sys_windows.go`, `sys_darwin.go`, `sys_other.go` | Message boxes, key store, keep awake, start at login, for each system |
| `packaging/windows/installer.iss` | Windows installer (Inno Setup; current user only, no administrator rights) |
| `packaging/macos/` | Mac app (`Info.plist`, `make-app.sh`: app with Qt inside, signed, disk image) |
| `.github/workflows/build.yml` | Builds everything on GitHub; a `v*` tag makes a release |

No outside Go libraries: only Go's standard library and each system's own tools (Credential Manager through
`advapi32.dll`; on Mac `security`, `osascript`, `caffeinate`, `launchctl`).

## Where things go
- **Windows**: `%LOCALAPPDATA%\Programs\EE Generation Helper\` (helper and `fet\`); settings and `helper.log` in
  `%LOCALAPPDATA%\EE Generation Helper\`; started at sign-in by `HKCU\...\Run`; key in Credential Manager
  ("EE Generation Helper: https://enduringeducation.org").
- **Mac**: `/Applications/EE Generation Helper.app` (must be in Applications: the helper says so otherwise); settings and
  `helper.log` in `~/Library/Application Support/EE Generation Helper/`; started at login by
  `~/Library/LaunchAgents/org.enduringeducation.genhelper.plist`; key in the login Keychain.

## Building
Push to `main`: GitHub builds test versions (Actions › the run › Artifacts: `windows`, `mac`).
Tag a version to publish a release with fixed file names, which the website links to:
```
git tag v1.0.0 && git push origin v1.0.0
```
Release files: `EE-Generation-Helper-Windows-Setup.exe`, `EE-Generation-Helper-Mac.dmg` (one app for Apple chips and
Intel, macOS 13 and later), `fet-7.14.0.tar.xz` (FET's exact source, required by its licence), `SHA256SUMS.txt`.

FET version: `FET_VERSION` in the workflow (now 7.14.0). Windows uses FET's own Windows build; Mac builds `fet-cl` from
FET's source with official Qt (the newest Qt 6, printed in the build log). Every school gets the same FET. Change it on purpose and test first.

## Signing (later, ongoing cost)
Without signing, Windows shows "Windows protected your PC" (More info › Run anyway) and macOS refuses to open the app
until it is allowed in System Settings › Privacy & Security (Open Anyway). Signing switches on by itself when these
repository secrets exist:
- Windows: `WIN_CERT_PFX_BASE64`, `WIN_CERT_PASSWORD` (a code-signing certificate exported as .pfx; many certificates
  sold now are on a hardware token or cloud service instead, and the signing step then needs changing).
- Mac: `MAC_CERT_P12_BASE64`, `MAC_CERT_PASSWORD` (Developer ID Application certificate), `APPLE_ID`, `APPLE_TEAM_ID`,
  `APPLE_APP_PASSWORD` (app-specific password, for notarisation).
- Optional check of FET's download: repository variable `FET_WIN_SHA256`.

## Testing against a copy of the website
On Linux or Mac with `fet-cl` installed (Linux has no windows, start at login or key store: the key is in a file):
```
go build -o eegh .
./eegh pair --console --site http://127.0.0.1:8080 --data /tmp/eegh   # approve the code on the site
./eegh run --console --once --data /tmp/eegh                            # does one waiting generation
./eegh uninstall --data /tmp/eegh
```
The website project's `claude/STAGE-97-*.md` lists the tests run.

## Known limits
- Proxies: Go uses the `HTTPS_PROXY` setting, not Windows' own proxy settings. For a school proxy run once
  `ee-gen-helper setup --proxy http://proxy:port` (saved).
- The computer must be on, awake and signed in. Closing a laptop's lid still sleeps it.
- The website's host has a bot check ("One moment, please…"). If it answers the helper with that page, the helper says
  so; the host must then let `api/genw.php` through.
