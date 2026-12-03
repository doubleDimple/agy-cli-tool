---
name: agy-orbit-setup
description: Install or update the AGY HUD terminal orbit, status line and window title when the user requests HUD setup on this machine.
---

Locate the plugin root two directories above this skill file. Install on the host where the interactive agy process runs. On macOS and Linux, run the install.sh file with sh using its absolute path. The script builds AGY HUD with Go 1.17 or newer, or uses the executable supplied via AGY_HUD_BINARY. In Windows PowerShell, build with `go build -o agy-hud.exe .` in the plugin root, then run `.\agy-hud.exe setup`.

Report the installer result and tell the user to start agy in their working project. The orbit appears alongside the project name in the terminal's status area. It updates when agy sends a snapshot. To watch a full animated cycle with sample data, run `agy-hud preview`. On macOS and Linux, `~/.local/bin/agy-hud pet` supports independent animation with tmux or GNU Screen. With tmux 3.2 or newer, clicking the orbit toggles the usage panel. If the user wants to switch language, run `agy-hud lang zh` or `agy-hud lang en` with the installed executable.

To restore the managed settings and remove the HUD, run `agy-hud uninstall` on macOS or Linux. On Windows, run `go run . uninstall` from the source checkout. To also remove this setup skill, run `agy plugin uninstall agy-orbit-hud`.
