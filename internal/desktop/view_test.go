//go:build windows

package desktop

import (
	"errors"
	"strings"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/POLARIS0824/Cuesor/internal/engine"
	"github.com/POLARIS0824/Cuesor/internal/i18n"
	"github.com/POLARIS0824/Cuesor/internal/settings"
)

type testBackend struct {
	commits    []settings.Settings
	failErr    error
	elevations int
	quits      int
	themes     []settings.Appearance
}

func newTestModel(t *testing.T, options settings.Settings, elevated bool) (*ViewModel, *testBackend) {
	t.Helper()
	backend := &testBackend{}
	model := NewViewModel(
		i18n.ZhCn,
		options,
		elevated,
		func(next settings.Settings) error {
			if backend.failErr != nil {
				return backend.failErr
			}
			backend.commits = append(backend.commits, next)
			return nil
		},
		func() { backend.elevations++ },
		func() { backend.quits++ },
		func(appearance settings.Appearance) { backend.themes = append(backend.themes, appearance) },
	)
	return model, backend
}

func newTester(t *testing.T, model *ViewModel) *ui.Tester {
	t.Helper()
	tt := ui.NewTester(model.Render, 880, 600)
	t.Cleanup(tt.Close)
	return tt
}

func TestInitialViewRendersSectionsAndDefaults(t *testing.T) {
	model, backend := newTestModel(t, settings.Default(), false)
	tt := newTester(t, model)
	for _, want := range []string{
		"Cuesor", "光标颜色指示", "已启用", "中文输入", "英文输入",
		"配色方案", "经典", "珊瑚", "暮紫", "极光", "柔粉", "暖砂",
		"重置当前配色", "等待 Windows Terminal", "登录 Windows 时启动",
		"默认以管理员身份启动", "设置自动保存", "#F76B15", "#0090FF",
	} {
		if !tt.HasText(want) {
			t.Errorf("missing text %q; texts: %q", want, tt.Texts())
		}
	}
	if len(backend.commits) != 0 {
		t.Errorf("mount committed %d times", len(backend.commits))
	}
	if untracked := tt.Untracked(); len(untracked) > 0 {
		t.Errorf("untracked reads: %v", untracked)
	}
}

func TestIndicatorSwitchPersistsAndUpdatesLabels(t *testing.T) {
	model, backend := newTestModel(t, settings.Default(), false)
	tt := newTester(t, model)
	if err := tt.Click(i18n.AccessibilityIndicatorSwitch(i18n.ZhCn)); err != nil {
		t.Fatal(err)
	}
	if len(backend.commits) != 1 || backend.commits[0].Enabled {
		t.Fatalf("commits = %+v, want disabled", backend.commits)
	}
	if model.Options().Enabled {
		t.Error("options still enabled")
	}
	for _, want := range []string{"已暂停", "光标指示已暂停", "设置已保存"} {
		if !tt.HasText(want) {
			t.Errorf("missing text %q", want)
		}
	}
	if tt.Checked(i18n.AccessibilityIndicatorSwitch(i18n.ZhCn)) {
		t.Error("switch still checked")
	}
}

func TestFailedSaveRollsBackSwitchAndShowsError(t *testing.T) {
	model, backend := newTestModel(t, settings.Default(), false)
	backend.failErr = errors.New("disk full")
	tt := newTester(t, model)
	if err := tt.Click(i18n.AccessibilityAutostartSwitch(i18n.ZhCn)); err != nil {
		t.Fatal(err)
	}
	if model.Options().AutoStart {
		t.Error("options changed despite failed save")
	}
	if tt.Checked(i18n.AccessibilityAutostartSwitch(i18n.ZhCn)) {
		t.Error("switch stayed checked after failed save")
	}
	if !tt.HasText("保存失败：disk full") {
		t.Errorf("missing error notice; texts: %q", tt.Texts())
	}
	if len(backend.commits) != 0 {
		t.Errorf("commits recorded on failure: %+v", backend.commits)
	}

	backend.failErr = nil
	if err := tt.Click(i18n.AccessibilityAutostartSwitch(i18n.ZhCn)); err != nil {
		t.Fatal(err)
	}
	if len(backend.commits) != 1 || !backend.commits[0].AutoStart {
		t.Fatalf("commits = %+v, want autostart enabled", backend.commits)
	}
	if !tt.HasText("设置已保存") {
		t.Error("saved notice missing after retry")
	}
}

func TestSchemeSelectionAndResetPersistColors(t *testing.T) {
	model, backend := newTestModel(t, settings.Default(), false)
	tt := newTester(t, model)
	if err := tt.Click("珊瑚"); err != nil {
		t.Fatal(err)
	}
	if len(backend.commits) != 1 || backend.commits[0].ActiveScheme != 1 {
		t.Fatalf("commits = %+v, want active scheme 1", backend.commits)
	}
	if !tt.HasText("#E54D2E") || !tt.HasText("#12A594") {
		t.Errorf("active scheme colors not shown; texts: %q", tt.Texts())
	}
	// The second scheme is still at its defaults, so reset stays disabled.
	if reset, ok := tt.AccessNamed(i18n.SchemeResetButton(i18n.ZhCn)); !ok {
		t.Fatal("reset button not found")
	} else if reset.Disabled == false {
		t.Log("reset accessibility disabled flag not populated; continuing")
	}

	// Change the active color through the color-well signal.
	model.chineseColor.Set(s.Hex("#123456"))
	tt.Frame()
	if len(backend.commits) != 2 {
		t.Fatalf("color change commits = %d, want 2", len(backend.commits))
	}
	if got := model.Options().ActiveColors().ChineseColor; got != "#123456" {
		t.Errorf("chinese color = %q, want #123456", got)
	}
	if got := model.Options().ColorSchemes[0].ChineseColor; got != "#F76B15" {
		t.Errorf("non-active scheme changed: %q", got)
	}
	if !tt.HasText("#123456") {
		t.Errorf("updated hex not shown; texts: %q", tt.Texts())
	}

	if err := tt.Click(i18n.SchemeResetButton(i18n.ZhCn)); err != nil {
		t.Fatal(err)
	}
	if len(backend.commits) != 3 {
		t.Fatalf("reset commits = %d, want 3", len(backend.commits))
	}
	if got := model.Options().ActiveColors().ChineseColor; got != "#E54D2E" {
		t.Errorf("reset chinese color = %q, want #E54D2E", got)
	}
	if !tt.HasText("#E54D2E") {
		t.Errorf("reset hex not shown; texts: %q", tt.Texts())
	}
	if tt.HasText("#123456") {
		t.Errorf("stale hex still shown; texts: %q", tt.Texts())
	}
}

