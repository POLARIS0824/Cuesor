package settings

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"golang.org/x/sys/windows"

	"github.com/POLARIS0824/Cuesor/internal/ime"
)

func tempDir(t *testing.T) string {
	t.Helper()
	dir := filepath.Join(os.TempDir(), "cuesor-settings-test-"+t.Name()+"-"+time.Now().Format("150405.000000000"))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	return dir
}

func TestPersistsSettingsAndRejectsInvalidColorsWithoutOverwriting(t *testing.T) {
	dir := tempDir(t)
	settings := Default()
	settings.Appearance = AppearanceDark
	settings.CustomizeColor(true, 0xAA0011)
	if err := settings.Save(dir); err != nil {
		t.Fatal(err)
	}
	next := settings
	next.Enabled = false
	if err := next.Save(dir); err != nil {
		t.Fatal(err)
	}
	loaded, err := Load(dir)
	if err != nil || loaded != next {
		t.Fatalf("load = %+v, %v; want %+v", loaded, err, next)
	}
	invalid := next
	invalid.ColorSchemes[0].EnglishColor = "#bad\x1b"
	if err := invalid.Save(dir); err == nil {
		t.Fatal("invalid color saved")
	}
	loaded, err = Load(dir)
	if err != nil || loaded != next {
		t.Fatalf("load after invalid save = %+v, %v; want %+v", loaded, err, next)
	}
}

