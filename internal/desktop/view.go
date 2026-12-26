//go:build windows

package desktop

import (
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/POLARIS0824/Cuesor/internal/i18n"
	"github.com/POLARIS0824/Cuesor/internal/settings"
)

var (
	rootStyle = s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.Palette.Background), s.TextColor(s.Palette.Text))

	headerStyle = s.Of(
		s.Direction(s.Horizontal), s.Align(s.Center), s.Wrap(true), s.Gap(12),
		s.Padding(12, 20), s.BorderWidth(0, 0, 1, 0), s.BorderColor(s.Palette.Border),
	)
	bodyStyle   = s.Of(s.Width(s.Fill), s.Padding(20), s.Gap(16))
	footerStyle = s.Of(
		s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(12),
		s.Padding(12, 20), s.BorderWidth(1, 0, 0, 0), s.BorderColor(s.Palette.Border),
	)
	sectionTitleStyle = s.Of(s.FontSize(20), s.FontWeight(s.Semibold))
	labelStyle        = s.Of(s.FontWeight(s.Semibold))
	mutedStyle        = s.Of(s.TextColor(s.Palette.TextMuted))
	smallMutedStyle   = s.Of(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
	previewBoxStyle   = s.Of(
		s.Width(s.Fill), s.Padding(12), s.Gap(8), s.Radius(8),
		s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
	)
	colorRowStyle  = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Wrap(true), s.Gap(10))
	schemeRowStyle = s.Of(
		s.Width(s.Fill), s.Align(s.Stretch), s.Gap(8),
		s.Columns(s.RepeatAutoFit(s.Fr(1).Min(110))),
	)
	schemeBtnStyle = s.Of(
		s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.Center), s.Gap(6),
		s.Width(s.Fill), s.MinWidth(0),
		s.Padding(6, 14), s.Radius(6),
		s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
		s.Hover(s.Background(s.Palette.SurfaceHover)),
		s.Pressed(s.Background(s.Palette.SurfacePressed)),
		s.Checked(
			s.BorderWidth(1, 1, 3, 1),
			s.FontWeight(s.Semibold),
			s.BorderColor(s.Palette.Accent),
			s.Background(s.Palette.Selection),
		),
	)
	separatorStyle = s.Of(s.Width(s.Fill), s.Height(1), s.Background(s.Palette.Border))
)

type alertInfo struct {
	title       string
	detail      string
	severity    string
	tone        s.Color
	isAlert     bool
	showElevate bool
}