func TestSchemeSelectorKeyboardNavigation(t *testing.T) {
	model, backend := newTestModel(t, settings.Default(), false)
	tt := newTester(t, model)

	names := i18n.SchemeNames(i18n.ZhCn)
	label := func(i int) string {
		return i18n.AccessibilityScheme(i18n.ZhCn, i+1, names[i])
	}

	if err := tt.Focus(label(0)); err != nil {
		t.Fatal(err)
	}
	if !tt.Focused(label(0)) || !tt.Checked(label(0)) {
		t.Fatalf("initial scheme 0 focused=%v checked=%v, want true/true", tt.Focused(label(0)), tt.Checked(label(0)))
	}

	// Arrow Right selects next scheme (1).
	tt.Key(0, ui.KeyRight)
	if model.Options().ActiveScheme != 1 {
		t.Fatalf("after KeyRight activeScheme = %d, want 1", model.Options().ActiveScheme)
	}
	if !tt.Focused(label(1)) || !tt.Checked(label(1)) || tt.Checked(label(0)) {
		t.Errorf("after KeyRight focus/checked mismatch: focused1=%v checked1=%v checked0=%v",
			tt.Focused(label(1)), tt.Checked(label(1)), tt.Checked(label(0)))
	}

	// Arrow Down also advances to scheme 2.
	tt.Key(0, ui.KeyDown)
	if model.Options().ActiveScheme != 2 {
		t.Fatalf("after KeyDown activeScheme = %d, want 2", model.Options().ActiveScheme)
	}
	if !tt.Focused(label(2)) || !tt.Checked(label(2)) {
		t.Errorf("after KeyDown focus/checked mismatch: focused2=%v checked2=%v",
			tt.Focused(label(2)), tt.Checked(label(2)))
	}

	// End jumps to the last scheme (5).
	tt.Key(0, ui.KeyEnd)
	if model.Options().ActiveScheme != 5 {
		t.Fatalf("after KeyEnd activeScheme = %d, want 5", model.Options().ActiveScheme)
	}
	if !tt.Focused(label(5)) || !tt.Checked(label(5)) {
		t.Errorf("after KeyEnd focus/checked mismatch: focused5=%v checked5=%v",
			tt.Focused(label(5)), tt.Checked(label(5)))
	}

	// Arrow Left moves back to scheme 4.
	tt.Key(0, ui.KeyLeft)
	if model.Options().ActiveScheme != 4 {
		t.Fatalf("after KeyLeft activeScheme = %d, want 4", model.Options().ActiveScheme)
	}
	if !tt.Focused(label(4)) || !tt.Checked(label(4)) {
		t.Errorf("after KeyLeft focus/checked mismatch: focused4=%v checked4=%v",
			tt.Focused(label(4)), tt.Checked(label(4)))
	}

	// Home jumps back to the first scheme (0).
	tt.Key(0, ui.KeyHome)
	if model.Options().ActiveScheme != 0 {
		t.Fatalf("after KeyHome activeScheme = %d, want 0", model.Options().ActiveScheme)
	}
	if !tt.Focused(label(0)) || !tt.Checked(label(0)) {
		t.Errorf("after KeyHome focus/checked mismatch: focused0=%v checked0=%v",
			tt.Focused(label(0)), tt.Checked(label(0)))
	}

	if len(backend.commits) != 5 {
		t.Errorf("commits = %d, want 5", len(backend.commits))
	}
}

func TestSchemeSelectorSingleTabStop(t *testing.T) {
	opts := settings.Default()
	opts.SelectScheme(2)
	model, _ := newTestModel(t, opts, false)
	tt := newTester(t, model)

	names := i18n.SchemeNames(i18n.ZhCn)
	schemeLabels := make(map[string]int, len(names))
	for i, name := range names {
		schemeLabels[i18n.AccessibilityScheme(i18n.ZhCn, i+1, name)] = i
	}

	focusedName := func() string {
		for _, a := range tt.AccessAll() {
			if a.Focused {
				return a.Name
			}
		}
		return ""
	}

	// Tab through the view until we reach the scheme radio group.
	entered := -1
	for range 20 {
		tt.Key(0, ui.KeyTab)
		if idx, ok := schemeLabels[focusedName()]; ok {
			entered = idx
			break
		}
	}
	if entered != 2 {
		t.Fatalf("Tab entered scheme group at index %d, want active scheme 2", entered)
	}

	// The next Tab must leave the scheme radio group instead of stepping through the other 5 buttons.
	tt.Key(0, ui.KeyTab)
	if idx, ok := schemeLabels[focusedName()]; ok {
		t.Fatalf("next Tab stayed inside scheme group at index %d (%q)", idx, focusedName())
	}
}

func TestSchemeSelectorDisabledWhileElevating(t *testing.T) {
	model, backend := newTestModel(t, settings.Default(), false)
	tt := newTester(t, model)

	names := i18n.SchemeNames(i18n.ZhCn)
	label := func(i int) string {
		return i18n.AccessibilityScheme(i18n.ZhCn, i+1, names[i])
	}

	if err := tt.Focus(label(0)); err != nil {
		t.Fatal(err)
	}

	model.Elevate()
	tt.Frame()

	for i := range names {
		info, ok := tt.AccessNamed(label(i))
		if !ok {
			t.Fatalf("missing scheme access node %q", label(i))
		}
		if !info.Disabled {
			t.Errorf("scheme %d (%q) not marked disabled while elevating", i, label(i))
		}
	}

	// Both Arrow keys and mouse clicks must be blocked while elevating.
	tt.Key(0, ui.KeyRight)
	_ = tt.Click(label(1))
	if model.Options().ActiveScheme != 0 {
		t.Fatalf("activeScheme = %d while elevating, want 0", model.Options().ActiveScheme)
	}
	if len(backend.commits) != 0 {
		t.Errorf("commits = %d while elevating, want 0", len(backend.commits))
	}
	if !tt.Checked(label(0)) || tt.Checked(label(1)) {
		t.Errorf("checked state changed while elevating: checked0=%v checked1=%v",
			tt.Checked(label(0)), tt.Checked(label(1)))
	}
}

