package i18n

import (
	"errors"
	"strings"
	"testing"
)

func TestMessagesRenderNonEmptyForAllLocales(t *testing.T) {
	err := errors.New("err")
	for _, locale := range []Locale{ZhCn, EnUs} {
		values := []string{
			TrayTooltip(locale), TrayErrorIcon(locale), ErrorElevationFailed(locale),
			TrayMenuOpenSettings(locale), TrayMenuPause(locale), TrayMenuResume(locale), TrayMenuExit(locale),
			WindowTitle(locale), NoticeControllerStopped(locale), NoticeAutoSaved(locale), NoticeSaved(locale),
			NoticeSaveFailed(locale, err), NoticeErrorPrefix(locale), NoticeElevationPrompt(locale),
			AppearanceSystem(locale), AppearanceLight(locale), AppearanceDark(locale), AccessibilityAppearance(locale, "x"),
			ColorEditorChineseLabel(locale), ColorEditorChineseSample(locale), ColorEditorEnglishLabel(locale), ColorEditorEnglishSample(locale),
			ColorCustomButton(locale), AccessibilityCustomColor(locale, "x"),
			SchemeSelectorTitle(locale), SchemeSelectorHint(locale), SchemeResetButton(locale), AccessibilityScheme(locale, 1, "x"),
			BannerSeverityError(locale), BannerSeverityWarning(locale),
			AlertStoppedTitle(locale), AlertStoppedDetail(locale), AlertAdminTitle(locale), AlertAdminDetail(locale),
			AlertPartialTitle(locale), AlertPartialDetail(locale), AlertPausedTitle(locale), AlertWaitingTitle(locale), AlertWaitingDetail(locale),
			AlertConnectedTitle(locale, 2), ShellCmdDisplay(locale), MoreSessionsConnected(locale, 1),
			BtnRequestingElevation(locale), BtnRestartElevated(locale),
			SectionIndicatorTitle(locale), SwitchEnabled(locale), SwitchPaused(locale), AccessibilityIndicatorSwitch(locale),
			SectionAutostartTitle(locale), AccessibilityAutostartSwitch(locale),
			SectionAdminTitle(locale), SectionAdminDesc(locale), AccessibilityAdminSwitch(locale),
		}
		for index, value := range values {
			if value == "" {
				t.Errorf("locale %s string %d is empty", locale, index)
			}
		}
		names := SchemeNames(locale)
		for index, name := range names {
			if name == "" {
				t.Errorf("locale %s scheme %d is empty", locale, index)
			}
		}
	}
}

func TestTrayTooltipDescribesSingleClick(t *testing.T) {
	for _, locale := range []Locale{ZhCn, EnUs} {
		tooltip := TrayTooltip(locale)
		if tooltip == "" {
			t.Errorf("locale %s TrayTooltip is empty", locale)
		}
		lower := strings.ToLower(tooltip)
		if strings.Contains(lower, "double") || strings.Contains(tooltip, "双击") {
			t.Errorf("locale %s TrayTooltip = %q, must not reference double-clicking", locale, tooltip)
		}
	}
}