// Render builds the native-UI view. It runs once per window; signals drive
// every value that changes afterwards.
func (m *ViewModel) Render() {
	bindThemes()

	locale := m.locale
	names := i18n.SchemeNames(locale)

	// Editing a switch/segmented control or the color well updates its signal
	// first; the watch commits the new settings and restores the signal if the
	// save fails.
	ui.Watch(func() bool { return m.enabled.Get() }, func(v, _ bool) {
		if v == m.options.Enabled {
			return
		}
		next := m.options
		next.Enabled = v
		if !m.Persist(next) {
			m.enabled.Set(m.options.Enabled)
		}
	})
	ui.Watch(func() int { return m.appearance.Get() }, func(v, _ int) {
		if appearanceFromIndex(v) == m.options.Appearance {
			return
		}
		next := m.options
		next.Appearance = appearanceFromIndex(v)
		if !m.Persist(next) {
			m.appearance.Set(appearanceIndex(m.options.Appearance))
		}
	})
	ui.Watch(func() int { return m.activeScheme.Get() }, func(v, _ int) {
		if v == m.options.ActiveScheme {
			return
		}
		next := m.options
		next.SelectScheme(v)
		if !m.Persist(next) {
			m.activeScheme.Set(m.options.ActiveScheme)
		}
	})
	ui.Watch(func() bool { return m.autoStart.Get() }, func(v, _ bool) {
		if v == m.options.AutoStart {
			return
		}
		next := m.options
		next.AutoStart = v
		if !m.Persist(next) {
			m.autoStart.Set(m.options.AutoStart)
		}
	})
	ui.Watch(func() bool { return m.runAsAdmin.Get() }, func(v, _ bool) {
		if v == m.options.RunAsAdmin {
			return
		}
		next := m.options
		next.RunAsAdmin = v
		if !m.Persist(next) {
			m.runAsAdmin.Set(m.options.RunAsAdmin)
		}
	})
	watchColor := func(chinese bool, signal *ui.Signal[s.Color]) {
		ui.Watch(func() string { return colorHex6(signal.Get()) }, func(hex, _ string) {
			stored := m.options.ActiveColors().EnglishColor
			if chinese {
				stored = m.options.ActiveColors().ChineseColor
			}
			if strings.EqualFold(hex, stored) {
				return
			}
			value, ok := schemeFromHex(hex)
			if !ok {
				signal.Set(s.Hex(stored))
				return
			}
			next := m.options
			next.CustomizeColor(chinese, value)
			if !m.Persist(next) {
				signal.Set(s.Hex(stored))
			}
		})
	}
	watchColor(true, m.chineseColor)
	watchColor(false, m.englishColor)

	ui.Column().Style(rootStyle).Children(func() {
		// Header
		ui.Row().Style(headerStyle).Role(ui.RoleBanner).Children(func() {
			sectionHeading(1, "Cuesor", s.FontSize(16), s.FontWeight(s.Semibold))
			ui.Spacer()
			ui.Segmented(m.appearance,
				i18n.AppearanceSystem(locale),
				i18n.AppearanceLight(locale),
				i18n.AppearanceDark(locale),
			).Label(i18n.AppearanceLabel(locale))
		})

		// Scrollable body
		ui.ScrollView().Style(s.Grow(1), s.MinHeight(0)).Children(func() {
			ui.Column().Style(bodyStyle).Role(ui.RoleMain).Children(func() {
				// Indicator section
				settingsSection("", 16, func(section ui.Element) {
					settingSwitchRow(switchRowConfig{
						title:        i18n.SectionIndicatorTitle(locale),
						titleStyles:  []s.Attr{sectionTitleStyle},
						headingLevel: 2,
						accessLabel:  i18n.AccessibilityIndicatorSwitch(locale),
						signal:       m.enabled,
						onTitle: func(heading ui.Element) {
							section.LabelledBy(heading)
						},
						trailing: func() {
							ui.Text(func() string {
								if m.enabled.Get() {
									return i18n.SwitchEnabled(locale)
								}
								return i18n.SwitchPaused(locale)
							}).Style(smallMutedStyle)
						},
					})

					// Color editors
					ui.Box().Style(s.Width(s.Fill), s.Gap(16), s.Columns(s.RepeatAutoFit(s.Fr(1).Min(260)))).Children(func() {
						m.colorEditor(true)
						m.colorEditor(false)
					})

					// Scheme selector
					describedControlGroup(
						3,
						i18n.SchemeSelectorTitle(locale),
						i18n.SchemeSelectorHint(locale),
						func() {
							ui.Button(i18n.SchemeResetButton(locale)).
								Disabled(func() bool {
									if m.elevating.Get() {
										return true
									}
									active := m.activeScheme.Get()
									schemes := m.schemes.Get()
									defaults := settings.DefaultSchemes()
									if active < 0 || active >= len(defaults) {
										return true
									}
									return schemes[active] == defaults[active]
								}).
								OnClick(m.resetActiveScheme)
						},
						func() ui.Element {
							seg := ui.SegmentedBase(m.activeScheme)
							return seg.Group.Style(schemeRowStyle).
								Label(i18n.SchemeSelectorTitle(locale)).
								Children(func() {
									for index := range names {
										i := index
										name := names[i]
										seg.Segment().Label(i18n.AccessibilityScheme(locale, i+1, name)).
											Style(schemeBtnStyle).
											Disabled(func() bool { return m.elevating.Get() }).
											Children(func() {
												ui.Row().Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6), s.MinWidth(0)).Children(func() {
													ui.Text(name).Style(s.NoWrap(true), s.SingleLine(true))
													ui.Row().Style(s.Direction(s.Horizontal), s.Gap(4), s.Shrink(0)).Children(func() {
														framedColorPreview(12, 12, 3, func() s.Color {
															return s.Hex(m.schemes.Get()[i].ChineseColor)
														})
														framedColorPreview(12, 12, 3, func() s.Color {
															return s.Hex(m.schemes.Get()[i].EnglishColor)
														})
													})
												})
											})
									}
								})
						},
					)
				})

				semanticDivider()

				// Connection status and sessions
				settingsSection(i18n.RegionConnectionStatus(locale), 10, func(_ ui.Element) {
					ui.Row().Style(
						s.Direction(s.Horizontal), s.Align(s.Start), s.Gap(10),
						s.Padding(12), s.Radius(8), s.Background(s.Palette.Surface),
						s.BorderWidth(0, 0, 0, 3),
						s.BorderColor(func() s.Color { return m.alertInfo().tone }),
					).Children(func() {
						ui.Box().Style(
							s.Width(8), s.Height(8), s.Radius(4), s.MarginTop(6),
							s.Background(func() s.Color { return m.alertInfo().tone }),
						)
						ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
							// Persistent polite live region mounted outside ui.Dynamic so
							// MyGo preserves its node ID across frames for announcements.
							ui.Column().Role(ui.RoleStatus).Style(s.Gap(2)).Children(func() {
								ui.Show(func() bool { return !m.alertInfo().isAlert }, func() {
									ui.Text(func() string { return m.alertInfo().title }).Style(s.FontWeight(s.Semibold))
									ui.Show(func() bool { return m.alertInfo().detail != "" }, func() {
										ui.Text(func() string { return m.alertInfo().detail }).Style(smallMutedStyle)
									})
								})
							})
							// Dedicated assertive alert container (sibling of RoleStatus, not nested).
							ui.Show(func() bool { return m.alertInfo().isAlert }, func() {
								ui.Column().Role(ui.RoleAlert).Style(s.Gap(2)).Children(func() {
									ui.Row().Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Wrap(true), s.Gap(6)).Children(func() {
										ui.Text(func() string { return m.alertInfo().severity }).Style(
											s.FontSize(11), s.FontWeight(s.Semibold),
											s.Padding(1, 6), s.Radius(4), s.BorderWidth(1),
											s.BorderColor(func() s.Color { return m.alertInfo().tone }),
											s.TextColor(func() s.Color { return m.alertInfo().tone }),
										)
										ui.Text(func() string { return m.alertInfo().title }).Style(s.FontWeight(s.Semibold))
									})
									ui.Show(func() bool { return m.alertInfo().detail != "" }, func() {
										ui.Text(func() string { return m.alertInfo().detail }).Style(smallMutedStyle)
									})
								})
							})
						})
					})
					ui.Dynamic(func() {
						info := m.alertInfo()
						sessions := m.sessions.Get()
						if len(sessions) == 0 && !info.showElevate {
							return
						}
						ui.Column().Style(s.Gap(10)).Children(func() {
							if len(sessions) > 0 {
								visible := min(len(sessions), 3)
								items := make([]string, 0, visible+1)
								for _, session := range sessions[:visible] {
									items = append(items, fmt.Sprintf("%s  PID %d", shellDisplay(session.Shell, locale), session.PID))
								}
								if len(sessions) > 3 {
									items = append(items, i18n.MoreSessionsConnected(locale, len(sessions)-3))
								}
								sessionList(i18n.AccessibilityConnectedSessions(locale), items)
							}
							if info.showElevate {
								ui.Row().Style(s.Direction(s.Horizontal), s.Gap(8)).Children(func() {
									ui.PrimaryButton(func() string {
										if m.elevating.Get() {
											return i18n.BtnRequestingElevation(locale)
										}
										return i18n.BtnRestartElevated(locale)
									}).Disabled(func() bool { return m.elevating.Get() }).OnClick(m.Elevate)
								})
							}
						})
					})
				})

				semanticDivider()

				// Startup and permissions
				settingsSection(i18n.RegionStartupSettings(locale), 16, func(_ ui.Element) {
					settingSwitchRow(switchRowConfig{
						title:       i18n.SectionAutostartTitle(locale),
						accessLabel: i18n.AccessibilityAutostartSwitch(locale),
						signal:      m.autoStart,
					})

					settingSwitchRow(switchRowConfig{
						title:       i18n.SectionAdminTitle(locale),
						description: i18n.SectionAdminDesc(locale),
						accessLabel: i18n.AccessibilityAdminSwitch(locale),
						signal:      m.runAsAdmin,
					})
				})
			})
		})

		// Footer notice
		ui.Row().Style(footerStyle).Role(ui.RoleContentInfo).Children(func() {
			ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
				ui.Column().Role(ui.RoleStatus).Children(func() {
					ui.Show(func() bool { return !m.noticeError.Get() }, func() {
						ui.Text(func() string { return m.notice.Get() }).Style(
							s.MinWidth(0),
							s.FontSize(12),
							s.TextColor(s.Palette.TextMuted),
						)
					})
				})
				ui.Show(m.noticeError.Get, func() {
					ui.Text(func() string {
						return i18n.NoticeErrorPrefix(locale) + m.notice.Get()
					}).Role(ui.RoleAlert).Style(
						s.MinWidth(0),
						s.FontSize(12),
						s.TextColor(s.Palette.Danger),
					)
				})
			})
		})
	})
}

