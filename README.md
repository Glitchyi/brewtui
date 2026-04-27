# brewtui

A terminal UI application written in Go for managing Homebrew packages with a clean, colorful interface.

## Overview

brewtui is a single-page TUI that lets you browse your installed Homebrew packages, see their freshness at a glance, and queue up upgrade or uninstall operations — all without leaving the terminal.

## Features

- Lists all installed formulae via `brew list --formula --versions`
- Shows package freshness using `brew outdated --verbose` with color coding and ASCII cabbage icons
- Select packages with `Space`, then choose one action: upgrade all selected or uninstall all selected
- Upgrade runs `brew update && brew upgrade <packages>`
- Uninstall runs `brew uninstall <packages>`
- Upgrade and uninstall are mutually exclusive — you cannot queue both in the same session
- Live command preview ribbon pinned to the bottom of the screen
- Vim-style `/` search filter to quickly find packages
- `j`/`k` or arrow keys to navigate
- On confirm (`Enter`), the TUI closes, the terminal clears, and the generated brew command runs
- `q` quits without making any changes

## Package Freshness Indicators

Each package shows a small ASCII cabbage icon representing how up-to-date it is, with the latest version shown alongside:

| Icon  | Color  | Meaning                                         |
|-------|--------|-------------------------------------------------|
| `<@>` | Green  | Up to date                                      |
| `<~>` | Yellow | Outdated (minor version behind, same major)     |
| `<!>` | Red    | Outdated (major version behind — very stale)    |

## Keybindings

| Key          | Action                                       |
|--------------|----------------------------------------------|
| `space`      | Toggle selection on the highlighted package  |
| `u`          | Set action to upgrade for all selected       |
| `d`          | Set action to uninstall for all selected     |
| `enter`      | Confirm — close TUI, clear terminal, run cmd |
| `/`          | Open vim-style search filter                 |
| `esc`        | Clear search / cancel                        |
| `q`          | Quit without making any changes              |
| `j` / `down` | Move cursor down                             |
| `k` / `up`   | Move cursor up                               |

## Generated Commands

- **Upgrade:** `brew update && brew upgrade <pkg1> <pkg2> ...`
- **Uninstall:** `brew uninstall <pkg1> <pkg2> ...`

## Building

```bash
go build -o brewtui .
./brewtui
```

## Tech Stack

- Language: Go 1.21+
- TUI framework: [bubbletea](https://github.com/charmbracelet/bubbletea) + [lipgloss](https://github.com/charmbracelet/lipgloss)
- Homebrew interaction: shell-out to `brew` CLI
