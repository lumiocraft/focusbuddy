# Focus Buddy

[![CI](https://github.com/lumiocraft/focusbuddy/actions/workflows/ci.yml/badge.svg)](https://github.com/lumiocraft/focusbuddy/actions/workflows/ci.yml) [![Release](https://img.shields.io/github/v/release/lumiocraft/focusbuddy?color=555555)](https://github.com/lumiocraft/focusbuddy/releases/latest) [![License: MIT](https://img.shields.io/badge/license-MIT-2ea44f.svg)](LICENSE)

A tiny companion for study sprints. A tomato timer, a happy break, a sip of water, a stretch. Eight hand-drawn buddies keep you company without turning your desktop into a dashboard.

![A scripted preview of Focus Buddy](assets/demo.gif)

## Start here on Windows

1. Open [Releases](https://github.com/lumiocraft/focusbuddy/releases/latest) and download `focusbuddy-1.0.2-windows-amd64.zip`. That is the build for most PCs; take `focusbuddy-1.0.2-windows-arm64.zip` only on Windows on ARM.
2. Right-click the ZIP and choose **Extract All**, then keep the folder. There is nothing to install.
3. Open the folder and double-click `focusbuddy.exe`. A buddy appears on the desktop, with a tray icon next to the clock.
4. Click the buddy to start a 25-minute focus sprint. Right-click the buddy or the tray icon for timers, buddies, size and reminders.

No installer, subscription, login or internet connection is needed. The app is unsigned, so Windows SmartScreen may say "Windows protected your PC": choose **More info**, then **Run anyway**.

## How it works

- Click the buddy to start your first 25-minute focus sprint. Later clicks pet it.
- A tomato and timer mean focus. A coffee cup means break. Four completed sprints lead to a 15-minute long break.
- A water drop means a water reminder; a stick figure means a stretch. Click to acknowledge. If both are due, water comes first. The tray menu can acknowledge either one separately.
- Drag the buddy to move it. Right-click it or the tray icon for all controls.
- Choose 25/5, 50/10, 15/3, 40/8, or a 1/1 test timer. Pause, skip or reset any time. Skipping a sprint does not count as completing it.
- Water: off, 20, 30, 45, 60 or 90 minutes. Stretch: off, 30, 45, 60 or 90 minutes. These are optional personal reminders, not health advice.
- Pick a cat, bunny, panda, robot, ghost, penguin, frog or axolotl. Four sizes, optional click-through, optional startup, and automatic hiding over fullscreen apps.
- Optional auto-next starts the next phase immediately. Turn it off to pause at each phase boundary.
- Timer phase changes and reminders use tray balloons, with optional system sounds. Windows notification settings may suppress them. Due reminders stay visible on the buddy.

![All eight buddies and the focus, break, water and stretch states](assets/buddies.png)

## What saves, and what does not

Appearance, settings, position, and today's completed-sprint/water/stretch counts save to `%AppData%\FocusBuddy\config.json`. Daily counts roll over on the local calendar date. A timer itself is not saved: quitting or restarting returns to idle. While running, focus/break time and reminders do **not** advance through computer sleep. No backlog of catch-up alerts.

The app only adds a Windows Run entry if you enable **Start with Windows**. To remove it, turn that option off before deleting the app. Delete the config folder to clear saved settings.

## Privacy and technical notes

Local only. No analytics, microphone, screen capture, typing hook, account, cloud sync or network calls. Fullscreen hiding uses the Windows user-notification state (fullscreen presentation or game). This is a practical heuristic, not game detection. Click-through lets mouse clicks pass through the pet; use the tray to turn it off again.

Go, Win32, original vector art. No Electron, Python runtime, cgo or ML model. The render rate drops when the buddy is still or hidden. This is not a medical tool, a notification guarantee, or a task blocker.

## Build and test

Go 1.26.6+:

```sh
go test ./...
go vet ./...
GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "-s -w -H=windowsgui" -o focusbuddy.exe .
```

`./build.sh` or `./build.ps1` makes a portable release ZIP. The release workflow builds amd64 and arm64 ZIPs plus SHA256 checksums.

Preview art without Windows:

```sh
go run . --export-gif demo.gif
go run . --export-sheet buddies.png
```

`focusbuddy.exe --selftest` automatically opens a window, exercises timer transitions, a water acknowledgment and all buddy renders, then exits. Unit tests cover phase transitions, pause/reset, long breaks, skips, reminders and non-empty renders. CI runs vet, tests and the window selftest on `windows-latest`.

**Testing limits:** cross-builds and scripted previews are not a substitute for a real user's PC. Multi-monitor scaling, fullscreen interactions, startup behavior, sleep, and notification policy still need manual Windows testing. No claim of measured CPU/RAM or clinical benefit.

## Upgrading from an older version

Versions before this rename kept their settings in `%AppData%\Lumio\FocusBuddy` and a startup entry named `LumioFocusBuddy`. On first start the settings are copied to `%AppData%\FocusBuddy` and the startup entry is copied to `FocusBuddy`. Nothing is overwritten and the old settings folder is left in place, so you can delete it once you are happy.

## License

MIT. Code and art are original to this project. Dependencies: `golang.org/x/sys` and `golang.org/x/image`, BSD-style licenses, see [NOTICE](NOTICE.md). Nothing is copied from another desktop pet project. Contributions and bug reports are welcome.

---

Made by Lumiocraft - https://github.com/lumiocraft