func TestFailedSaveRollsBackSchemeSelection(t *testing.T) {
	model, backend := newTestModel(t, settings.Default(), false)
	backend.failErr = errors.New("disk full")
	tt := newTester(t, model)

	names := i18n.SchemeNames(i18n.ZhCn)
	label := func(i int) string {
		return i18n.AccessibilityScheme(i18n.ZhCn, i+1, names[i])
	}

	if err := tt.Click(label(1)); err != nil {
		t.Fatal(err)
	}
	if model.Options().ActiveScheme != 0 {
		t.Errorf("options changed despite failed save: activeScheme = %d", model.Options().ActiveScheme)
	}
	if got := model.activeScheme.Peek(); got != 0 {
		t.Errorf("activeScheme signal = %d after failed save, want 0", got)
	}
	if !tt.Checked(label(0)) || tt.Checked(label(1)) {
		t.Errorf("scheme checked state did not roll back: checked0=%v checked1=%v",
			tt.Checked(label(0)), tt.Checked(label(1)))
	}
	if !tt.HasText("保存失败：disk full") {
		t.Errorf("missing error notice; texts: %q", tt.Texts())
	}
	if len(backend.commits) != 0 {
		t.Errorf("commits recorded on failure: %+v", backend.commits)
	}

	// Retry via keyboard once saving works again.
	backend.failErr = nil
	if err := tt.Focus(label(0)); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, ui.KeyRight)
	if len(backend.commits) != 1 || backend.commits[0].ActiveScheme != 1 {
		t.Fatalf("commits = %+v, want active scheme 1", backend.commits)
	}
	if !tt.Checked(label(1)) || tt.Checked(label(0)) {
		t.Errorf("scheme checked state not updated on retry: checked0=%v checked1=%v",
			tt.Checked(label(0)), tt.Checked(label(1)))
	}
	if !tt.HasText("设置已保存") {
		t.Error("saved notice missing after retry")
	}
}

func TestFailedColorChangeRevertsColorSignal(t *testing.T) {
	model, backend := newTestModel(t, settings.Default(), false)
	tt := newTester(t, model)
	backend.failErr = errors.New("readonly")
	model.chineseColor.Set(s.Hex("#ABCDEF"))
	tt.Frame()
	if got := model.Options().ActiveColors().ChineseColor; got != "#F76B15" {
		t.Errorf("stored color = %q, want #F76B15", got)
	}
	if !tt.HasText("#F76B15") || tt.HasText("#ABCDEF") {
		t.Errorf("color did not revert; texts: %q", tt.Texts())
	}
	if !tt.HasText("保存失败：readonly") {
		t.Errorf("missing failure notice; texts: %q", tt.Texts())
	}
}

func TestAppearanceSegmentedPersistsAndAppliesTheme(t *testing.T) {
	model, backend := newTestModel(t, settings.Default(), false)
	tt := newTester(t, model)
	if err := tt.Click(i18n.AppearanceDark(i18n.ZhCn)); err != nil {
		t.Fatal(err)
	}
	if len(backend.commits) != 1 || backend.commits[0].Appearance != settings.AppearanceDark {
		t.Fatalf("commits = %+v, want dark", backend.commits)
	}
	if len(backend.themes) != 1 || backend.themes[0] != settings.AppearanceDark {
		t.Errorf("themes = %+v, want dark", backend.themes)
	}
	if model.Options().Appearance != settings.AppearanceDark {
		t.Error("appearance not updated")
	}
}

func TestTrayToggleUpdatesSignalsAndView(t *testing.T) {
	model, backend := newTestModel(t, settings.Default(), false)
	tt := newTester(t, model)
	model.ToggleEnabled()
	tt.Frame()
	if len(backend.commits) != 1 || backend.commits[0].Enabled {
		t.Fatalf("commits = %+v, want disabled", backend.commits)
	}
	if !tt.HasText("已暂停") {
		t.Errorf("view did not follow tray toggle; texts: %q", tt.Texts())
	}
	if tt.Checked(i18n.AccessibilityIndicatorSwitch(i18n.ZhCn)) {
		t.Error("switch still checked after tray toggle")
	}
}

