<p align="center">
  <img src="./resources/icon.png" width="88" height="88" alt="roha 图标" />
</p>

<h1 align="center">roha</h1>

<p align="center">
  基于 Go 与 <a href="https://github.com/egoist/mygo">MyGo</a> 构建的轻量级 Windows 原生 GPU 毛玻璃游戏启动器。
</p>

<p align="center">
  <a href="./README.md">English</a> | <strong>简体中文</strong>
</p>

<p align="center">
  <img src="https://img.shields.io/badge/Platform-Windows%20(amd64)-0078D6?style=flat-square" alt="Windows" />
  <img src="https://img.shields.io/badge/Go-1.26+-00ADD8?style=flat-square&logo=go&logoColor=white" alt="Go" />
  <img src="https://img.shields.io/badge/UI-MyGo%201.0%20GPU-16A34A?style=flat-square" alt="MyGo 1.0" />
  <img src="https://img.shields.io/badge/MCP-内置服务-111827?style=flat-square" alt="内置 MCP" />
  <img src="https://img.shields.io/badge/License-MITNC--1.0-blue?style=flat-square" alt="MITNC-1.0 License" />
</p>

<p align="center">
  <img src="./docs/screenshots/light-home.jpg" alt="roha 亮色主界面" width="100%" />
</p>

---

## 界面预览

| 亮色模式（默认） | 暗色模式与封面模糊背景 |
| :---: | :---: |
| <img src="./docs/screenshots/light-home.jpg" alt="亮色模式" width="100%" /> | <img src="./docs/screenshots/dark-home.jpg" alt="暗色模式" width="100%" /> |
| **全局设置抽屉（暗色模式）** | **游戏独立设置抽屉（亮色模式）** |
| <img src="./docs/screenshots/dark-settings.jpg" alt="全局设置" width="100%" /> | <img src="./docs/screenshots/game-settings.jpg" alt="游戏设置" width="100%" /> |

---

## 核心特性

- **2:3 竖版封面墙 & GPU 背景封面淡入过渡**：选中游戏时触发弹簧缩放/上浮动画，底层背景同步渲染当前封面的毛玻璃虚化效果，并通过 MyGo 1.0 原生 GPU `ContentTransition` 平滑淡入切换；右侧实时展示选中游戏的详情预览面板。
- **无边框毛玻璃界面 & 亮/暗色主题**：一体化融合自绘顶栏（集成拖拽区与最小化/最大化/关闭按钮），默认亮色、可在「全局设置」中切换暗色主题并调节背景模糊强度。
- **动态与固定列数切换**：默认按窗口宽度自动计算最佳列数（适配 1080p / 2K / 4K 屏幕），也支持在设置中锁定为固定 2–8 列。
- **全屏模式 & Moonlight 触控串流支持**：支持 `F11` / `Alt+Enter` 一键切换全屏；针对 Moonlight 远程串流优化，支持触摸拖拽滚动封面墙与分类栏、长按/右键呼出游戏设置抽屉以及底部触控 HUD。
- **完整手柄 & 键盘导航**：基于 `mygo/plugins/game/gamepad`（XInput / evdev / GameController），支持十字键、左摇杆、`A / B / X / Y`、`LB / RB`、`Menu` 全流程操作。
- **系统托盘常驻 & 单实例唤醒**：关闭窗口自动最小化到系统托盘（同时自动释放闲置工作集内存），托盘菜单支持快速唤醒、切换全屏、打开设置与彻底退出；重复启动时自动唤醒已有窗口。
- **Windows 原生游戏启动与游玩统计**：直接启动 `.exe`，支持自定义启动参数、自动探测目录主程序、UAC 管理员提权运行、快速打开安装目录，并自动记录游玩时长、启动次数与上次游玩时间。
- **Steam 原版操作提示音**：内嵌 Steam 大屏交互音效，支持开关与音量调节。
- **内置 MCP 服务器（默认开启）**：本地监听 `http://127.0.0.1:24680/mcp`（同时兼容 `/sse` 与 `/health`），暴露 **26 个工具**与 **3 个资源**，可通过 AI 或自动化脚本完成启动器全部操作。
- **绿色便携存储**：数据文件 `data.json` 与封面目录 `covers/` 直接位于 `roha.exe` 同级目录，不写入注册表。

