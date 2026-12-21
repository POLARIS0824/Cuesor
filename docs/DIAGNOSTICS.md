# Cuesor 诊断与配置

日常操作使用 `Cuesor.exe` 的设置窗口和托盘。设置窗口、托盘和后台组件都在同一个 `Cuesor.exe` 中；后台组件使用隐藏的 `_auto-worker` 子进程接入每个终端控制台。

## 导出终端报告

在项目根目录使用 PowerShell 7 运行以下命令。`Cuesor.exe` 是 GUI 子系统程序，PowerShell 直接调用时不会等待它结束；下面用 `Start-Process -Wait` 确保报告写完。

```powershell
$exe = (Resolve-Path .\artifacts\bin\release\windows-amd64\Cuesor.exe).Path
Start-Process -FilePath $exe -ArgumentList @('discover', (Join-Path $PWD 'artifacts\discover.json')) -Wait -NoNewWindow
Start-Process -FilePath $exe -ArgumentList @('diagnose', (Join-Path $PWD 'artifacts\diagnose.json')) -Wait -NoNewWindow
```

`discover` 输出终端会话数组。`diagnose` 同时输出会话和需要管理员权限的终端 PID。报告中的 `shell_pid` 是控制台最早的客户端 PID，可能属于 shell 启动器。与实际进程身份核对后再判断接入情况。

这些命令在 GUI 启动之前处理，不会打开窗口，也不与正在运行的实例冲突。

## 命令行开关

| 参数 | 行为 |
| --- | --- |
| `--background` | 启动后隐藏设置窗口，仅驻留托盘并接入终端；登录启动项使用该参数。 |
| `--quit` | 通过单实例通道请求正在运行的实例正常退出并恢复光标颜色；没有实例运行时直接退出。 |
| `--no-elevate` | 忽略设置里的“默认以管理员身份启动”，用于排障。 |
| `--wait-for <pid>` | 提权重启时先等待旧实例退出，再继续启动。 |
| `discover <path>` / `diagnose <path>` | 写入终端诊断 JSON 报告后退出。 |
| `--version` | 输出 `Cuesor 0.3.0`（在控制台中运行时可见）。 |

## 配置和运行状态

默认目录为 `%LOCALAPPDATA%\Cuesor\`，可用 `CUESOR_DATA_DIR` 指定其他目录。

| 文件 | 内容 |
| --- | --- |
| `settings.json` | 启用状态、登录启动偏好、默认管理员、外观、六组配色和选中组。 |
| `window-state.json` | MyGo `StateKey: "settings"` 保存的窗口位置、尺寸和最大化状态（逻辑像素和物理像素）。 |
| `runtime.json` | 当前 GUI 进程 PID（`controller_pid`）、已初始化的会话、worker PID、接入错误和需要管理员权限的终端 PID。 |
| `last-worker-error.json` | 最近一次 worker 启动失败的记录；后台读取一次后删除。 |
| `window.json` | 旧版窗口尺寸文件；只在新窗口状态不存在时作为初始尺寸读取，不再写入。 |

当前颜色从 `color_schemes[active_scheme]` 读取。新配置不再保存顶层 `chinese_color` 和 `english_color`。读取旧配置时，原先生效的顶层颜色导入选中组，其他组保留。旧配置没有配色数组时导入第一组。启动保存后完成格式转换，旧版程序不支持新格式的完整读取。旧版设置中的 `obsidian_enabled` 字段会被忽略。

JSON 格式错误、无效颜色或越界的选中下标会阻止加载。程序不会以默认设置覆盖这些文件。

## 解释验证结果

`runtime.json` 中的会话和存活 worker 能证明接入状态。所有 worker PID 都应与 GUI 使用同一个 `Cuesor.exe` 路径，并且是 GUI 进程的子进程。证明实际光标变色还需要观察测试终端：2026-12-21 已在本机 Windows Terminal 的测试窗口中用微软拼音和美式英文键盘观察到橙色/蓝色光标切换以及退出后的恢复；GUI 配色预览、构建成功和报告成功均不能替代实际终端观察。
