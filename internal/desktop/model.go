//go:build windows

// Package desktop wires the MyGo application shell, tray and native-UI
// settings view to the engine.
package desktop

import (
	"fmt"
	"slices"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/POLARIS0824/Cuesor/internal/engine"
	"github.com/POLARIS0824/Cuesor/internal/i18n"
	"github.com/POLARIS0824/Cuesor/internal/ime"
	"github.com/POLARIS0824/Cuesor/internal/settings"
)

// StatusSummary is the comparable part of the engine's runtime report that
// drives the alert.
type StatusSummary struct {
	SessionCount    int
	ErrorCount      int
	ElevatedBlocked bool
	Stopped         bool
}

// SessionInfo is one active session row.
type SessionInfo struct {
	Shell string
	PID   uint32
}

// ViewModel owns the settings signals and the persist/rollback rules. All
// methods run on the UI's main thread; signals are changed from goroutines
// only through the window's Update/Post queue.
type ViewModel struct {
	locale   i18n.Locale
	elevated bool
	options  settings.Settings

	enabled      *ui.Signal[bool]
	appearance   *ui.Signal[int]
	autoStart    *ui.Signal[bool]
	runAsAdmin   *ui.Signal[bool]
	activeScheme *ui.Signal[int]
	schemes      *ui.Signal[[6]settings.ColorScheme]
	chineseColor *ui.Signal[style.Color]
	englishColor *ui.Signal[style.Color]
	notice       *ui.Signal[string]
	noticeError  *ui.Signal[bool]
	elevating    *ui.Signal[bool]
	status       *ui.Signal[StatusSummary]
	sessions     *ui.Signal[[]SessionInfo]

	// commit applies registry side effects and saves settings.json. It is
	// called only for validated changes; the ViewModel updates its own state
	// and signals only after commit succeeds.
	commit           func(next settings.Settings) error
	requestElevation func()
	quit             func()
	applyTheme       func(settings.Appearance)
}

func NewViewModel(
	locale i18n.Locale,
	options settings.Settings,
	elevated bool,
	commit func(settings.Settings) error,
	requestElevation func(),
	quit func(),
	applyTheme func(settings.Appearance),
) *ViewModel {
	active := options.ActiveColors()
	m := &ViewModel{
		locale:           locale,
		elevated:         elevated,
		options:          options,
		enabled:          ui.NewSignal(options.Enabled),
		appearance:       ui.NewSignal(appearanceIndex(options.Appearance)),
		autoStart:        ui.NewSignal(options.AutoStart),
		runAsAdmin:       ui.NewSignal(options.RunAsAdmin),
		activeScheme:     ui.NewSignal(options.ActiveScheme),
		schemes:          ui.NewSignal(options.ColorSchemes),
		chineseColor:     ui.NewSignal(style.Hex(active.ChineseColor)),
		englishColor:     ui.NewSignal(style.Hex(active.EnglishColor)),
		notice:           ui.NewSignal(i18n.NoticeAutoSaved(locale)),
		noticeError:      ui.NewSignal(false),
		elevating:        ui.NewSignal(false),
		status:           ui.NewSignal(StatusSummary{}),
		sessions:         ui.NewSignalFunc([]SessionInfo(nil), slices.Equal),
		commit:           commit,
		requestElevation: requestElevation,
		quit:             quit,
		applyTheme:       applyTheme,
	}
	return m
}

func appearanceIndex(a settings.Appearance) int {
	switch a {
	case settings.AppearanceLight:
		return 1
	case settings.AppearanceDark:
		return 2
	default:
		return 0
	}
}

func appearanceFromIndex(index int) settings.Appearance {
	switch index {
	case 1:
		return settings.AppearanceLight
	case 2:
		return settings.AppearanceDark
	default:
		return settings.AppearanceSystem
	}
}

// Options returns the committed settings. Main thread only.
func (m *ViewModel) Options() settings.Settings {
	return m.options
}

// Locale returns the display locale.
func (m *ViewModel) Locale() i18n.Locale { return m.locale }

// Elevated reports whether the current process already has an elevated token.
func (m *ViewModel) Elevated() bool { return m.elevated }

func (m *ViewModel) setNotice(text string, isError bool) {
	m.notice.Set(text)
	m.noticeError.Set(isError)
}

