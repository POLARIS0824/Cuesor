# Cuesor 技术参考

本文汇集开发、排障与发版所需的稳定参考信息。

## 架构与目录

单个 `Cuesor.exe` 包含设置窗口、系统托盘、后台控制器及隐藏的 `_auto-worker` 子进程（每个接入的终端控制台一个 worker，向 `CONOUT$` 写入 OSC 12 改变光标色）。

| 路径 | 职责 |
| --- | --- |
| `main.go` | 入口、版本号 `appVersion`、单实例锁、`--version` / `--quit` / `discover` / `diagnose` / `_auto-worker` 分发 |
| `internal/desktop/` | MyGo 原生 UI 视图（`view.go`）、信号模型（`model.go`）、窗口与托盘生命周期（`app.go`）、嵌入托盘图标 `tray.png` |
| `internal/engine/` | 终端会话发现（`discover.go`）、后台控制器（`controller.go`）、Console worker（`worker.go`） |
| `internal/ime/` | 输入法中英文状态分类与 OSC 12 光标色序列生成、防控制字符注入 |
| `internal/settings/` | 配置读写、校验、六组默认配色、旧格式迁移与 Windows 原子替换 |
| `internal/winapi/` | Windows API 封装：进程身份、提权检测、注册表（HKCU Run、`AppCompatFlags\Layers`）、控制台操作 |
| `internal/i18n/` | 中英文界面文案 |
| `tools/genicon/` | 纯 Go 零依赖图标生成器（同时生成 `internal/desktop/tray.png`、`resources/icon.png`、`resources/app.ico`） |
| `resources/` | 打包图标 `app.ico` 与 `icon.png` |

## 命令行参数

| 参数 | 行为 |
| --- | --- |
| `--background` | 启动后隐藏设置窗口，仅驻留托盘并接入终端；登录启动项使用该参数 |
| `--quit` | 通过单实例通道请求正在运行的实例正常退出并恢复光标颜色；无实例运行时直接退出 |
| `--no-elevate` | 忽略“默认以管理员身份启动”，用于排障 |
| `--wait-for <pid>` | 提权重启时等待旧实例退出后再启动 |
| `discover <path>` | 导出终端会话 JSON 数组到指定路径后退出（不启动 GUI） |
| `diagnose <path>` | 导出会话与需要管理员权限的终端 PID 到指定路径后退出（不启动 GUI） |
| `--version` | 输出 `Cuesor <version>`（控制台运行时可见） |

在 PowerShell 中调用 GUI 子系统程序的诊断命令需使用 `-Wait` 等待报告写完：

```powershell
$exe = (Resolve-Path .\artifacts\bin\release\windows-amd64\Cuesor.exe).Path
Start-Process -FilePath $exe -ArgumentList @('diagnose', (Join-Path $PWD 'diagnose.json')) -Wait -NoNewWindow
```

## 环境变量

| 变量 | 说明 |
| --- | --- |
| `CUESOR_DATA_DIR` | 覆盖默认配置目录 `%LOCALAPPDATA%\Cuesor\`（必须为绝对路径；以管理员身份运行时会被忽略，改用 Windows Known Folder API 解析默认目录） |
| `CUESOR_LANG` | 设 `en` 使用英文界面，否则默认中文 |
| `CUESOR_REGISTRY_TEST` | 非空时启用 `TestRegistryEntriesRoundTripAndRestore`（实际写入并恢复 HKCU 注册表项） |

## 配置文件与运行状态

默认目录为 `%LOCALAPPDATA%\Cuesor\`：

| 文件 | 内容 |
| --- | --- |
| `settings.json` | `enabled`、登录启动偏好、默认管理员、`appearance`（`system` / `light` / `dark`）、`color_schemes`（6 组）和 `active_scheme` |
| `window-state.json` | MyGo `StateKey: "settings"` 保存的窗口位置、尺寸和最大化状态 |
| `runtime.json` | `controller_pid`（当前 GUI PID）、已接入会话、`worker_pids`、`errors` 和 `elevated_terminal_pids` |
| `last-worker-error.json` | 最近一次 worker 启动失败记录；后台读取一次后删除 |
| `window.json` | 旧版窗口尺寸文件；仅在 `window-state.json` 不存在时读取一次作为初始尺寸，不再写入 |

兼容性与校验规则：

- 新配置只保存在 `color_schemes[active_scheme]`，不再写入顶层 `chinese_color` / `english_color`。读取旧格式时会将其导入当前选中组（无配色数组时导入第一组），启动保存后完成迁移；旧字段 `obsidian_enabled` 会被忽略。
- 写入前校验全部十二个颜色值；JSON 格式错误、无效颜色或越界下标会阻止加载，不会用默认值覆盖原文件。
- 保存失败时界面状态与相关注册表改动会回滚。

## 默认配色方案

默认值取自 Radix 色板（光标颜色不随明暗主题变化）：

| 编号 | 名称 | 中文光标 | 英文光标 |
| --- | --- | --- | --- |
| 1 | 经典 | `#F76B15` | `#0090FF` |
| 2 | 珊瑚 | `#E54D2E` | `#12A594` |
| 3 | 暮紫 | `#6E56CF` | `#FFC53D` |
| 4 | 极光 | `#30A46C` | `#00A2C7` |
| 5 | 柔粉 | `#D6409F` | `#86EAD4` |
| 6 | 暖砂 | `#A18072` | `#3E63DD` |

## 常用维护命令

```bash
# 重新生成全部图标（tray.png / icon.png / app.ico）
go run ./tools/genicon

# 格式化与静态检查
gofmt -l .
go vet ./...
go test ./...

# Windows 上额外验证注册表往返写入（会写入并恢复 HKCU Run 与 AppCompatFlags\Layers）
CUESOR_REGISTRY_TEST=1 go test ./internal/winapi -run TestRegistryEntriesRoundTripAndRestore
```

### 发版检查清单

1. 同步更新 `main.go` 中的 `appVersion` 与 `mygo.json` 中的 `version`。
2. 在 Windows 上确认 `gofmt -l .`、`go vet ./...`、`go test ./...` 全部通过。
3. 确认上述改动已合入 `main` 并通过 [CI](https://github.com/POLARIS0824/Cuesor/actions/workflows/ci.yml)。
4. 手动冒烟测试（自动化单测无法替代）：
   - 真实 Windows Terminal 窗口中切换中英文，观察光标变色与退出后恢复；
   - 非管理员桌面下打开管理员终端时的拦截提示与 UAC 提权重启；
   - Explorer 托盘图标双击、右键暂停/恢复/退出；
   - 开启登录启动后的注销/重新登录行为。
5. 核对 `runtime.json` 中 `controller_pid` 等于 GUI PID、每个 `worker_pids` 条目为同一 `Cuesor.exe` 路径下的子进程且无报错。
6. 推送 `v<version>` tag，由 `.github/workflows/release.yml` 自动校验版本号、构建便携 ZIP、生成 `SHA256SUMS.txt` 并发布 GitHub Release（自动生成 Release Notes）。
