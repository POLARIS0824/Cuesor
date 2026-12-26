// Package i18n holds the user-visible strings of the tray, window chrome and
// settings view.
package i18n

import (
	"fmt"
	"os"
	"strings"
)

type Locale string

const (
	ZhCn Locale = "zh-cn"
	EnUs Locale = "en-us"
)

// Current picks the locale from CUESOR_LANG, defaulting to Simplified Chinese
// as earlier releases did.
func Current() Locale {
	if value, ok := os.LookupEnv("CUESOR_LANG"); ok {
		switch strings.ToLower(value) {
		case "en", "en-us":
			return EnUs
		case "zh", "zh-cn":
			return ZhCn
		}
	}
	return ZhCn
}

func pick(locale Locale, zh, en string) string {
	if locale == EnUs {
		return en
	}
	return zh
}

var (
	schemeNamesZh = [6]string{"经典", "珊瑚", "暮紫", "极光", "柔粉", "暖砂"}
	schemeNamesEn = [6]string{"Classic", "Coral", "Dusk", "Aurora", "Rose", "Sand"}
)

func SchemeNames(locale Locale) [6]string {
	if locale == EnUs {
		return schemeNamesEn
	}
	return schemeNamesZh
}

func TrayTooltip(locale Locale) string {
	return pick(locale, "Cuesor 单击打开设置，右键打开菜单", "Cuesor: Click to open settings, right-click for menu")
}

func TrayErrorIcon(locale Locale) string {
	return pick(locale, "无法创建托盘图标", "Failed to create tray icon")
}

func ErrorElevationFailed(locale Locale) string {
	return pick(locale, "未切换到管理员模式（可能取消了授权）", "Failed to switch to administrator mode (permission may have been denied)")
}

func TrayMenuOpenSettings(locale Locale) string {
	return pick(locale, "打开设置", "Open Settings")
}

func TrayMenuPause(locale Locale) string {
	return pick(locale, "暂停指示", "Pause Indication")
}

func TrayMenuResume(locale Locale) string {
	return pick(locale, "恢复指示", "Resume Indication")
}

func TrayMenuExit(locale Locale) string {
	return pick(locale, "退出 Cuesor", "Exit Cuesor")
}

func WindowTitle(locale Locale) string {
	return pick(locale, "Cuesor 设置", "Cuesor Settings")
}

func NoticeControllerStopped(locale Locale) string {
	return pick(locale, "后台已停止，请退出后重新打开；可查看运行记录排查。", "Background service has stopped. Please exit and reopen Cuesor; inspect logs to troubleshoot.")
}

func NoticeAutoSaved(locale Locale) string {
	return pick(locale, "设置自动保存", "Settings saved automatically")
}

func NoticeSaved(locale Locale) string {
	return pick(locale, "设置已保存", "Settings saved")
}

func NoticeSaveFailed(locale Locale, err error) string {
	return pick(locale, "保存失败：", "Failed to save settings: ") + err.Error()
}

func NoticeErrorPrefix(locale Locale) string {
	return pick(locale, "错误：", "Error: ")
}

func NoticeElevationPrompt(locale Locale) string {
	return pick(locale, "请处理 Windows 的管理员授权提示。", "Please respond to the Windows administrator prompt.")
}

func AppearanceSystem(locale Locale) string {
	return pick(locale, "系统", "System")
}

func AppearanceLight(locale Locale) string {
	return pick(locale, "浅色", "Light")
}

func AppearanceDark(locale Locale) string {
	return pick(locale, "深色", "Dark")
}

func AppearanceLabel(locale Locale) string {
	return pick(locale, "外观", "Appearance")
}

func AccessibilityAppearance(locale Locale, label string) string {
	return pick(locale, "外观："+label, "Appearance: "+label)
}

func ColorEditorChineseLabel(locale Locale) string {
	return pick(locale, "中文输入", "Chinese input")
}

func ColorEditorChineseSample(locale Locale) string {
	return pick(locale, "输入一些文字", "Type some text")
}

func ColorEditorEnglishLabel(locale Locale) string {
	return pick(locale, "英文输入", "English input")
}

func ColorEditorEnglishSample(locale Locale) string {
	return pick(locale, "echo hello", "echo hello")
}

func colorCustomButtonBase(locale Locale) string {
	return pick(locale, "自定义颜色", "Custom color")
}

func ColorCustomButton(locale Locale) string {
	return colorCustomButtonBase(locale) + "…"
}

func AccessibilityCustomColor(locale Locale, label string) string {
	base := colorCustomButtonBase(locale)
	return pick(locale, base+"，"+label+"光标", base+", "+label+" cursor")
}