func TestSavesNewSettingsWhileAReaderHoldsThePreviousSnapshot(t *testing.T) {
	dir := tempDir(t)
	original := Default()
	if err := original.Save(dir); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "settings.json")
	pathPtr, err := windows.UTF16PtrFromString(path)
	if err != nil {
		t.Fatal(err)
	}
	handle, err := windows.CreateFile(
		pathPtr,
		windows.GENERIC_READ,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE,
		nil,
		windows.OPEN_EXISTING,
		windows.FILE_ATTRIBUTE_NORMAL,
		0,
	)
	if err != nil {
		t.Fatal(err)
	}
	reader := os.NewFile(uintptr(handle), path)
	updated := original
	updated.Enabled = false
	updated.Appearance = AppearanceDark
	if err := updated.Save(dir); err != nil {
		t.Fatal(err)
	}
	previousBytes := make([]byte, 4096)
	n, err := reader.Read(previousBytes)
	if err != nil {
		t.Fatal(err)
	}
	previous, err := Parse(previousBytes[:n])
	if err != nil {
		t.Fatal(err)
	}
	if previous != original {
		t.Fatalf("previous snapshot changed: %+v", previous)
	}
	loaded, err := Load(dir)
	if err != nil || loaded != updated {
		t.Fatalf("loaded = %+v, %v; want updated", loaded, err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != "settings.json" {
		t.Fatalf("unexpected leftover files: %v", entries)
	}
	_ = reader.Close()
}

func TestPreRedesignSettingsKeepColorsAndFollowSystemAppearance(t *testing.T) {
	dir := tempDir(t)
	legacy := `{"enabled":false,"chinese_color":"#20A78B","english_color":"#0077FF","auto_start":true}`
	if err := os.WriteFile(filepath.Join(dir, "settings.json"), []byte(legacy), 0o644); err != nil {
		t.Fatal(err)
	}
	settings, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if settings.Appearance != AppearanceSystem {
		t.Errorf("appearance = %q, want system", settings.Appearance)
	}
	if settings.ActiveColors().ChineseColor != "#20A78B" || settings.ActiveColors().EnglishColor != "#0077FF" {
		t.Errorf("active colors = %+v", settings.ActiveColors())
	}
	if settings.ColorSchemes[0].ChineseColor != "#20A78B" || settings.ColorSchemes[0].EnglishColor != "#0077FF" {
		t.Errorf("scheme 0 = %+v", settings.ColorSchemes[0])
	}
	if settings.ColorSchemes[1] != DefaultSchemes()[1] {
		t.Errorf("scheme 1 changed: %+v", settings.ColorSchemes[1])
	}
	if settings.Enabled || !settings.AutoStart || settings.RunAsAdmin {
		t.Errorf("unexpected flags: %+v", settings)
	}
	if err := settings.Save(dir); err != nil {
		t.Fatal(err)
	}
	reloaded, err := Load(dir)
	if err != nil || reloaded != settings {
		t.Fatalf("reload = %+v, %v", reloaded, err)
	}
}

func TestAllSixSchemesKeepIndependentColorsAcrossRestartAndReset(t *testing.T) {
	dir := tempDir(t)
	settings := Default()
	for index := 0; index < 6; index++ {
		settings.SelectScheme(index)
		settings.CustomizeColor(true, 0x110022+uint32(index)*0x10101)
		settings.CustomizeColor(false, 0x005588+uint32(index)*0x10101)
		if err := settings.Save(dir); err != nil {
			t.Fatal(err)
		}
		loaded, err := Load(dir)
		if err != nil || loaded != settings {
			t.Fatalf("reload scheme %d: %+v, %v", index, loaded, err)
		}
	}
	custom := settings.ColorSchemes
	for index, scheme := range custom {
		settings.SelectScheme(index)
		if settings.ActiveColors() != scheme {
			t.Errorf("active colors for scheme %d = %+v, want %+v", index, settings.ActiveColors(), scheme)
		}
	}
	settings.SelectScheme(2)
	settings.ResetActiveScheme()
	for index, scheme := range custom {
		expected := scheme
		if index == 2 {
			expected = DefaultSchemes()[2]
		}
		if settings.ColorSchemes[index] != expected {
			t.Errorf("scheme %d = %+v, want %+v", index, settings.ColorSchemes[index], expected)
		}
	}
	settings.ColorSchemes[5].ChineseColor = "invalid"
	if err := settings.Save(dir); err == nil {
		t.Fatal("invalid scheme saved")
	}
	loaded, err := Load(dir)
	if err != nil || loaded.ColorSchemes != custom {
		t.Fatalf("failed save overwrote scheme: %+v, %v", loaded, err)
	}
}

func TestImportsEffectiveLegacyColorsOnceAndSavesOnlySchemes(t *testing.T) {
	dir := tempDir(t)
	original := Default()
	original.SelectScheme(3)
	jsonData, err := jsonMarshal(original)
	if err != nil {
		t.Fatal(err)
	}
	fields := map[string]any{}
	if err := jsonUnmarshal(jsonData, &fields); err != nil {
		t.Fatal(err)
	}
	fields["chinese_color"] = "#123456"
	fields["english_color"] = "#ABCDEF"
	raw, err := jsonMarshal(fields)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "settings.json"), raw, 0o644); err != nil {
		t.Fatal(err)
	}
	settings, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if settings.ActiveScheme != 3 {
		t.Errorf("active scheme = %d, want 3", settings.ActiveScheme)
	}
	colors, err := settings.Colors()
	if err != nil {
		t.Fatal(err)
	}
	if colors.Chinese != ime.Color(0x123456) || colors.Latin != ime.Color(0xABCDEF) {
		t.Errorf("colors = %+v", colors)
	}
	for _, index := range []int{0, 1, 2, 4, 5} {
		if settings.ColorSchemes[index] != original.ColorSchemes[index] {
			t.Errorf("scheme %d changed: %+v", index, settings.ColorSchemes[index])
		}
	}
	if err := settings.Save(dir); err != nil {
		t.Fatal(err)
	}
	saved, err := os.ReadFile(filepath.Join(dir, "settings.json"))
	if err != nil {
		t.Fatal(err)
	}
	savedFields := map[string]any{}
	if err := jsonUnmarshal(saved, &savedFields); err != nil {
		t.Fatal(err)
	}
	if _, ok := savedFields["chinese_color"]; ok {
		t.Error("legacy chinese_color was saved")
	}
	if _, ok := savedFields["english_color"]; ok {
		t.Error("legacy english_color was saved")
	}
	reloaded, err := Load(dir)
	if err != nil || reloaded != settings {
		t.Fatalf("reload = %+v, %v", reloaded, err)
	}
	if err := reloaded.Save(dir); err != nil {
		t.Fatal(err)
	}
	savedAgain, _ := os.ReadFile(filepath.Join(dir, "settings.json"))
	if string(savedAgain) != string(saved) {
		t.Errorf("second save differs:\n%s\n%s", saved, savedAgain)
	}
}