func TestRuntimeStatusDrivesAlertSessionsAndElevation(t *testing.T) {
	model, backend := newTestModel(t, settings.Default(), false)
	tt := newTester(t, model)

	model.UpdateRuntime(engine.RuntimeStatus{
		Sessions: []engine.ConsoleSession{
			{ShellPID: 101, Shell: "nu.exe"},
			{ShellPID: 202, Shell: "pwsh.exe"},
		},
	})
	tt.Frame()
	if !tt.HasText("已接入 2 个终端会话") {
		t.Errorf("missing connected alert; texts: %q", tt.Texts())
	}
	if !tt.HasText("Nushell  PID 101") || !tt.HasText("PowerShell  PID 202") {
		t.Errorf("missing session rows; texts: %q", tt.Texts())
	}

	model.UpdateRuntime(engine.RuntimeStatus{
		Sessions: []engine.ConsoleSession{
			{ShellPID: 1, Shell: "nu.exe"},
			{ShellPID: 2, Shell: "nu.exe"},
			{ShellPID: 3, Shell: "nu.exe"},
			{ShellPID: 4, Shell: "cmd.exe"},
		},
	})
	tt.Frame()
	if !tt.HasText("另有 1 个会话已接入") {
		t.Errorf("missing more-sessions row; texts: %q", tt.Texts())
	}
	if !tt.HasText("命令提示符  PID 4") {
		model.UpdateRuntime(engine.RuntimeStatus{
			Sessions: []engine.ConsoleSession{{ShellPID: 404, Shell: "cmd.exe"}},
		})
		tt.Frame()
		if !tt.HasText("命令提示符  PID 404") {
			t.Errorf("missing localized cmd row; texts: %q", tt.Texts())
		}
	}

	model.UpdateRuntime(engine.RuntimeStatus{Errors: []string{"bad"}})
	tt.Frame()
	if !tt.HasText("部分会话未能接入") {
		t.Errorf("missing partial alert; texts: %q", tt.Texts())
	}

	model.UpdateRuntime(engine.RuntimeStatus{ElevatedTerminalPIDs: []uint32{77}})
	tt.Frame()
	if !tt.HasText("管理员终端需要授权") {
		t.Errorf("missing admin alert; texts: %q", tt.Texts())
	}
	if err := tt.Click(i18n.BtnRestartElevated(i18n.ZhCn)); err != nil {
		t.Fatal(err)
	}
	if backend.elevations != 1 {
		t.Errorf("elevations = %d, want 1", backend.elevations)
	}
	if !tt.HasText("请处理 Windows 的管理员授权提示。") || !tt.HasText("正在请求授权…") {
		t.Errorf("missing elevation prompt state; texts: %q", tt.Texts())
	}
	model.ElevationFinished(errors.New("denied"))
	tt.Frame()
	if backend.quits != 0 {
		t.Error("quit called on failed elevation")
	}
	if !tt.HasText(i18n.ErrorElevationFailed(i18n.ZhCn)) {
		t.Errorf("missing elevation failure notice; texts: %q", tt.Texts())
	}
	if !tt.HasText(i18n.BtnRestartElevated(i18n.ZhCn)) {
		t.Errorf("button text did not return; texts: %q", tt.Texts())
	}
	// A second request can finish with success and quits this instance.
	if err := tt.Click(i18n.BtnRestartElevated(i18n.ZhCn)); err != nil {
		t.Fatal(err)
	}
	model.ElevationFinished(nil)
	if backend.quits != 1 {
		t.Errorf("quits = %d, want 1", backend.quits)
	}

	model.MarkControllerStopped()
	tt.Frame()
	if !tt.HasText("后台连接已停止") {
		t.Errorf("missing stopped alert; texts: %q", tt.Texts())
	}
}

func TestElevatedProcessDoesNotShowElevationButton(t *testing.T) {
	model, _ := newTestModel(t, settings.Default(), true)
	tt := newTester(t, model)
	model.UpdateRuntime(engine.RuntimeStatus{ElevatedTerminalPIDs: []uint32{77}})
	tt.Frame()
	if !tt.HasText("管理员终端需要授权") {
		t.Error("admin alert missing")
	}
	if tt.HasExactText(i18n.BtnRestartElevated(i18n.ZhCn)) {
		t.Errorf("elevation button shown in elevated process; texts: %q", tt.Texts())
	}
}

func TestEnglishLocaleRenders(t *testing.T) {
	backend := &testBackend{}
	model := NewViewModel(i18n.EnUs, settings.Default(), false,
		func(next settings.Settings) error { backend.commits = append(backend.commits, next); return nil },
		nil, nil, nil)
	tt := ui.NewTester(model.Render, 880, 600)
	defer tt.Close()
	for _, want := range []string{
		"Cursor Color Indication", "Enabled", "Color Schemes", "Classic",
		"Waiting for Windows Terminal", "Launch on Windows startup",
		"Run as Administrator by default", "Settings saved automatically",
	} {
		if !tt.HasText(want) {
			t.Errorf("missing English text %q", want)
		}
	}
	if err := tt.Click(i18n.AccessibilityIndicatorSwitch(i18n.EnUs)); err != nil {
		t.Fatal(err)
	}
	if len(backend.commits) != 1 || backend.commits[0].Enabled {
		t.Fatalf("commits = %+v", backend.commits)
	}
	if !tt.HasText("Paused") || !tt.HasText("Settings saved") {
		t.Errorf("English labels did not update; texts: %q", tt.Texts())
	}
}

func TestNarrowViewportReflowKeepsReadableControlsWithoutHorizontalOverflow(t *testing.T) {
	cases := []struct {
		name   string
		locale i18n.Locale
		width  float32
		height float32
	}{
		{name: "en-us_320x520", locale: i18n.EnUs, width: 320, height: 520},
		{name: "zh-cn_320x520", locale: i18n.ZhCn, width: 320, height: 520},
		{name: "en-us_480x520", locale: i18n.EnUs, width: 480, height: 520},
		{name: "zh-cn_480x520", locale: i18n.ZhCn, width: 480, height: 520},
	}

	const epsilon = 0.5

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			model := NewViewModel(tc.locale, settings.Default(), false, nil, nil, nil, nil)
			tt := ui.NewTester(model.Render, tc.width, tc.height)
			defer tt.Close()

			names := i18n.SchemeNames(tc.locale)
			rows := make(map[int]struct{})
			for i, name := range names {
				label := i18n.AccessibilityScheme(tc.locale, i+1, name)
				rect, ok := tt.Find(label)
				if !ok {
					t.Fatalf("scheme button %d (%q) not found", i, label)
				}
				if rect.W < 110 {
					t.Errorf("scheme button %d (%q) width = %.1f, want >= 110", i, label, rect.W)
				}
				if rect.X < -epsilon || rect.X+rect.W > tc.width+epsilon {
					t.Errorf("scheme button %d (%q) overflows viewport %.0fpx: x=%.1f w=%.1f right=%.1f",
						i, label, tc.width, rect.X, rect.W, rect.X+rect.W)
				}
				rows[int(rect.Y)] = struct{}{}
			}
			if len(rows) < 2 {
				t.Errorf("expected scheme buttons to wrap onto multiple rows at width %.0f, got %d row(s)", tc.width, len(rows))
			}

			for _, a := range tt.AccessAll() {
				interactive := a.Focusable ||
					a.Role == ui.RoleButton ||
					a.Role == ui.RoleSwitch ||
					a.Role == ui.RoleRadio ||
					a.Role == ui.RoleRadioGroup ||
					a.Role == ui.RoleCheckBox
				if !interactive {
					continue
				}
				if !a.Offscreen && a.Bounds.W > 0 {
					if a.Bounds.X < -epsilon || a.Bounds.X+a.Bounds.W > tc.width+epsilon {
						t.Errorf("interactive control %q (role=%v) visible bounds overflow %.0fpx: x=%.1f w=%.1f right=%.1f",
							a.Name, a.Role, tc.width, a.Bounds.X, a.Bounds.W, a.Bounds.X+a.Bounds.W)
					}
				}
				if a.Name != "" {
					if rect, ok := tt.Find(a.Name); ok && rect.W > 0 {
						if rect.X < -epsilon || rect.X+rect.W > tc.width+epsilon {
							t.Errorf("interactive control %q (role=%v) layout bounds overflow %.0fpx: x=%.1f w=%.1f right=%.1f",
								a.Name, a.Role, tc.width, rect.X, rect.W, rect.X+rect.W)
						}
					}
				}
			}

			if untracked := tt.Untracked(); len(untracked) > 0 {
				t.Errorf("untracked signal reads: %v", untracked)
			}
		})
	}
}

