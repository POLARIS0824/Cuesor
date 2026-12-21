# Cuesor

[![CI](https://github.com/POLARIS0824/Cuesor/actions/workflows/ci.yml/badge.svg)](https://github.com/POLARIS0824/Cuesor/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/POLARIS0824/Cuesor)](https://github.com/POLARIS0824/Cuesor/releases)
[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)

Cuesor 由 cue（提示）和 cursor（光标）组合而成，用光标颜色提示 Windows Terminal 当前的中文或英文输入状态。默认中文为橙色（`#F76B15`），英文为蓝色（`#0090FF`）。

使用 Go 与 [MyGo](https://github.com/egoist/mygo) 原生 UI 构建，单个 `Cuesor.exe` 同时包含设置窗口、托盘和后台组件，无需修改 shell 配置，也不依赖 WebView2。

![Cuesor 设置界面，包含光标配色、外观和连接状态](docs/images/settings-light.png)

## 特性

- 自动接入已有和新开的 Windows Terminal 会话，失去焦点或无法识别输入状态时自动恢复终端主题色。
- 六组可独立编辑的配色方案，支持内置取色面板和 Hex（`#RRGGBB`）直接输入，支持单组重置。
- 支持系统 / 浅色 / 深色外观，窗口尺寸与位置自动持久化。
- 单实例运行、关闭窗口驻留托盘、开机自启（HKCU Run）及可选管理员模式。
- 中英文界面（默认中文，可用 `CUESOR_LANG=en` 切换英文）。

## 安装与使用

从 [GitHub Releases](https://github.com/POLARIS0824/Cuesor/releases) 下载 `Cuesor-v*-windows-amd64.zip`（附 `SHA256SUMS.txt` 可校验完整性），解压后直接运行 `Cuesor.exe` 即可（单文件，无需安装运行库）。

日常操作都在设置窗口与系统托盘中完成：

- **配色**：选择六组配色之一，点击 **自定义颜色…** 编辑中英文颜色（支持直接输入 `#RRGGBB`）。**重置当前配色** 仅重置当前组。
- **外观**：右上角切换 **系统** / **浅色** / **深色**。
- **登录启动**：开启 **登录 Windows 时启动** 后，登录后会自动驻留托盘。
- **管理员终端**：若检测到需要提权的终端，可在状态提示里点击 **以管理员身份重新启动**，或开启 **默认以管理员身份启动**。
- **托盘与退出**：关闭设置窗口后程序继续在后台运行；双击托盘图标重新打开设置，右键菜单可暂停、恢复或退出；也可再次运行 `Cuesor.exe` 唤出窗口，或运行 `Cuesor.exe --quit` 正常退出。

配置与状态文件默认保存在 `%LOCALAPPDATA%\Cuesor\`。如需卸载：先退出托盘中的 Cuesor，在设置中关闭登录启动与默认管理员（或手动清理注册表项），再删除 `Cuesor.exe` 与 `%LOCALAPPDATA%\Cuesor\`。

## 从源码构建

需要 Windows、Windows Terminal 以及 Go 1.27 或更高版本。MyGo CLI 通过 `go.mod` 的 `tool` 指令固定在 `v1.0.0-beta.14`，无需全局安装，也不需要 cgo、C/C++ 工具链或着色器编译器（首次构建需联网下载模块）。

```powershell
# 运行单元测试与静态检查
go vet ./...
go test ./...

# 构建带图标与版本资源的发布版 exe（输出在 artifacts\bin\release\windows-amd64\Cuesor.exe）
go tool mygo build -skip-installer

# 生成安装包（需 NSIS）
go tool mygo build

# 开发模式（修改 Go 文件后自动重建）
go tool mygo dev
```

重建前需先退出正在运行的 Cuesor，否则 Windows 会锁定 exe 文件。

## 使用范围与已知限制

- 同一 Windows Terminal 窗口中的分屏共用当前输入状态；主动修改光标颜色的程序可能覆盖指示色。
- 已实测微软拼音和美式英文键盘；其他输入法、多窗口同时切换、WSL、SSH 和部分 TUI 尚未全面验证。
- 仅面向 Windows Terminal。

CLI 参数、环境变量、配置文件结构、默认配色与架构细节见 [技术参考](docs/REFERENCE.md)。

## 许可证

本项目基于 [MIT License](LICENSE) 开源。