func TestPartialLegacyPairKeepsTheOtherSelectedColor(t *testing.T) {
	dir := tempDir(t)
	original := Default()
	original.SelectScheme(4)
	jsonData, _ := jsonMarshal(original)
	fields := map[string]any{}
	_ = jsonUnmarshal(jsonData, &fields)
	fields["chinese_color"] = "#123456"
	raw, _ := jsonMarshal(fields)
	if err := os.WriteFile(filepath.Join(dir, "settings.json"), raw, 0o644); err != nil {
		t.Fatal(err)
	}
	settings, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if settings.ActiveColors().ChineseColor != "#123456" {
		t.Errorf("chinese = %q", settings.ActiveColors().ChineseColor)
	}
	if settings.ActiveColors().EnglishColor != original.ActiveColors().EnglishColor {
		t.Errorf("english = %q, want %q", settings.ActiveColors().EnglishColor, original.ActiveColors().EnglishColor)
	}
}

func TestRejectsInvalidMigrationDataWithoutOverwritingTheFile(t *testing.T) {
	dir := tempDir(t)
	originalData, _ := jsonMarshal(Default())
	original := map[string]any{}
	_ = jsonUnmarshal(originalData, &original)
	clone := func() map[string]any {
		raw, _ := jsonMarshal(original)
		out := map[string]any{}
		_ = jsonUnmarshal(raw, &out)
		return out
	}
	badIndex := clone()
	badIndex["active_scheme"] = 6
	badLegacy := clone()
	badLegacy["chinese_color"] = "invalid"
	badScheme := clone()
	badScheme["color_schemes"].([]any)[5].(map[string]any)["english_color"] = "invalid"
	badLength := clone()
	badLength["color_schemes"] = []any{}
	path := filepath.Join(dir, "settings.json")
	for _, fields := range []map[string]any{badIndex, badLegacy, badScheme, badLength} {
		raw, _ := jsonMarshal(fields)
		if err := os.WriteFile(path, raw, 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := Load(dir); err == nil {
			t.Errorf("Load accepted invalid settings %s", raw)
		}
		got, _ := os.ReadFile(path)
		if string(got) != string(raw) {
			t.Errorf("invalid file was overwritten")
		}
	}
}

func TestWindowSizeRoundTripsAndRestoresWithinTheAvailableDisplay(t *testing.T) {
	dir := tempDir(t)
	if got := LoadWindowSize(dir); got != DefaultWindowSize() {
		t.Errorf("default size = %+v", got)
	}
	resized := WindowSize{Width: 1024, Height: 720}
	if err := WriteJSON(filepath.Join(dir, "window.json"), resized); err != nil {
		t.Fatal(err)
	}
	if got := LoadWindowSize(dir); got != resized {
		t.Errorf("loaded size = %+v, want %+v", got, resized)
	}
	if got := resized.Constrained(900, 650); got != (WindowSize{Width: 900, Height: 650}) {
		t.Errorf("constrained = %+v", got)
	}
	if err := os.WriteFile(filepath.Join(dir, "window.json"), []byte("corrupt file"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := LoadWindowSize(dir); got != DefaultWindowSize() {
		t.Errorf("corrupt window size = %+v, want default", got)
	}
}

func TestWindowSizeAcceptsMinimumReflowBoundsAndRejectsSmaller(t *testing.T) {
	if MinWindowSize != (WindowSize{Width: 320, Height: 256}) {
		t.Fatalf("MinWindowSize = %+v, want 320x256", MinWindowSize)
	}
	if DefaultWindowSize() != (WindowSize{Width: 880, Height: 600}) {
		t.Fatalf("DefaultWindowSize() = %+v, want 880x600", DefaultWindowSize())
	}

	dir := tempDir(t)
	minSize := WindowSize{Width: 320, Height: 256}
	if err := WriteJSON(filepath.Join(dir, "window.json"), minSize); err != nil {
		t.Fatal(err)
	}
	if got := LoadWindowSize(dir); got != minSize {
		t.Errorf("LoadWindowSize(320x256) = %+v, want %+v", got, minSize)
	}

	for _, tooSmall := range []WindowSize{
		{Width: 319, Height: 256},
		{Width: 320, Height: 255},
		{Width: 200, Height: 180},
	} {
		if err := WriteJSON(filepath.Join(dir, "window.json"), tooSmall); err != nil {
			t.Fatal(err)
		}
		if got := LoadWindowSize(dir); got != DefaultWindowSize() {
			t.Errorf("LoadWindowSize(%+v) = %+v, want default %+v", tooSmall, got, DefaultWindowSize())
		}
	}

	if got := minSize.Constrained(800, 600); got != minSize {
		t.Errorf("320x256.Constrained(800, 600) = %+v, want %+v", got, minSize)
	}
	if got := minSize.Constrained(320, 256); got != minSize {
		t.Errorf("320x256.Constrained(320, 256) = %+v, want %+v", got, minSize)
	}
	if got := (WindowSize{Width: 200, Height: 180}).Constrained(800, 600); got != minSize {
		t.Errorf("200x180.Constrained(800, 600) = %+v, want %+v", got, minSize)
	}
	if got := DefaultWindowSize().Constrained(240, 200); got != minSize {
		t.Errorf("default.Constrained(240, 200) = %+v, want %+v", got, minSize)
	}
}

func TestAdminSettingsPersistAndDefaultProperly(t *testing.T) {
	dir := tempDir(t)
	loaded, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.RunAsAdmin {
		t.Error("run_as_admin default should be false")
	}
	custom := loaded
	custom.RunAsAdmin = true
	if err := custom.Save(dir); err != nil {
		t.Fatal(err)
	}
	reloaded, err := Load(dir)
	if err != nil || !reloaded.RunAsAdmin {
		t.Fatalf("admin setting did not persist: %+v, %v", reloaded, err)
	}
}

func TestLegacyObsidianFieldIsIgnored(t *testing.T) {
	dir := tempDir(t)
	raw := `{"enabled":true,"obsidian_enabled":false}`
	if err := os.WriteFile(filepath.Join(dir, "settings.json"), []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
	loaded, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if loaded != Default() {
		t.Errorf("loaded = %+v, want default", loaded)
	}
}

func stubDataDirectoryHooks(t *testing.T, elevated func() (bool, error), knownFolder func() (string, error)) {
	t.Helper()
	origElevated := currentProcessElevated
	origKnown := knownLocalAppData
	if elevated != nil {
		currentProcessElevated = elevated
	}
	if knownFolder != nil {
		knownLocalAppData = knownFolder
	}
	t.Cleanup(func() {
		currentProcessElevated = origElevated
		knownLocalAppData = origKnown
	})
}

func TestDataDirectoryIgnoresOverrideAndEnvLocalAppDataWhenElevated(t *testing.T) {
	t.Setenv("CUESOR_DATA_DIR", `C:\Redirected\Cuesor`)
	t.Setenv("LOCALAPPDATA", `C:\Forged\LocalAppData`)
	stubDataDirectoryHooks(
		t,
		func() (bool, error) { return true, nil },
		func() (string, error) { return `C:\Users\Admin\AppData\Local`, nil },
	)

	got, err := DataDirectory()
	if err != nil {
		t.Fatalf("DataDirectory() error = %v", err)
	}
	want := filepath.Join(`C:\Users\Admin\AppData\Local`, "Cuesor")
	if got != want {
		t.Fatalf("DataDirectory() = %q, want %q", got, want)
	}
}

func TestDataDirectoryFailsClosedWhenElevationCheckFails(t *testing.T) {
	t.Setenv("CUESOR_DATA_DIR", `C:\Redirected\Cuesor`)
	t.Setenv("LOCALAPPDATA", `C:\Forged\LocalAppData`)
	stubDataDirectoryHooks(
		t,
		func() (bool, error) { return false, errors.New("access denied") },
		func() (string, error) { return `C:\Users\Admin\AppData\Local`, nil },
	)

	got, err := DataDirectory()
	if err != nil {
		t.Fatalf("DataDirectory() error = %v", err)
	}
	want := filepath.Join(`C:\Users\Admin\AppData\Local`, "Cuesor")
	if got != want {
		t.Fatalf("DataDirectory() = %q, want %q", got, want)
	}
}

func TestDataDirectoryReturnsErrorWhenElevatedKnownFolderFails(t *testing.T) {
	t.Setenv("CUESOR_DATA_DIR", `C:\Redirected\Cuesor`)
	t.Setenv("LOCALAPPDATA", `C:\Forged\LocalAppData`)
	stubDataDirectoryHooks(
		t,
		func() (bool, error) { return true, nil },
		func() (string, error) { return "", errors.New("known folder failed") },
	)

	if got, err := DataDirectory(); err == nil {
		t.Fatalf("DataDirectory() = %q, nil; want error", got)
	}
}

func TestDataDirectoryRejectsEmptyAndRelativeOverrideWhenNotElevated(t *testing.T) {
	stubDataDirectoryHooks(
		t,
		func() (bool, error) { return false, nil },
		func() (string, error) { return `C:\Users\Standard\AppData\Local`, nil },
	)

	invalid := []string{
		"",
		"   \t\n  ",
		".",
		"relative/dir",
		"./data",
		"../escape",
		`\drive-relative\dir`,
		`C:drive-relative\dir`,
	}
	for _, value := range invalid {
		t.Run("value="+value, func(t *testing.T) {
			t.Setenv("CUESOR_DATA_DIR", value)
			if got, err := DataDirectory(); err == nil {
				t.Fatalf("DataDirectory() with %q = %q, nil; want error", value, got)
			}
		})
	}
}

func TestDataDirectoryNormalizesValidAbsoluteOverrideWhenNotElevated(t *testing.T) {
	stubDataDirectoryHooks(
		t,
		func() (bool, error) { return false, nil },
		func() (string, error) { return `C:\Users\Standard\AppData\Local`, nil },
	)

	t.Setenv("CUESOR_DATA_DIR", "  C:/Users/Alice/Cuesor/../CuesorData//  ")
	got, err := DataDirectory()
	if err != nil {
		t.Fatalf("DataDirectory() error = %v", err)
	}
	want := filepath.Clean(`C:\Users\Alice\CuesorData`)
	if got != want {
		t.Fatalf("DataDirectory() = %q, want %q", got, want)
	}
}

func TestDataDirectoryUsesLocalAppDataWhenNotElevatedAndOverrideUnset(t *testing.T) {
	stubDataDirectoryHooks(
		t,
		func() (bool, error) { return false, nil },
		func() (string, error) { return `C:\Users\Known\AppData\Local`, nil },
	)
	t.Setenv("CUESOR_DATA_DIR", "")
	if err := os.Unsetenv("CUESOR_DATA_DIR"); err != nil {
		t.Fatal(err)
	}
	t.Setenv("LOCALAPPDATA", `C:\Users\Standard\AppData\Local`)

	got, err := DataDirectory()
	if err != nil {
		t.Fatalf("DataDirectory() error = %v", err)
	}
	want := filepath.Join(`C:\Users\Standard\AppData\Local`, "Cuesor")
	if got != want {
		t.Fatalf("DataDirectory() = %q, want %q", got, want)
	}
}

func stubLoaderHooks(t *testing.T, readFn func(string) ([]byte, error), parseFn func([]byte) (Settings, error)) {
	t.Helper()
	origRead := readSettingsFile
	origParse := parseSettings
	if readFn != nil {
		readSettingsFile = readFn
	}
	if parseFn != nil {
		parseSettings = parseFn
	}
	t.Cleanup(func() {
		readSettingsFile = origRead
		parseSettings = origParse
	})
}

func TestLoaderCachesUnchangedSettingsAndSkipsReparsing(t *testing.T) {
	dir := tempDir(t)
	initial := Default()
	initial.Appearance = AppearanceDark
	initial.CustomizeColor(true, 0x112233)
	if err := initial.Save(dir); err != nil {
		t.Fatal(err)
	}

	reads := 0
	parses := 0
	origRead := readSettingsFile
	origParse := parseSettings
	stubLoaderHooks(
		t,
		func(name string) ([]byte, error) {
			reads++
			return origRead(name)
		},
		func(data []byte) (Settings, error) {
			parses++
			return origParse(data)
		},
	)

	loader := NewLoader(dir)
	first, err := loader.Load()
	if err != nil {
		t.Fatalf("first Load() error = %v", err)
	}
	if first != initial {
		t.Fatalf("first Load() = %+v, want %+v", first, initial)
	}
	if reads != 1 || parses != 1 {
		t.Fatalf("after first Load(): reads=%d parses=%d, want 1, 1", reads, parses)
	}

	for i := 0; i < 3; i++ {
		cached, err := loader.Load()
		if err != nil {
			t.Fatalf("unchanged Load() #%d error = %v", i+1, err)
		}
		if cached != initial {
			t.Fatalf("unchanged Load() #%d = %+v, want %+v", i+1, cached, initial)
		}
	}
	if reads != 1 || parses != 1 {
		t.Fatalf("unchanged reloads re-read or re-parsed settings.json: reads=%d parses=%d, want 1, 1", reads, parses)
	}
}

func TestLoaderHandlesMissingCreationAndDeletion(t *testing.T) {
	dir := tempDir(t)
	reads := 0
	parses := 0
	origRead := readSettingsFile
	origParse := parseSettings
	stubLoaderHooks(
		t,
		func(name string) ([]byte, error) {
			reads++
			return origRead(name)
		},
		func(data []byte) (Settings, error) {
			parses++
			return origParse(data)
		},
	)

	loader := NewLoader(dir)
	got, err := loader.Load()
	if err != nil {
		t.Fatalf("missing initial Load() error = %v", err)
	}
	if got != Default() {
		t.Fatalf("missing initial Load() = %+v, want Default()", got)
	}
	got, err = loader.Load()
	if err != nil || got != Default() {
		t.Fatalf("missing second Load() = %+v, %v; want Default()", got, err)
	}
	if reads != 0 || parses != 0 {
		t.Fatalf("missing settings.json triggered reads=%d parses=%d, want 0, 0", reads, parses)
	}

	created := Default()
	created.Enabled = false
	created.Appearance = AppearanceLight
	if err := created.Save(dir); err != nil {
		t.Fatal(err)
	}
	got, err = loader.Load()
	if err != nil {
		t.Fatalf("Load() after creation error = %v", err)
	}
	if got != created {
		t.Fatalf("Load() after creation = %+v, want %+v", got, created)
	}
	if reads != 1 || parses != 1 {
		t.Fatalf("after creation: reads=%d parses=%d, want 1, 1", reads, parses)
	}

	if err := os.Remove(filepath.Join(dir, "settings.json")); err != nil {
		t.Fatal(err)
	}
	got, err = loader.Load()
	if err != nil {
		t.Fatalf("Load() after deletion error = %v", err)
	}
	if got != Default() {
		t.Fatalf("Load() after deletion = %+v, want Default()", got)
	}
	got, err = loader.Load()
	if err != nil || got != Default() {
		t.Fatalf("second Load() after deletion = %+v, %v; want Default()", got, err)
	}
	if reads != 1 || parses != 1 {
		t.Fatalf("deletion triggered extra reads=%d parses=%d, want 1, 1", reads, parses)
	}
}

func TestLoaderHandlesDisappearingFileBetweenStatAndRead(t *testing.T) {
	dir := tempDir(t)
	initial := Default()
	initial.Enabled = false
	if err := initial.Save(dir); err != nil {
		t.Fatal(err)
	}

	stubLoaderHooks(
		t,
		func(string) ([]byte, error) {
			return nil, os.ErrNotExist
		},
		nil,
	)

	loader := NewLoader(dir)
	got, err := loader.Load()
	if err != nil {
		t.Fatalf("Load() when read returns ErrNotExist error = %v", err)
	}
	if got != Default() {
		t.Fatalf("Load() when read returns ErrNotExist = %+v, want Default()", got)
	}
	if loader.stamp.exists {
		t.Fatalf("expected stamp.exists = false after ErrNotExist")
	}
}

func TestLoaderRetriesInvalidJSONAndRecovers(t *testing.T) {
	dir := tempDir(t)
	path := filepath.Join(dir, "settings.json")

	initial := Default()
	initial.Appearance = AppearanceDark
	if err := initial.Save(dir); err != nil {
		t.Fatal(err)
	}

	loader := NewLoader(dir)
	got, err := loader.Load()
	if err != nil || got != initial {
		t.Fatalf("initial Load() = %+v, %v; want %+v", got, err, initial)
	}

	if err := os.WriteFile(path, []byte("{invalid json"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := loader.Load(); err == nil {
		t.Fatal("Load() accepted invalid JSON, want error")
	}
	if _, err := loader.Load(); err == nil {
		t.Fatal("second Load() on unchanged invalid JSON succeeded, want error retry")
	}

	fixed := Default()
	fixed.Enabled = false
	fixed.Appearance = AppearanceLight
	if err := fixed.Save(dir); err != nil {
		t.Fatal(err)
	}
	got, err = loader.Load()
	if err != nil {
		t.Fatalf("Load() after fixing invalid JSON error = %v", err)
	}
	if got != fixed {
		t.Fatalf("Load() after fixing invalid JSON = %+v, want %+v", got, fixed)
	}
}

func TestLoaderReloadsAfterAtomicSaveReplacement(t *testing.T) {
	dir := tempDir(t)
	initial := Default()
	if err := initial.Save(dir); err != nil {
		t.Fatal(err)
	}

	reads := 0
	parses := 0
	origRead := readSettingsFile
	origParse := parseSettings
	stubLoaderHooks(
		t,
		func(name string) ([]byte, error) {
			reads++
			return origRead(name)
		},
		func(data []byte) (Settings, error) {
			parses++
			return origParse(data)
		},
	)

	loader := NewLoader(dir)
	got, err := loader.Load()
	if err != nil || got != initial {
		t.Fatalf("initial Load() = %+v, %v; want %+v", got, err, initial)
	}

	updated := initial
	updated.Enabled = false
	updated.Appearance = AppearanceDark
	updated.CustomizeColor(false, 0x334455)
	if err := updated.Save(dir); err != nil {
		t.Fatal(err)
	}

	got, err = loader.Load()
	if err != nil {
		t.Fatalf("Load() after atomic Save error = %v", err)
	}
	if got != updated {
		t.Fatalf("Load() after atomic Save = %+v, want %+v", got, updated)
	}
	if reads != 2 || parses != 2 {
		t.Fatalf("after atomic Save: reads=%d parses=%d, want 2, 2", reads, parses)
	}

	got, err = loader.Load()
	if err != nil || got != updated {
		t.Fatalf("steady-state Load() after atomic Save = %+v, %v; want %+v", got, err, updated)
	}
	if reads != 2 || parses != 2 {
		t.Fatalf("steady-state after atomic Save re-parsed: reads=%d parses=%d, want 2, 2", reads, parses)
	}
}

func BenchmarkLoadUnchanged(b *testing.B) {
	dir := b.TempDir()
	if err := Default().Save(dir); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := Load(dir); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkLoaderLoadUnchanged(b *testing.B) {
	dir := b.TempDir()
	if err := Default().Save(dir); err != nil {
		b.Fatal(err)
	}
	loader := NewLoader(dir)
	if _, err := loader.Load(); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := loader.Load(); err != nil {
			b.Fatal(err)
		}
	}
}