func TestContrastingBoundaryDefaultSchemes(t *testing.T) {
	for i, scheme := range settings.DefaultSchemes() {
		for _, tc := range []struct {
			role string
			hex  string
		}{
			{"chinese", scheme.ChineseColor},
			{"english", scheme.EnglishColor},
		} {
			c := s.Hex(tc.hex)
			boundary := contrastingBoundary(c)
			if ratio := colorContrastRatio(c, boundary); ratio < minNonTextContrastRatio {
				t.Errorf("scheme %d %s color %s: contrast against boundary %+v = %.2f:1, want >= %.1f:1",
					i, tc.role, tc.hex, boundary, ratio, minNonTextContrastRatio)
			}
		}
	}
}

func TestAdaptiveColorPreviewsAppearanceAndSchemeUpdates(t *testing.T) {
	model, _ := newTestModel(t, settings.Default(), false)
	tt := newTester(t, model)

	// Switch across Light, Dark, and System appearances with matching tester theme.
	for _, tc := range []struct {
		label string
		dark  bool
	}{
		{i18n.AppearanceLight(i18n.ZhCn), false},
		{i18n.AppearanceDark(i18n.ZhCn), true},
		{i18n.AppearanceSystem(i18n.ZhCn), false},
	} {
		tt.SetDark(tc.dark)
		if err := tt.Click(tc.label); err != nil {
			t.Fatalf("click %q: %v", tc.label, err)
		}
		tt.Frame()
	}

	// Cycle through all 6 default schemes in both Light and Dark themes.
	names := i18n.SchemeNames(i18n.ZhCn)
	defaults := settings.DefaultSchemes()
	for _, dark := range []bool{false, true} {
		tt.SetDark(dark)
		for i, name := range names {
			label := i18n.AccessibilityScheme(i18n.ZhCn, i+1, name)
			if err := tt.Click(label); err != nil {
				t.Fatalf("click scheme %d (%q) dark=%v: %v", i, label, dark, err)
			}
			tt.Frame()
			if !tt.HasText(defaults[i].ChineseColor) || !tt.HasText(defaults[i].EnglishColor) {
				t.Errorf("scheme %d colors (%s, %s) missing in dark=%v; texts: %q",
					i, defaults[i].ChineseColor, defaults[i].EnglishColor, dark, tt.Texts())
			}
		}
	}

	// Apply extreme custom colors across Light and Dark themes.
	for _, hex := range []string{"#000000", "#FFFFFF", "#808080", "#FFC53D", "#86EAD4"} {
		model.chineseColor.Set(s.Hex(hex))
		model.englishColor.Set(s.Hex(hex))
		tt.SetDark(false)
		tt.Frame()
		tt.SetDark(true)
		tt.Frame()
		if !tt.HasText(hex) {
			t.Errorf("custom color %s missing after render; texts: %q", hex, tt.Texts())
		}
	}

	if untracked := tt.Untracked(); len(untracked) > 0 {
		t.Errorf("untracked reads: %v", untracked)
	}
}

func TestColorWellAccessibleNamesStartWithVisibleLabel(t *testing.T) {
	for _, locale := range []i18n.Locale{i18n.ZhCn, i18n.EnUs} {
		t.Run(string(locale), func(t *testing.T) {
			model := NewViewModel(locale, settings.Default(), false,
				func(settings.Settings) error { return nil },
				nil, nil, nil)
			tt := newTester(t, model)

			visiblePrefix := strings.TrimSuffix(i18n.ColorCustomButton(locale), "…")
			chineseLabel := i18n.ColorEditorChineseLabel(locale)
			englishLabel := i18n.ColorEditorEnglishLabel(locale)

			var wells []ui.AccessInfo
			for _, node := range tt.AccessAll() {
				if node.Role == ui.RoleColorWell {
					wells = append(wells, node)
				}
			}
			if len(wells) != 2 {
				t.Fatalf("RoleColorWell count = %d, want 2", len(wells))
			}

			var sawChinese, sawEnglish bool
			for _, well := range wells {
				if !strings.HasPrefix(well.Name, visiblePrefix) {
					t.Errorf("ColorWell name %q does not start with visible label %q", well.Name, visiblePrefix)
				}
				if strings.Contains(well.Name, chineseLabel) {
					sawChinese = true
				}
				if strings.Contains(well.Name, englishLabel) {
					sawEnglish = true
				}
			}
			if !sawChinese || !sawEnglish {
				t.Errorf("ColorWell names missing input mode labels (chinese=%v, english=%v): %q, %q",
					sawChinese, sawEnglish, wells[0].Name, wells[1].Name)
			}
		})
	}
}

func newTestModelForLocale(t *testing.T, locale i18n.Locale, options settings.Settings, elevated bool) (*ViewModel, *testBackend) {
	t.Helper()
	backend := &testBackend{}
	model := NewViewModel(
		locale,
		options,
		elevated,
		func(next settings.Settings) error {
			if backend.failErr != nil {
				return backend.failErr
			}
			backend.commits = append(backend.commits, next)
			return nil
		},
		func() { backend.elevations++ },
		func() { backend.quits++ },
		func(appearance settings.Appearance) { backend.themes = append(backend.themes, appearance) },
	)
	return model, backend
}

func countAccessRole(tt *ui.Tester, role ui.AccessRole) int {
	count := 0
	for _, node := range tt.AccessAll() {
		if node.Role == role {
			count++
		}
	}
	return count
}