---

## 操作与快捷键

| 操作 | 键盘 / 鼠标 | 手柄 | 触控（Moonlight） |
| --- | --- | --- | --- |
| 浏览封面 | 方向键 / `WASD` | 十字键 / 左摇杆 | 拖拽滚动、点按选中 |
| 启动 / 停止游戏 | `Enter` / `Space` / 双击封面 | `A` | 点击「开始游戏」 |
| 游戏独立设置 | `X` / 右键封面 | `X` | 长按封面 |
| 收藏 / 取消收藏 | `Y` | `Y` | 点击收藏按钮 |
| 切换分类 | `Q` / `E` / `[` `]` | `LB` / `RB` | 横滑分类栏 / 点按标签 |
| 全局设置 | `Tab` / `M` | `Menu` / `Start` | 点击顶栏设置图标 |
| 切换全屏 | `F11` / `Alt+Enter` | — | 全局设置 / 顶栏按钮 |
| 返回 / 关闭抽屉 | `Esc` | `B` | 点击底部 HUD「返回」 |

---

## 便携数据目录结构

`roha` 将全部配置、分类与游戏数据保存在可执行文件同级目录的 `data.json` 中，封面图存放在 `covers/` 目录：

```text
roha/
├── roha.exe
├── data.json
└── covers/
    └── example.png
```

`data.json` 单条游戏记录示例：

```json
{
  "id": "game-01",
  "title": "示例游戏",
  "category": "standalone",
  "platform": "独立版",
  "exe_path": "D:\\Games\\ExampleGame\\game.exe",
  "work_dir": "D:\\Games\\ExampleGame",
  "launch_args": "-dx12",
  "run_as_admin": false,
  "cover_file": "covers/example.png",
  "favorite": true
}
```

---

## 内置 MCP 服务

启动 `roha` 后，内置 MCP 服务默认运行在 `http://127.0.0.1:24680/mcp`（同时兼容 `/sse` 与 `/health`），可在任意 MCP 客户端中直接接入：

```json
{
  "mcpServers": {
    "roha": {
      "url": "http://127.0.0.1:24680/mcp"
    }
  }
}
```

### 可用工具（26 个）

- **游戏库与启动**：`get_state`、`list_games`、`get_game`、`select_game`、`launch_game`、`stop_game`、`add_game`、`update_game`、`delete_game`、`toggle_favorite`、`open_game_folder`、`detect_game_exe`、`scan_directory`
- **分类与搜索**：`list_categories`、`select_category`、`add_category`、`rename_category`、`move_category`、`delete_category`、`set_search`
- **设置、界面与窗口**：`get_settings`、`update_settings`、`set_drawer`、`navigate`、`window_control`（支持 `minimize`、`maximize`、`restore`、`toggle_maximize`、`toggle_fullscreen`、`show`、`hide`、`quit`）、`play_sound`

### 可用资源（3 个）

- `roha://state` — 启动器完整运行状态快照
- `roha://games` — 全部游戏库列表
- `roha://categories` — 全部分类配置

---

## 构建与开发

### 环境要求

- Go `1.26+`（MyGo 工具链通过 `go.mod` 中的 `tool` 指令自动管理）

### 常用命令

```bash
# 静态检查与响应式 UI 规范检查
go tool mygo vet .

# 运行全部竞态测试
go test -v -race ./...

# 编译 Windows amd64 发布版（纯 GPU 加速，无控制台黑框）
go tool mygo build -platform windows/amd64 -skip-installer
```

编译产物位于 `build/windows-amd64/roha.exe`。

---

## 开源协议

[MITNC-1.0 (MIT + NO CLAUDE)](./LICENSE) © 2026 suchangv