func (m *ViewModel) alertInfo() alertInfo {
	status := m.status.Get()
	enabled := m.enabled.Get()
	switch {
	case status.Stopped:
		return alertInfo{
			title:    i18n.AlertStoppedTitle(m.locale),
			detail:   i18n.AlertStoppedDetail(m.locale),
			severity: i18n.BannerSeverityError(m.locale),
			tone:     s.Palette.Danger,
			isAlert:  true,
		}
	case status.ElevatedBlocked:
		return alertInfo{
			title:       i18n.AlertAdminTitle(m.locale),
			detail:      i18n.AlertAdminDetail(m.locale),
			severity:    i18n.BannerSeverityWarning(m.locale),
			tone:        s.Palette.Warning,
			isAlert:     true,
			showElevate: !m.elevated,
		}
	case status.ErrorCount > 0:
		return alertInfo{
			title:    i18n.AlertPartialTitle(m.locale),
			detail:   i18n.AlertPartialDetail(m.locale),
			severity: i18n.BannerSeverityWarning(m.locale),
			tone:     s.Palette.Warning,
			isAlert:  true,
		}
	case !enabled:
		return alertInfo{
			title: i18n.AlertPausedTitle(m.locale),
			tone:  s.Palette.TextMuted,
		}
	case status.SessionCount == 0:
		return alertInfo{
			title:  i18n.AlertWaitingTitle(m.locale),
			detail: i18n.AlertWaitingDetail(m.locale),
			tone:   s.Palette.Accent,
		}
	default:
		return alertInfo{
			title: i18n.AlertConnectedTitle(m.locale, status.SessionCount),
			tone:  s.Palette.Success,
		}
	}
}