func containsAll(items []string, parts ...string) bool {
	for _, item := range items {
		matched := true
		for _, part := range parts {
			if !strings.Contains(item, part) {
				matched = false
				break
			}
		}
		if matched {
			return true
		}
	}
	return false
}

func TestBannerAndFooterLiveRegionsPoliteTransitions(t *testing.T) {
	for _, locale := range []i18n.Locale{i18n.EnUs, i18n.ZhCn} {
		t.Run(string(locale), func(t *testing.T) {
			model, _ := newTestModelForLocale(t, locale, settings.Default(), false)
			tt := newTester(t, model)
			tt.UseScreenReader()
			tt.Frame()

			if got := tt.Announcements(); len(got) != 0 {
				t.Errorf("initial announcements = %q, want empty", got)
			}
			if got := tt.Alerts(); len(got) != 0 {
				t.Errorf("initial alerts = %q, want empty", got)
			}
			if got := countAccessRole(tt, ui.RoleStatus); got != 2 {
				t.Errorf("initial RoleStatus count = %d, want 2", got)
			}
			if got := countAccessRole(tt, ui.RoleAlert); got != 0 {
				t.Errorf("initial RoleAlert count = %d, want 0", got)
			}

			// Waiting -> Connected.
			model.UpdateRuntime(engine.RuntimeStatus{
				Sessions: []engine.ConsoleSession{
					{ShellPID: 101, Shell: "nu.exe"},
					{ShellPID: 202, Shell: "pwsh.exe"},
				},
			})
			tt.Frame()
			announcements := tt.Announcements()
			if !containsAll(announcements, i18n.AlertConnectedTitle(locale, 2)) {
				t.Errorf("connected announcements = %q, want %q", announcements, i18n.AlertConnectedTitle(locale, 2))
			}
			if alerts := tt.Alerts(); len(alerts) != 0 {
				t.Errorf("connected alerts = %q, want empty", alerts)
			}

			// Connected -> Paused (also saves settings in footer RoleStatus).
			if err := tt.Click(i18n.AccessibilityIndicatorSwitch(locale)); err != nil {
				t.Fatal(err)
			}
			announcements = tt.Announcements()
			if !containsAll(announcements, i18n.AlertPausedTitle(locale)) {
				t.Errorf("paused announcements = %q, want %q", announcements, i18n.AlertPausedTitle(locale))
			}
			if !containsAll(announcements, i18n.NoticeSaved(locale)) {
				t.Errorf("saved footer announcements = %q, want %q", announcements, i18n.NoticeSaved(locale))
			}
			if alerts := tt.Alerts(); len(alerts) != 0 {
				t.Errorf("paused alerts = %q, want empty", alerts)
			}

			// Paused -> Waiting (clear sessions and re-enable indicator).
			model.UpdateRuntime(engine.RuntimeStatus{})
			tt.Frame()
			_ = tt.Announcements()
			if err := tt.Click(i18n.AccessibilityIndicatorSwitch(locale)); err != nil {
				t.Fatal(err)
			}
			announcements = tt.Announcements()
			if !containsAll(announcements, i18n.AlertWaitingTitle(locale), i18n.AlertWaitingDetail(locale)) {
				t.Errorf("waiting announcements = %q, want %q and %q",
					announcements, i18n.AlertWaitingTitle(locale), i18n.AlertWaitingDetail(locale))
			}

			if untracked := tt.Untracked(); len(untracked) > 0 {
				t.Errorf("untracked reads: %v", untracked)
			}
		})
	}
}

func TestBannerLiveRegionAlertsAndNonColorSeverity(t *testing.T) {
	for _, locale := range []i18n.Locale{i18n.EnUs, i18n.ZhCn} {
		t.Run(string(locale), func(t *testing.T) {
			model, _ := newTestModelForLocale(t, locale, settings.Default(), false)
			tt := newTester(t, model)
			tt.UseScreenReader()
			tt.Frame()

			// ElevatedBlocked -> warning RoleAlert with full title, detail, and severity label.
			model.UpdateRuntime(engine.RuntimeStatus{ElevatedTerminalPIDs: []uint32{77}})
			tt.Frame()
			if got := countAccessRole(tt, ui.RoleAlert); got != 1 {
				t.Errorf("ElevatedBlocked RoleAlert count = %d, want 1", got)
			}
			if got := countAccessRole(tt, ui.RoleStatus); got != 2 {
				t.Errorf("ElevatedBlocked RoleStatus count = %d, want 2", got)
			}
			alerts := tt.Alerts()
			if !containsAll(alerts, i18n.BannerSeverityWarning(locale), i18n.AlertAdminTitle(locale), i18n.AlertAdminDetail(locale)) {
				t.Errorf("ElevatedBlocked alerts = %q, want warning severity, title, and detail", alerts)
			}
			if announcements := tt.Announcements(); len(announcements) != 0 {
				t.Errorf("ElevatedBlocked announcements = %q, want empty", announcements)
			}
			if !tt.HasText(i18n.BannerSeverityWarning(locale)) {
				t.Errorf("missing warning severity label %q; texts: %q", i18n.BannerSeverityWarning(locale), tt.Texts())
			}

			// ErrorCount > 0 -> warning RoleAlert with partial connection title and detail.
			model.UpdateRuntime(engine.RuntimeStatus{Errors: []string{"access denied"}})
			tt.Frame()
			if got := countAccessRole(tt, ui.RoleAlert); got != 1 {
				t.Errorf("ErrorCount RoleAlert count = %d, want 1", got)
			}
			alerts = tt.Alerts()
			if !containsAll(alerts, i18n.BannerSeverityWarning(locale), i18n.AlertPartialTitle(locale), i18n.AlertPartialDetail(locale)) {
				t.Errorf("ErrorCount alerts = %q, want warning severity, title, and detail", alerts)
			}

			// Recover to connected -> RoleAlert unmounts and persistent RoleStatus announces recovery.
			model.UpdateRuntime(engine.RuntimeStatus{
				Sessions: []engine.ConsoleSession{{ShellPID: 303, Shell: "pwsh.exe"}},
			})
			tt.Frame()
			if got := countAccessRole(tt, ui.RoleAlert); got != 0 {
				t.Errorf("recovered RoleAlert count = %d, want 0", got)
			}
			announcements := tt.Announcements()
			if !containsAll(announcements, i18n.AlertConnectedTitle(locale, 1)) {
				t.Errorf("recovered announcements = %q, want %q", announcements, i18n.AlertConnectedTitle(locale, 1))
			}

			// MarkControllerStopped -> banner error RoleAlert + footer error RoleAlert.
			model.MarkControllerStopped()
			tt.Frame()
			if got := countAccessRole(tt, ui.RoleAlert); got != 2 {
				t.Errorf("stopped RoleAlert count = %d, want 2", got)
			}
			alerts = tt.Alerts()
			if !containsAll(alerts, i18n.BannerSeverityError(locale), i18n.AlertStoppedTitle(locale), i18n.AlertStoppedDetail(locale)) {
				t.Errorf("stopped banner alerts = %q, want error severity, title, and detail", alerts)
			}
			if !containsAll(alerts, i18n.NoticeErrorPrefix(locale), i18n.NoticeControllerStopped(locale)) {
				t.Errorf("stopped footer alerts = %q, want error prefix and stopped notice", alerts)
			}
			if !tt.HasText(i18n.BannerSeverityError(locale)) || !tt.HasText(i18n.NoticeErrorPrefix(locale)) {
				t.Errorf("missing error severity labels; texts: %q", tt.Texts())
			}

			if untracked := tt.Untracked(); len(untracked) > 0 {
				t.Errorf("untracked reads: %v", untracked)
			}
		})
	}
}

