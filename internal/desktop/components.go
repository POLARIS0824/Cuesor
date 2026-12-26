//go:build windows

package desktop

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// sectionHeading renders a semantic heading element at the given outline level.
func sectionHeading(level int, text string, styles ...s.Attr) ui.Element {
	el := ui.Text(text).Role(ui.RoleHeading).Level(level)
	if len(styles) > 0 {
		el.Style(styles...)
	}
	return el
}

// settingsSection renders a landmark region container (RoleRegion).
// When accessLabel is non-empty, the region is named via Label; otherwise body
// should bind a visible heading via section.LabelledBy(heading) before any
// interactive controls are mounted inside the region.
func settingsSection(accessLabel string, gap float32, body func(section ui.Element)) ui.Element {
	section := ui.Column().Role(ui.RoleRegion)
	if gap > 0 {
		section.Style(s.Gap(gap))
	}
	if accessLabel != "" {
		section.Label(accessLabel)
	}
	section.Children(func() {
		body(section)
	})
	return section
}

type switchRowConfig struct {
	title        string
	titleStyles  []s.Attr
	headingLevel int
	description  string
	accessLabel  string
	signal       *ui.Signal[bool]
	trailing     func()
	onTitle      func(ui.Element)
}

// settingSwitchRow renders a horizontal row with a title, optional helper
// description, a ui.Switch, and an optional trailing element. When accessLabel
// matches title (or is empty), the switch is named via LabelledBy so clicking
// the visible title toggles the switch; otherwise the explicit accessLabel is
// preserved. Any non-empty description is bound to the switch via DescribedBy.
func settingSwitchRow(cfg switchRowConfig) ui.Element {
	return ui.Row().Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(12)).Children(func() {
		makeTitle := func(grow bool) ui.Element {
			styles := make([]s.Attr, 0, len(cfg.titleStyles)+2)
			styles = append(styles, cfg.titleStyles...)
			if grow {
				styles = append(styles, s.Grow(1), s.MinWidth(0))
			}
			var el ui.Element
			if cfg.headingLevel > 0 {
				el = sectionHeading(cfg.headingLevel, cfg.title, styles...)
			} else {
				el = ui.Text(cfg.title)
				if len(styles) > 0 {
					el.Style(styles...)
				}
			}
			if cfg.onTitle != nil {
				cfg.onTitle(el)
			}
			return el
		}

		var titleEl, descEl ui.Element
		if cfg.description != "" {
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
				titleEl = makeTitle(false)
				descEl = ui.Text(cfg.description).Style(smallMutedStyle)
			})
		} else {
			titleEl = makeTitle(true)
		}

		sw := ui.Switch(cfg.signal, "")
		if cfg.accessLabel != "" && cfg.accessLabel != cfg.title {
			sw.Label(cfg.accessLabel)
		} else {
			sw.LabelledBy(titleEl)
		}
		if cfg.description != "" {
			sw.DescribedBy(descEl)
		}

		if cfg.trailing != nil {
			cfg.trailing()
		}
	})
}

// describedControlGroup renders a control group with a semantic heading, an
// optional helper hint, an optional trailing header action, and a control
// element that is automatically bound to the hint via DescribedBy.
func describedControlGroup(
	headingLevel int,
	title string,
	hint string,
	headerTrailing func(),
	control func() ui.Element,
) ui.Element {
	return ui.Column().Style(s.Gap(10)).Children(func() {
		var hintEl ui.Element
		ui.Row().Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Wrap(true), s.Gap(10)).Children(func() {
			sectionHeading(headingLevel, title, labelStyle)
			if hint != "" {
				hintEl = ui.Text(hint).Style(smallMutedStyle, s.MinWidth(0))
			}
			if headerTrailing != nil {
				ui.Spacer()
				headerTrailing()
			}
		})
		ctrl := control()
		if hint != "" {
			ctrl.DescribedBy(hintEl)
		}
	})
}

// semanticDivider renders a horizontal separator exposed as RoleSeparator.
func semanticDivider() ui.Element {
	return ui.Box().Style(separatorStyle).Role(ui.RoleSeparator)
}

// sessionList renders a semantic list (RoleList) of session rows (RoleListItem).
func sessionList(label string, items []string) ui.Element {
	list := ui.Column().Style(s.Gap(10)).Role(ui.RoleList)
	if label != "" {
		list.Label(label)
	}
	list.Children(func() {
		for _, item := range items {
			ui.Text(item).Style(smallMutedStyle).Role(ui.RoleListItem)
		}
	})
	return list
}