func (m *ViewModel) syncSignals() {
	m.enabled.Set(m.options.Enabled)
	m.appearance.Set(appearanceIndex(m.options.Appearance))
	m.autoStart.Set(m.options.AutoStart)
	m.runAsAdmin.Set(m.options.RunAsAdmin)
	m.activeScheme.Set(m.options.ActiveScheme)
	m.schemes.Set(m.options.ColorSchemes)
	active := m.options.ActiveColors()
	m.chineseColor.Set(style.Hex(active.ChineseColor))
	m.englishColor.Set(style.Hex(active.EnglishColor))
}

// Persist commits next, then mirrors it into the signals and theme. On
// failure the previous settings remain active and the error is shown in the
// footer.
func (m *ViewModel) Persist(next settings.Settings) bool {
	if err := next.Validate(); err != nil {
		m.setNotice(i18n.NoticeSaveFailed(m.locale, err), true)
		return false
	}
	if m.commit != nil {
		if err := m.commit(next); err != nil {
			m.setNotice(i18n.NoticeSaveFailed(m.locale, err), true)
			return false
		}
	}
	m.options = next
	m.syncSignals()
	if m.applyTheme != nil {
		m.applyTheme(next.Appearance)
	}
	m.setNotice(i18n.NoticeSaved(m.locale), false)
	return true
}

// ToggleEnabled flips the indicator from the tray menu.
func (m *ViewModel) ToggleEnabled() {
	next := m.options
	next.Enabled = !next.Enabled
	m.Persist(next)
}

func (m *ViewModel) selectScheme(index int) {
	next := m.options
	next.SelectScheme(index)
	m.Persist(next)
}

func (m *ViewModel) resetActiveScheme() {
	next := m.options
	next.ResetActiveScheme()
	m.Persist(next)
}

// Elevate asks Windows to restart the app elevated.
func (m *ViewModel) Elevate() {
	if m.elevating.Peek() {
		return
	}
	m.elevating.Set(true)
	m.setNotice(i18n.NoticeElevationPrompt(m.locale), false)
	if m.requestElevation != nil {
		m.requestElevation()
	}
}

// ElevationFinished handles the result of the elevated restart attempt. A
// successful launch makes this instance quit so the new one can take over.
func (m *ViewModel) ElevationFinished(err error) {
	m.elevating.Set(false)
	if err == nil {
		if m.quit != nil {
			m.quit()
		}
		return
	}
	m.setNotice(i18n.ErrorElevationFailed(m.locale), true)
}

// UpdateRuntime applies an engine report. Main thread only.
func (m *ViewModel) UpdateRuntime(status engine.RuntimeStatus) {
	summary := StatusSummary{
		SessionCount:    len(status.Sessions),
		ErrorCount:      len(status.Errors),
		ElevatedBlocked: len(status.ElevatedTerminalPIDs) > 0,
		Stopped:         m.status.Peek().Stopped,
	}
	m.status.Set(summary)
	rows := make([]SessionInfo, 0, len(status.Sessions))
	for _, session := range status.Sessions {
		rows = append(rows, SessionInfo{Shell: session.Shell, PID: session.ShellPID})
	}
	m.sessions.Set(rows)
}

// MarkControllerStopped records that the in-process controller exited while
// the app was still running.
func (m *ViewModel) MarkControllerStopped() {
	summary := m.status.Peek()
	summary.Stopped = true
	m.status.Set(summary)
	m.setNotice(i18n.NoticeControllerStopped(m.locale), true)
}

func colorHex6(c style.Color) string {
	return fmt.Sprintf("#%02X%02X%02X", c.R, c.G, c.B)
}

func schemeFromHex(hex string) (uint32, bool) {
	color, err := ime.ParseColor(hex)
	if err != nil {
		return 0, false
	}
	return uint32(color), true
}

func shellDisplay(shell string, locale i18n.Locale) string {
	switch strings.ToLower(shell) {
	case "nu.exe":
		return "Nushell"
	case "powershell.exe", "pwsh.exe":
		return "PowerShell"
	case "cmd.exe":
		return i18n.ShellCmdDisplay(locale)
	default:
		return shell
	}
}