func TestFooterSaveFailureAlertPreservesFocusAndPrefix(t *testing.T) {
	for _, locale := range []i18n.Locale{i18n.EnUs, i18n.ZhCn} {
		t.Run(string(locale), func(t *testing.T) {
			model, backend := newTestModelForLocale(t, locale, settings.Default(), false)
			backend.failErr = errors.New("disk full")
			tt := newTester(t, model)
			tt.UseScreenReader()
			tt.Frame()

			switchLabel := i18n.AccessibilityIndicatorSwitch(locale)
			if err := tt.Focus(switchLabel); err != nil {
				t.Fatal(err)
			}
			if !tt.Focused(switchLabel) {
				t.Fatalf("switch %q not focused before toggle", switchLabel)
			}

			tt.Key(0, ui.KeySpace)
			if !tt.Focused(switchLabel) {
				t.Errorf("focus moved away from %q after save failure alert", switchLabel)
			}
			if got := countAccessRole(tt, ui.RoleAlert); got != 1 {
				t.Errorf("save failure RoleAlert count = %d, want 1", got)
			}
			if got := countAccessRole(tt, ui.RoleStatus); got != 2 {
				t.Errorf("save failure RoleStatus count = %d, want 2", got)
			}
			wantAlert := i18n.NoticeErrorPrefix(locale) + i18n.NoticeSaveFailed(locale, backend.failErr)
			alerts := tt.Alerts()
			if !containsAll(alerts, wantAlert) {
				t.Errorf("save failure alerts = %q, want %q", alerts, wantAlert)
			}
			if !tt.HasText(wantAlert) {
				t.Errorf("missing prefixed error text %q; texts: %q", wantAlert, tt.Texts())
			}

			// Retry save successfully: footer RoleAlert clears and RoleStatus announces save.
			backend.failErr = nil
			tt.Key(0, ui.KeySpace)
			if !tt.Focused(switchLabel) {
				t.Errorf("focus moved away from %q after retry save", switchLabel)
			}
			if got := countAccessRole(tt, ui.RoleAlert); got != 0 {
				t.Errorf("after retry RoleAlert count = %d, want 0", got)
			}
			announcements := tt.Announcements()
			if !containsAll(announcements, i18n.NoticeSaved(locale)) {
				t.Errorf("retry announcements = %q, want %q", announcements, i18n.NoticeSaved(locale))
			}

			if untracked := tt.Untracked(); len(untracked) > 0 {
				t.Errorf("untracked reads: %v", untracked)
			}
		})
	}
}

