# Cuesor 桌面版验证

本文记录 Go + MyGo 原生 UI 重构后的验证结果。日期使用 Asia/Hong_Kong 时区。

## 2026-12-21 本轮验证

### 环境

- Windows 11 Pro 10.0.26300，200% 缩放；Windows Terminal 1.25.3521.0。
- Go 1.27.5 windows/amd64；MyGo `v1.0.0-beta.14`（`go.mod` 与 `go tool mygo` 固定版本）。
- 当前交互式桌面会话中的验证进程处于高完整性级别（管理员令牌）。因此本轮没有复测非管理员进程接入普通 Windows Terminal、管理员终端被拦截提示以及 UAC 授权弹窗。
- 未执行注销/重新登录来验证登录启动项；已通过注册表往返测试检查写入内容并在测试后恢复原值。

### 构建与打包

- `go tool mygo build -skip-installer` 通过 MyGo CLI 生成 `artifacts/bin/release/windows-amd64/Cuesor.exe`，文件属性版本 `0.3.0`、产品名 `Cuesor`，SHA-256 `5389BE4147EE022F278041CC8CB258EB4BC5FF51499F1518D1069E5153C7ED01`。验证时（旧脚本路径）的同一哈希二进制与此产物一致。
- `go tool mygo dev` 是 MyGo 官方开发模式；独立调试二进制用 `go build -trimpath -ldflags "-H=windowsgui" -o artifacts/bin/debug/Cuesor.exe .` 生成。`tools/package-desktop.ps1` 生成 `artifacts/Cuesor-portable/`（`Cuesor.exe` 与 `使用说明.txt`）。
- 单个可执行文件包含设置窗口、托盘、后台控制器和 `_auto-worker` 子进程；不再生成或依赖 `cuesor-engine.exe`。

### 单元测试与静态检查

- `go vet ./...` 通过。
- `go test ./internal/...` 通过 33 项测试、1 项注册表测试默认跳过；覆盖 IME 模式分类与颜色序列、`ColorState`、设置加载/旧格式迁移/六组独立配色/原子替换与读快照、进程身份与命令行转义、窗口与 worker 错误处理、中英文文案、原生 UI 视图交互与保存失败回滚、提交设置时的注册表回滚逻辑。
- `CUESOR_REGISTRY_TEST=1 go test ./internal/winapi -run TestRegistryEntriesRoundTripAndRestore` 通过：实际写入并删除 HKCU Run 的 `Cuesor` 值（包含 `--background`）和 `AppCompatFlags\Layers` 的 `~ RUNASADMIN` 值，测试结束时恢复原有 Run 值。
- `pwsh -NoProfile -File tools/check-settings-storage.ps1` 通过：在真实 `%LOCALAPPDATA%\Cuesor` 目录连续创建和替换诊断 JSON 成功。

### 真实窗口自动化验证

`tools/verify.ps1` 使用隔离的 `CUESOR_DATA_DIR`，通过无句柄继承的 `CreateProcessW` 启动被测 `Cuesor.exe`，用 Windows UI Automation 驱动 MyGo 原生界面控件，并保存截图、UIA 树和 JSON 快照。最终构建的 `go-final-162258` 运行中 `Launch`/`Doctor` 与六条 `Drive` 流程全部通过，随后 `Cleanup` 正常退出，`forced_pids` 为空：

| 流程 | 结果 |
| --- | --- |
| Launch / Doctor | 通过。窗口、托盘、后台控制器和 worker 就绪；`runtime.json` 中 `controller_pid` 等于 GUI PID，每个 `worker_pids` 条目都是同一 `Cuesor.exe` 路径下 GUI 的子进程，worker 数与会话数一致，`errors` 为空。本轮发现 4–6 个 Nu 会话。 |
| Appearance | 通过。用 UIA 选择浅色/深色/系统/深色，`settings.json` 的 `appearance` 与选中状态一致，截图确认原生 UI 明暗主题切换；`--quit` 重启后深色选择保留。 |
| Colors | 通过。依次选择六组配色，在 MyGo 取色面板的 Hex 输入框设置十二个独立颜色，确认 `color_schemes` 独立保存且界面显示对应十六进制值；关闭取色面板不改变颜色；重启后逐组核对；重置当前组恢复 `#A18072` / `#3E63DD`，其他组不变，随后重置按钮变为不可用。 |
| Pause | 通过。切换输入指示开关后 `enabled` 保存且界面显示“已暂停”，再次切换恢复。 |
| Tray | 通过。发送 `WM_CLOSE` 后设置窗口隐藏、GUI 与全部 worker 存活；再次启动 `Cuesor.exe` 退出码为 0 且原窗口恢复显示；`Cuesor.exe --quit` 使 GUI 与全部 worker 正常退出（138 ms 级别，无强杀）。未自动验证 Explorer 托盘菜单的真实鼠标手势。 |
| Window | 通过。调整窗口到小于最小值时被限制在 760 × 520 DIP 以上；调整到 920 × 640 DIP 后正常退出，`window-state.json` 保存对应逻辑尺寸，重启后外框尺寸在 2 物理像素内恢复。 |
| Background | 通过。`--background` 启动时窗口保持隐藏、后台控制器仍接入终端；再次启动 `Cuesor.exe` 后窗口显示。 |

证据保存在 `artifacts/verify/go-final-162258/evidence/`（被 `.gitignore` 忽略），包含 `actions.jsonl`、`verdict.json`、`cleanup.json`、各步骤截图、`*.uia.json` 和 `*.settings.json` / `*.runtime.json` / `*.window-state.json`。

### 真实 Windows Terminal 光标颜色观察

在最终构建上用独立 `CUESOR_DATA_DIR` 以 `--background` 启动 Cuesor，并新建一个独立的 Windows Terminal 窗口运行 `cmd.exe`：

- 微软拼音中文组字状态（输入 `a` 出现候选窗）下，光标块为默认中文色 `#F76B15`（橙色）。
- 切换到英文状态后，光标块为默认英文色 `#0090FF`（蓝色）。
- 运行 `Cuesor.exe --quit` 后所有 Cuesor 进程退出；测试终端窗口已关闭。

本轮观察覆盖微软拼音和美式英文键盘、单个测试终端窗口；其他输入法、多窗口同时切换、WSL/SSH/TUI 仍未覆盖。截图位于临时目录（`cuesor-final-*-crop.png`），未纳入版本控制。

### 未验证或需要人工确认的限制

- 非管理员模式下的终端发现、管理员终端的 `elevated_terminal_pids` 提示和“以管理员身份重新启动”的 UAC 确认流程，需要在普通权限桌面中手动验证；代码路径与旧版 Rust 实现保持一致，并已通过注册表写入/删除测试。
- 登录启动项只完成注册表写入/删除往返测试，未实际注销/登录；Explorer 托盘双击与右键菜单的真实鼠标操作需要人工确认（窗口隐藏/恢复和 worker 生命周期已自动验证）。
- 首次从旧版 `window.json` 初始化窗口尺寸的旅程未在真实 GUI 中单独执行；`LoadWindowSize` 有单元测试覆盖。
