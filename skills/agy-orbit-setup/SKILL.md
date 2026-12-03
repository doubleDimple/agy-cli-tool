---
name: agy-orbit-setup
description: Install or update the AGY HUD status line and terminal title when the user requests HUD setup on this machine.
---

Locate the plugin root two directories above this skill file. Run its `install.sh` with `sh` using the absolute path to the script. The script builds AGY HUD with Go 1.17 or newer, or uses the executable supplied via `AGY_HUD_BINARY`. Run it on the host where the interactive `agy` process runs.

Report the installer result. After successful setup, start a new interactive `agy` session to use the HUD. The CLI commands `/statusline off` and `/title off` pause the two displays. The corresponding `on` commands re-enable them. To remove the HUD and restore the managed settings, run `"$HOME/.local/bin/agy-hud" uninstall`. To also remove the setup skill, run `agy plugin uninstall agy-orbit-hud`.
