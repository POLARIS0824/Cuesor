# Cuesor

Cuesor 由 cue（提示）和 cursor（光标）组合而成，用光标颜色提示 Windows Terminal 当前的中文或英文输入状态。默认中文为橙色，英文为蓝色，支持六组可编辑配色、明暗外观、托盘运行和登录启动。

界面使用 [MyGo](https://github.com/egoist/mygo) 原生 UI（`ui` 包），核心逻辑同样使用 Go。单个 `Cuesor.exe` 同时包含设置窗口、托盘和后台组件，不再需要单独的 `cuesor-engine.exe`。

![Cuesor 设置界面，包含光标配色、外观和连接状态](docs/images/settings-light.png)

## 构建并启动

需要 Windows、Windows Terminal、Go 1.27 或更高版本和 PowerShell 7。MyGo 版本固定在 `v1.0.0-beta.14`；构建不需要 cgo、C/C++ 工具链或着色器编译器，首次构建需要联网下载 Go 模块。

在项目根目录运行以下命令（PowerShell 7 或任意终端均可；MyGo CLI 已通过 `go.mod` 的 `tool` 指令固定版本，不需要全局安装）：

```powershell
go tool mygo build -skip-installer
.\artifacts\bin\release\windows-amd64\Cuesor.exe
```

release 构建由 MyGo 工具链读取 `mygo.json` 生成，带图标、版本资源（`0.3.0`）和单实例所需的包信息，输出在 `artifacts\bin\release\windows-amd64\Cuesor.exe`。不传 `-skip-installer` 时（`go tool mygo build`）还会下载 NSIS 并生成安装包。开发时可用 `go tool mygo dev`（改 Go 文件后自动重建）或快速构建 `go build -trimpath -ldflags "-H=windowsgui" -o artifacts\bin\debug\Cuesor.exe .`。重建前先退出托盘中正在运行的 Cuesor，否则 Windows 会锁定对应的 exe。

运行 `pwsh -NoProfile -File tools/package-desktop.ps1` 可生成 `artifacts/Cuesor-portable/` 便携目录。

程序自动接入已有和新开的 Windows Terminal 会话，无需修改 shell 配置。

## 调整设置

在设置窗口和托盘中完成日常操作。

- 选择配色，点击 **自定义颜色…** 打开取色面板，修改当前组的中英文颜色。可以直接在 **Hex** 输入框里输入 `#RRGGBB`。**重置当前配色** 只影响当前组，当前组已是默认颜色时按钮不可用。
- 在右上角选择 **系统**、**浅色** 或 **深色** 外观。
- 开启 **登录 Windows 时启动**，让程序在登录后驻留托盘（写入 HKCU Run 项）。
- 开启 **默认以管理员身份启动** 会在之后每次启动时申请管理员权限；若检测到管理员终端无法接入，也可以点击状态提示里的 **以管理员身份重新启动** 并确认 Windows 授权提示。
- 关闭设置窗口后程序继续运行。双击托盘图标打开设置，右键菜单可暂停、恢复或退出。也可以在命令行运行 `Cuesor.exe --quit` 让正在运行的实例正常退出。
- 再次启动 `Cuesor.exe` 会唤出已运行实例的设置窗口，不会启动第二份程序。

设置和窗口尺寸自动保存到 `%LOCALAPPDATA%\Cuesor\`。可用环境变量 `CUESOR_DATA_DIR` 指定其他配置目录，用 `CUESOR_LANG=en` 切换为英文界面。窗口位置和尺寸由 MyGo 的 `StateKey` 保存到 `window-state.json`；旧版的 `window.json` 只在首次启动时作为初始尺寸读取。旧版 `settings.json` 中的顶层 `chinese_color` 和 `english_color` 会在首次读取时导入选中配色组，随后按现有格式保存。

## 使用范围

同一 Windows Terminal 窗口中的分屏共用当前输入状态。窗口失去前台焦点或无法识别输入状态时，光标恢复终端主题色。

历史验证覆盖微软拼音和美式英文键盘。其他输入法、WSL、SSH 和全部 TUI 尚未全面验证。主动修改光标颜色的程序可能覆盖指示色。

本版本只面向 Windows Terminal，已移除 Obsidian 插件和本地 WebSocket 桥接。诊断命令和配置文件说明见 [诊断说明](docs/DIAGNOSTICS.md)，界面约定见 [界面参考](docs/GUI_REDESIGN.md)，最近的构建与验证记录见 [桌面版验证](docs/DESKTOP_VALIDATION.md)。