func (m *ViewModel) colorEditor(chinese bool) {
	locale := m.locale
	var label, sample string
	var colorSignal *ui.Signal[s.Color]
	if chinese {
		label = i18n.ColorEditorChineseLabel(locale)
		sample = i18n.ColorEditorChineseSample(locale)
		colorSignal = m.chineseColor
	} else {
		label = i18n.ColorEditorEnglishLabel(locale)
		sample = i18n.ColorEditorEnglishSample(locale)
		colorSignal = m.englishColor
	}
	ui.Column().Style(s.Width(s.Fill), s.MinWidth(0), s.Gap(8)).Children(func() {
		sectionHeading(3, label, labelStyle)
		ui.Column().Style(previewBoxStyle).Children(func() {
			ui.Row().Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8)).Children(func() {
				ui.Text(">").Style(mutedStyle).AccessHidden(true)
				ui.Text(sample)
				framedColorPreview(8, 20, 1, colorSignal.Get)
			})
		})
		ui.Row().Style(colorRowStyle).Children(func() {
			framedColorPreview(14, 14, 4, colorSignal.Get)
			ui.Text(func() string { return colorHex6(colorSignal.Get()) })
			ui.Spacer()
			ui.ColorWell(colorSignal).
				Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6), s.Padding(4, 8)).
				Label(i18n.AccessibilityCustomColor(locale, label)).
				Tooltip(i18n.ColorCustomButton(locale)).
				Disabled(func() bool { return m.elevating.Get() }).
				Children(func() {
					ui.Text(i18n.ColorCustomButton(locale)).Style(s.FontSize(12), s.NoWrap(true))
				})
		})
	})
}

// framedColorPreview renders a color chip, swatch, or cursor preview bar with
// an adaptive high-contrast inner boundary (WCAG 2.2 SC 1.4.11, G207/G209)
// inside a theme-aware outer frame that maintains >= 3.0:1 contrast against
// both Light and Dark surfaces.
func framedColorPreview(width, height, radius float32, color func() s.Color) {
	ui.Box().Style(
		s.BorderWidth(1),
		s.BorderColor(swatchOuterBorderColor),
		s.Radius(radius+1),
		s.Shrink(0),
	).Children(func() {
		ui.Box().Style(
			s.Width(width),
			s.Height(height),
			s.Radius(radius),
			s.BorderWidth(1),
			s.BorderColor(func() s.Color {
				return contrastingBoundary(color())
			}),
			s.Background(color),
		)
	})
}
