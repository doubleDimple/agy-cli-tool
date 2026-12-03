---
name: agy-orbit-setup
description: Install or update the AGY HUD terminal cat, status line and window title when the user requests HUD setup on this machine.
---

Locate the plugin root two directories above this skill file. Run its `install.sh` with `sh` using the absolute path to the script. The script builds AGY HUD with Go 1.17 or newer, or uses the executable supplied via `AGY_HUD_BINARY`. Run it on the host where the interactive `agy` process runs.

Report the installer result, including any message about the macOS companion build. The in-terminal cat works immediately. For the graphical cat, explain that `~/.local/bin/agy-hud pet-access` opts in to local window sampling and requests macOS Screen Recording permission. The user runs it in the terminal they use for agy. In a new `agy` session, the companion attaches above the input box only when that session’s marker is visible. Use `~/.local/bin/agy-hud pet-access off` to disable sampling. Over SSH, use `~/.local/bin/agy-hud live` for continuous animation. Show the user `~/.local/bin/agy-hud lang zh` or `~/.local/bin/agy-hud lang en` if they want to switch languages.

To remove the HUD and restore the managed settings, run `~/.local/bin/agy-hud uninstall`. To also remove the setup skill, run `agy plugin uninstall agy-orbit-hud`.