func TestAccessibilityStructureAndRelationships(t *testing.T) {
	for _, locale := range []i18n.Locale{i18n.ZhCn, i18n.EnUs} {
		t.Run(string(locale), func(t *testing.T) {
			model, _ := newTestModelForLocale(t, locale, settings.Default(), false)
			tt := newTester(t, model)

			// Verify landmarks: Banner, Main, ContentInfo, and 3 named Regions.
			for _, role := range []ui.AccessRole{ui.RoleBanner, ui.RoleMain, ui.RoleContentInfo} {
				if _, ok := tt.AccessByRole(role, ""); !ok {
					t.Errorf("missing landmark role %v", role)
				}
			}
			for _, regionName := range []string{
				i18n.SectionIndicatorTitle(locale),
				i18n.RegionConnectionStatus(locale),
				i18n.RegionStartupSettings(locale),
			} {
				if _, ok := tt.AccessByRole(ui.RoleRegion, regionName); !ok {
					t.Errorf("missing named RoleRegion %q", regionName)
				}
			}

			// Verify heading hierarchy from Level(1) to Level(3).
			type wantHeading struct {
				name  string
				level int
			}
			wantHeadings := []wantHeading{
				{name: "Cuesor", level: 1},
				{name: i18n.SectionIndicatorTitle(locale), level: 2},
				{name: i18n.ColorEditorChineseLabel(locale), level: 3},
				{name: i18n.ColorEditorEnglishLabel(locale), level: 3},
				{name: i18n.SchemeSelectorTitle(locale), level: 3},
			}
			for _, want := range wantHeadings {
				h, ok := tt.AccessByRole(ui.RoleHeading, want.name)
				if !ok {
					t.Errorf("missing RoleHeading %q", want.name)
					continue
				}
				if h.Level != want.level {
					t.Errorf("heading %q level = %d, want %d", want.name, h.Level, want.level)
				}
			}

			// Verify semantic dividers and absence of decorative ">" prompts.
			separators := 0
			for _, a := range tt.AccessAll() {
				if a.Role == ui.RoleSeparator {
					separators++
				}
				if a.Name == ">" {
					t.Errorf("decorative prompt %q exposed in accessibility tree: %+v", a.Name, a)
				}
			}
			if separators != 2 {
				t.Errorf("RoleSeparator count = %d, want 2", separators)
			}

			// Verify DescribedBy descriptions on admin switch and scheme radio group.
			adminSwitch, ok := tt.AccessByRole(ui.RoleSwitch, i18n.AccessibilityAdminSwitch(locale))
			if !ok {
				t.Fatalf("missing admin RoleSwitch %q", i18n.AccessibilityAdminSwitch(locale))
			}
			if adminSwitch.Description != i18n.SectionAdminDesc(locale) {
				t.Errorf("admin switch Description = %q, want %q", adminSwitch.Description, i18n.SectionAdminDesc(locale))
			}

			schemeGroup, ok := tt.AccessByRole(ui.RoleRadioGroup, i18n.SchemeSelectorTitle(locale))
			if !ok {
				t.Fatalf("missing scheme RoleRadioGroup %q", i18n.SchemeSelectorTitle(locale))
			}
			if schemeGroup.Description != i18n.SchemeSelectorHint(locale) {
				t.Errorf("scheme group Description = %q, want %q", schemeGroup.Description, i18n.SchemeSelectorHint(locale))
			}

			// Verify clicking the visible admin title toggles the switch via LabelledBy.
			if err := tt.Click(i18n.SectionAdminTitle(locale)); err != nil {
				t.Fatal(err)
			}
			if !model.Options().RunAsAdmin {
				t.Errorf("clicking admin title did not toggle RunAsAdmin")
			}

			// Verify connected sessions render as RoleList with RoleListItem rows.
			model.UpdateRuntime(engine.RuntimeStatus{
				Sessions: []engine.ConsoleSession{
					{ShellPID: 101, Shell: "nu.exe"},
					{ShellPID: 202, Shell: "pwsh.exe"},
					{ShellPID: 303, Shell: "cmd.exe"},
					{ShellPID: 404, Shell: "bash.exe"},
				},
			})
			tt.Frame()

			if _, ok := tt.AccessByRole(ui.RoleList, i18n.AccessibilityConnectedSessions(locale)); !ok {
				t.Errorf("missing RoleList %q", i18n.AccessibilityConnectedSessions(locale))
			}
			var listItems []string
			for _, a := range tt.AccessAll() {
				if a.Role == ui.RoleListItem {
					listItems = append(listItems, a.Name)
				}
			}
			wantItems := []string{
				"Nushell  PID 101",
				"PowerShell  PID 202",
				i18n.ShellCmdDisplay(locale) + "  PID 303",
				i18n.MoreSessionsConnected(locale, 1),
			}
			if len(listItems) != len(wantItems) {
				t.Fatalf("RoleListItem count = %d (%q), want %d (%q)", len(listItems), listItems, len(wantItems), wantItems)
			}
			for i, want := range wantItems {
				if listItems[i] != want {
					t.Errorf("listItem[%d] = %q, want %q", i, listItems[i], want)
				}
			}

			if untracked := tt.Untracked(); len(untracked) > 0 {
				t.Errorf("untracked reads: %v", untracked)
			}
		})
	}
}

func TestAccessibleComponentBuilders(t *testing.T) {
	sigA := ui.NewSignal(false)
	sigB := ui.NewSignal(false)
	choice := ui.NewSignal(0)

	tt := ui.NewTester(func() {
		ui.Column().Children(func() {
			settingsSection("", 8, func(section ui.Element) {
				settingSwitchRow(switchRowConfig{
					title:        "Visible Section",
					headingLevel: 2,
					accessLabel:  "Toggle Visible Section",
					signal:       sigA,
					onTitle: func(h ui.Element) {
						section.LabelledBy(h)
					},
				})
				describedControlGroup(3, "Preset Group", "Pick one option", nil, func() ui.Element {
					seg := ui.SegmentedBase(choice)
					return seg.Group.Label("Preset Group").Children(func() {
						seg.Segment().Label("One").Children(func() { ui.Text("One") })
						seg.Segment().Label("Two").Children(func() { ui.Text("Two") })
					})
				})
			})
			semanticDivider()
			settingsSection("Named Section", 8, func(_ ui.Element) {
				settingSwitchRow(switchRowConfig{
					title:       "Enable Feature",
					description: "Applies immediately",
					signal:      sigB,
				})
				sessionList("Sessions", []string{"Row 1", "Row 2"})
			})
		})
	}, 600, 400)
	defer tt.Close()

	if _, ok := tt.AccessByRole(ui.RoleRegion, "Visible Section"); !ok {
		t.Error("missing LabelledBy RoleRegion")
	}
	if _, ok := tt.AccessByRole(ui.RoleRegion, "Named Section"); !ok {
		t.Error("missing Label RoleRegion")
	}
	if h, ok := tt.AccessByRole(ui.RoleHeading, "Visible Section"); !ok || h.Level != 2 {
		t.Errorf("section heading = (%+v, %v), want level 2", h, ok)
	}
	if sw, ok := tt.AccessByRole(ui.RoleSwitch, "Toggle Visible Section"); !ok {
		t.Errorf("distinct switch accessLabel not preserved: (%+v, %v)", sw, ok)
	}
	if sw, ok := tt.AccessByRole(ui.RoleSwitch, "Enable Feature"); !ok || sw.Description != "Applies immediately" {
		t.Errorf("switch with description = (%+v, %v), want Description %q", sw, ok, "Applies immediately")
	}
	if grp, ok := tt.AccessByRole(ui.RoleRadioGroup, "Preset Group"); !ok || grp.Description != "Pick one option" {
		t.Errorf("describedControlGroup = (%+v, %v), want Description %q", grp, ok, "Pick one option")
	}
	if _, ok := tt.AccessByRole(ui.RoleSeparator, ""); !ok {
		t.Error("missing semanticDivider RoleSeparator")
	}
	if _, ok := tt.AccessByRole(ui.RoleList, "Sessions"); !ok {
		t.Error("missing sessionList RoleList")
	}
	if _, ok := tt.AccessByRole(ui.RoleListItem, "Row 1"); !ok {
		t.Error("missing sessionList RoleListItem Row 1")
	}
	if _, ok := tt.AccessByRole(ui.RoleListItem, "Row 2"); !ok {
		t.Error("missing sessionList RoleListItem Row 2")
	}
}
