<p align="center">
  <img src="./resources/icon.png" width="88" height="88" alt="roha icon" />
</p>

<h1 align="center">roha</h1>

<p align="center">
  A lightweight native GPU frosted-glass game launcher for Windows, built with Go &amp; <a href="https://github.com/egoist/mygo">MyGo</a>.
</p>

<p align="center">
  <strong>English</strong> | <a href="./README.zh-CN.md">简体中文</a>
</p>

<p align="center">
  <img src="https://img.shields.io/badge/Platform-Windows%20(amd64)-0078D6?style=flat-square" alt="Windows" />
  <img src="https://img.shields.io/badge/Go-1.26+-00ADD8?style=flat-square&logo=go&logoColor=white" alt="Go" />
  <img src="https://img.shields.io/badge/UI-MyGo%201.0%20GPU-16A34A?style=flat-square" alt="MyGo 1.0" />
  <img src="https://img.shields.io/badge/MCP-Built--in%20Server-111827?style=flat-square" alt="MCP Built-in" />
  <img src="https://img.shields.io/badge/License-MITNC--1.0-blue?style=flat-square" alt="MITNC-1.0 License" />
</p>

<p align="center">
  <img src="./docs/screenshots/light-home.jpg" alt="roha Light Mode" width="100%" />
</p>

---

## Screenshots

| Light Mode (Default) | Dark Mode & Backdrop Crossfade |
| :---: | :---: |
| <img src="./docs/screenshots/light-home.jpg" alt="Light Mode" width="100%" /> | <img src="./docs/screenshots/dark-home.jpg" alt="Dark Mode" width="100%" /> |
| **Global Settings Drawer (Dark Mode)** | **Per-Game Settings Drawer (Light Mode)** |
| <img src="./docs/screenshots/dark-settings.jpg" alt="Global Settings" width="100%" /> | <img src="./docs/screenshots/game-settings.jpg" alt="Game Settings" width="100%" /> |

---

## Features

- **2:3 Portrait Cover Wall & GPU Backdrop Crossfade**: Smooth spring elevation on focus, live blurred cover backdrop with native GPU crossfade transitions, adjustable blur radius, and a live right-hand detail preview pane.
- **Frameless Frosted-Glass UI & Light/Dark Themes**: Unified custom top bar with integrated window controls and draggable title region. Light mode by default with dark mode toggle in Global Settings.
- **Dynamic & Fixed Grid Columns**: Automatically adapts column count to window size (1080p / 1440p / 4K) while preserving crisp cover proportions, or locks to a fixed 2–8 column layout.
- **Fullscreen Mode & Moonlight Touch Support**: Instant fullscreen toggle (`F11` / `Alt+Enter`) designed for couch play and Moonlight streaming, with touch drag-to-scroll, long-press/right-click context drawers, and touch-friendly bottom HUD actions.
- **Full Gamepad & Keyboard Control**: Native XInput / evdev / GameController support for D-pad, left stick, `A / B / X / Y`, `LB / RB`, and `Menu` navigation.
- **Persistent System Tray & Single-Instance Wake**: Close-to-tray residency with quick tray menu (Show / Toggle Fullscreen / Settings / Quit), single-instance wake on relaunch, and automatic Windows working-set memory trimming when hidden.
- **Native Windows Game Launching**: Launch `.exe` directly with custom arguments, auto-detect main executables, optional UAC elevation (*Run as Administrator*), folder quick-open, and automatic playtime / launch-count / last-played tracking.
- **Steam Big Picture UI Sound Effects**: Embedded tactile navigation and toggle SFX with mute and volume controls.
- **Built-in MCP Server (Enabled by Default)**: Local HTTP/SSE [Model Context Protocol](https://modelcontextprotocol.io/) server at `http://127.0.0.1:24680/mcp` exposing **26 tools** and **3 resources** for complete AI/automation control over the launcher.
- **Portable Storage**: Zero registry bloat — `data.json` and `covers/` live right next to `roha.exe`.

---

## Controls & Shortcuts

| Action | Keyboard / Mouse | Gamepad | Touch (Moonlight) |
| --- | --- | --- | --- |
| Navigate covers | Arrow keys / `WASD` | D-pad / Left Stick | Drag to scroll, tap to select |
| Launch / Stop game | `Enter` / `Space` / Double-click | `A` | Tap Launch button |
| Game settings drawer | `X` / Right-click cover | `X` | Long-press cover |
| Toggle favorite | `Y` | `Y` | Tap favorite button |
| Switch category | `Q` / `E` / `[` `]` | `LB` / `RB` | Drag category strip / tap pill |
| Global settings | `Tab` / `M` | `Menu` / `Start` | Tap gear button |
| Toggle fullscreen | `F11` / `Alt+Enter` | — | Global settings / top bar |
| Close drawer / Back | `Esc` | `B` | Tap bottom HUD `Back` |

---

## Portable Data Format

`roha` stores all configuration, categories, and game metadata in `data.json` beside the executable, with 2:3 cover images in `covers/`:

```text
roha/
├── roha.exe
├── data.json
└── covers/
    └── my-game.png
```

Example `data.json` game entry:

```json
{
  "id": "game-01",
  "title": "Example Game",
  "category": "standalone",
  "platform": "Standalone",
  "exe_path": "D:\\Games\\ExampleGame\\game.exe",
  "work_dir": "D:\\Games\\ExampleGame",
  "launch_args": "-dx12",
  "run_as_admin": false,
  "cover_file": "covers/example.png",
  "favorite": true
}
```

---

## Built-in MCP Server

When `roha` is running, its built-in MCP server listens on `http://127.0.0.1:24680/mcp` (also supports `/sse` and `/health`). Connect any MCP-compatible client:

```json
{
  "mcpServers": {
    "roha": {
      "url": "http://127.0.0.1:24680/mcp"
    }
  }
}
```

### Available Tools (26)

- **Library & Launching**: `get_state`, `list_games`, `get_game`, `select_game`, `launch_game`, `stop_game`, `add_game`, `update_game`, `delete_game`, `toggle_favorite`, `open_game_folder`, `detect_game_exe`, `scan_directory`
- **Categories & Search**: `list_categories`, `select_category`, `add_category`, `rename_category`, `move_category`, `delete_category`, `set_search`
- **Settings, UI & Window**: `get_settings`, `update_settings`, `set_drawer`, `navigate`, `window_control` (`minimize`, `maximize`, `restore`, `toggle_maximize`, `toggle_fullscreen`, `show`, `hide`, `quit`), `play_sound`

### Available Resources (3)

- `roha://state` — Full launcher state snapshot
- `roha://games` — Complete game library list
- `roha://categories` — Category definitions

---

## Build & Development

### Requirements

- Go `1.26+` (with MyGo toolchain managed via `go.mod` tool directive)

### Commands

```bash
# Static checks & reactive UI lint
go tool mygo vet .

# Run test suite with race detector
go test -v -race ./...

# Build Windows amd64 release (GPU-accelerated, no console window)
go tool mygo build -platform windows/amd64 -skip-installer
```

The built executable will be placed at `build/windows-amd64/roha.exe`.

---

## License

[MITNC-1.0 (MIT + NO CLAUDE)](./LICENSE) © 2026 suchangv