func SchemeSelectorTitle(locale Locale) string {
	return pick(locale, "配色方案", "Color Schemes")
}

func SchemeSelectorHint(locale Locale) string {
	return pick(locale, "左侧为中文，右侧为英文", "Left: Chinese, Right: English")
}

func SchemeResetButton(locale Locale) string {
	return pick(locale, "重置当前配色", "Reset current scheme")
}

func AccessibilityScheme(locale Locale, index int, name string) string {
	return pick(locale, fmt.Sprintf("配色%d：%s", index, name), fmt.Sprintf("Scheme %d: %s", index, name))
}

func BannerSeverityError(locale Locale) string {
	return pick(locale, "错误", "Error")
}

func BannerSeverityWarning(locale Locale) string {
	return pick(locale, "警告", "Warning")
}

func AlertStoppedTitle(locale Locale) string {
	return pick(locale, "后台连接已停止", "Background connection stopped")
}

func AlertStoppedDetail(locale Locale) string {
	return pick(locale, "请从系统托盘退出，再重新打开 Cuesor。", "Please exit from system tray and restart Cuesor.")
}

func AlertAdminTitle(locale Locale) string {
	return pick(locale, "管理员终端需要授权", "Administrator terminal requires elevation")
}

func AlertAdminDetail(locale Locale) string {
	return pick(locale, "以管理员身份重新启动后即可接入。", "Restart as administrator to connect.")
}

func AlertPartialTitle(locale Locale) string {
	return pick(locale, "部分会话未能接入", "Some sessions failed to connect")
}

func AlertPartialDetail(locale Locale) string {
	return pick(locale, "请检查终端权限，或退出后重新打开 Cuesor。", "Please check terminal permissions, or restart Cuesor.")
}

func AlertPausedTitle(locale Locale) string {
	return pick(locale, "光标指示已暂停", "Cursor indication paused")
}

func AlertWaitingTitle(locale Locale) string {
	return pick(locale, "等待 Windows Terminal", "Waiting for Windows Terminal")
}

func AlertWaitingDetail(locale Locale) string {
	return pick(locale, "打开 Windows Terminal 即可接入", "Open Windows Terminal to connect")
}

func AlertConnectedTitle(locale Locale, count int) string {
	return pick(locale, fmt.Sprintf("已接入 %d 个终端会话", count), fmt.Sprintf("%d terminal session(s) connected", count))
}

func ShellCmdDisplay(locale Locale) string {
	return pick(locale, "命令提示符", "Command Prompt")
}

func MoreSessionsConnected(locale Locale, remaining int) string {
	return pick(locale, fmt.Sprintf("另有 %d 个会话已接入", remaining), fmt.Sprintf("%d more session(s) connected", remaining))
}

func BtnRequestingElevation(locale Locale) string {
	return pick(locale, "正在请求授权…", "Requesting elevation…")
}

func BtnRestartElevated(locale Locale) string {
	return pick(locale, "以管理员身份重新启动", "Restart as Administrator")
}

func SectionIndicatorTitle(locale Locale) string {
	return pick(locale, "光标颜色指示", "Cursor Color Indication")
}

func SwitchEnabled(locale Locale) string {
	return pick(locale, "已启用", "Enabled")
}

func SwitchPaused(locale Locale) string {
	return pick(locale, "已暂停", "Paused")
}

func AccessibilityIndicatorSwitch(locale Locale) string {
	return pick(locale, "启用光标颜色指示", "Enable cursor color indication")
}

func SectionAutostartTitle(locale Locale) string {
	return pick(locale, "登录 Windows 时启动", "Launch on Windows startup")
}

func AccessibilityAutostartSwitch(locale Locale) string {
	return SectionAutostartTitle(locale)
}

func SectionAdminTitle(locale Locale) string {
	return pick(locale, "默认以管理员身份启动", "Run as Administrator by default")
}

func SectionAdminDesc(locale Locale) string {
	return pick(locale, "开机自启或直接运行时申请管理员权限，提升对管理员终端与高权限窗口的穿透检测", "Request administrator privileges at startup to improve detection across elevated terminals and windows")
}

func AccessibilityAdminSwitch(locale Locale) string {
	return SectionAdminTitle(locale)
}

func RegionConnectionStatus(locale Locale) string {
	return pick(locale, "连接状态", "Connection Status")
}

func RegionStartupSettings(locale Locale) string {
	return pick(locale, "启动与权限", "Startup and Permissions")
}

func AccessibilityConnectedSessions(locale Locale) string {
	return pick(locale, "已接入的终端会话", "Connected terminal sessions")
}
