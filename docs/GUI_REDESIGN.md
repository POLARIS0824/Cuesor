# Cuesor 界面参考与历史检查

设置窗口使用 MyGo `v1.0.0-beta.14` 的原生 UI（`github.com/egoist/mygo/ui` 和 `style` 包），由 MyGo 通过 Direct3D 11 绘制，不使用 WebView2、HTML 或 JavaScript。核心逻辑、设置视图、托盘和后台控制器都在同一个 Go 程序中。

## 控件与布局

| 职责 | 实现 |
| --- | --- |
| 视图模型 | `ui.View` 保留式视图 + `ui.Signal` / `ui.Watch`；`internal/desktop/view.go` |
| 开关（输入指示、登录启动、默认管理员） | `ui.Switch`，带可访问名称 |
| 外观选择 | `ui.Segmented`（系统 / 浅色 / 深色），单选项支持 UIA `SelectionItemPattern` |
| 配色方案选择 | 六个 `ui.Button`，角色设为 `ui.RoleRadio` 并放在 `RoleRadioGroup` 中，颜色块实时跟随配色信号 |
| 颜色编辑 | `ui.ColorWell` 打开内置 `ui.ColorPicker` 弹出面板；面板包含色块、色相/透明度滑条、**Hex** 输入框和预设色 |
| 内容滚动 | `ui.ScrollView` |
| 连接状态 | 原生布局组合的状态卡片，颜色和文案随 `RuntimeStatus` 信号更新 |
| 底栏提示 | 固定底栏，显示“设置自动保存”“设置已保存”或保存/授权错误 |
| 明暗外观 | `mygo.Theme.SetSource`，选择变化后立即切换原生 UI 主题 |
| 窗口 | 880 × 600 逻辑像素，最小 760 × 520；`StateKey: "settings"` 持久化位置和尺寸 |
| 窗口与焦点 | `mygo.NewWindow`、`OnClose` 隐藏到托盘、单实例 `RequestSingleInstanceLock` |

内容按需滚动，底栏固定。设置视图和无窗口测试（`ui.NewTester`）覆盖开关、分段控件、配色选择、颜色信号回滚、状态提示和提权按钮。界面文案使用中英文两套资源（`CUESOR_LANG=en` 为英文）。

## 设置保存

`settings.json` 保存配色、启用状态、登录启动偏好、默认管理员和 `appearance`。外观取值为 `system`、`light` 或 `dark`，默认跟随系统；只有选择 `system` 时 MyGo 才跟随系统主题变化。

`window-state.json` 由 MyGo 保存普通窗口的逻辑和物理尺寸。调整尺寸后在正常退出或关闭窗口时写入，重启时按当前显示器工作区域恢复。旧版 `window.json` 只在首次没有 `window-state.json` 时读取一次作为初始宽高。最大化/最小化不会覆盖普通状态。

配色只保存在 `color_schemes`，由 `active_scheme` 选择当前组。同一配置目录内的旧格式设置会补齐默认外观。只有顶层颜色的旧配置导入第一组；同时包含顶层颜色和配色数组的配置将原先生效的顶层颜色导入选中组，其余组保持原值。下次保存只写入配色数组和选中下标。Cuesor 默认使用 `%LOCALAPPDATA%\Cuesor\`，可通过 `CUESOR_DATA_DIR` 指定其他目录。

任何设置写入前都会校验全部十二个颜色值。保存失败（例如目录只读或磁盘错误）时界面信号回滚到旧值，并在底栏显示错误；登录启动/默认管理员的注册表改动也会回滚，不会留下半保存状态。

## 六组配色

每组独立保存中英文颜色。选中一组会同时应用两种颜色，自定义和重置均只影响当前组。默认值取自 Radix 色板，由项目配对。光标颜色不随应用明暗主题变化，已有自定义颜色保持原值。只有重置当前组才恢复该组默认值。

| 名称 | 中文光标 | 英文光标 |
| --- | --- | --- |
| 经典 | `#F76B15` | `#0090FF` |
| 珊瑚 | `#E54D2E` | `#12A594` |
| 暮紫 | `#6E56CF` | `#FFC53D` |
| 极光 | `#30A46C` | `#00A2C7` |
| 柔粉 | `#D6409F` | `#86EAD4` |
| 暖砂 | `#A18072` | `#3E63DD` |

## 与旧版 GPUI 界面的差异

- 移除 GPUI Kit、Rust 桌面端和系统 `ChooseColorW` 对话框；自定义颜色改由 MyGo 内置取色面板完成，支持直接输入 Hex。
- 移除 Obsidian 联动开关和本地 WebSocket 桥；设置窗口只保留 Windows Terminal 相关选项。
- 移除独立的 `cuesor-engine.exe`；后台控制器作为 `Cuesor.exe` 的协程运行，托盘、单实例、窗口隐藏和主题由 MyGo 提供。
- 保留管理员模式：`run_as_admin` 写入 HKCU `AppCompatFlags\Layers`，状态提示检测需要提权的 Windows Terminal 并通过 `ShellExecuteW("runas")` 重启。

## 2026-12-21 检查记录

`go test ./...` 覆盖核心模型、设置迁移与原子写、Win32 包装和原生 UI 视图/回滚逻辑。`tools/verify.ps1` 在真实窗口中通过 Windows UI Automation 驱动设置控件，并用截图和 JSON 快照留存证据；本轮通过了 Appearance、Colors、Pause、Tray、Window、Background 六条流程和优雅退出后的进程清理，详见 [桌面版验证](DESKTOP_VALIDATION.md)。之前的 GPUI 时代检查记录已被本轮重构取代，不再适用于当前实现。
