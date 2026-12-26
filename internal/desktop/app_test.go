//go:build windows

package desktop

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/POLARIS0824/Cuesor/internal/settings"
)

func newTestApp(t *testing.T) *App {
	t.Helper()
	dir := t.TempDir()
	app := NewApp(dir, settings.Default())
	return app
}

func TestCommitChangesRegistryAndSaves(t *testing.T) {
	app := newTestApp(t)
	var autostart, admin []bool
	app.writeAutoStart = func(enabled bool, _ string) error {
		autostart = append(autostart, enabled)
		return nil
	}
	app.writeRunAsAdmin = func(enabled bool, _ string) error {
		admin = append(admin, enabled)
		return nil
	}
	next := settings.Default()
	next.AutoStart = true
	next.RunAsAdmin = true
	if err := app.commit(next); err != nil {
		t.Fatal(err)
	}
	if len(autostart) != 1 || !autostart[0] {
		t.Errorf("autostart calls = %v, want [true]", autostart)
	}
	if len(admin) != 1 || !admin[0] {
		t.Errorf("admin calls = %v, want [true]", admin)
	}
	loaded, err := settings.Load(app.dir)
	if err != nil || loaded != next {
		t.Fatalf("loaded = %+v, %v; want saved", loaded, err)
	}
}

func TestCommitRollsBackRegistryWhenSaveFails(t *testing.T) {
	app := newTestApp(t)
	var autostart, admin []bool
	app.writeAutoStart = func(enabled bool, _ string) error {
		autostart = append(autostart, enabled)
		return nil
	}
	app.writeRunAsAdmin = func(enabled bool, _ string) error {
		admin = append(admin, enabled)
		return nil
	}
	// A file where the data directory should be makes Save fail.
	blocker := filepath.Join(app.dir, "blocker")
	if err := os.WriteFile(blocker, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	app.dir = filepath.Join(blocker, "data")

	next := settings.Default()
	next.AutoStart = true
	next.RunAsAdmin = true
	if err := app.commit(next); err == nil {
		t.Fatal("commit succeeded, want save error")
	}
	if len(autostart) != 2 || autostart[0] != true || autostart[1] != false {
		t.Errorf("autostart calls = %v, want [true false]", autostart)
	}
	if len(admin) != 2 || admin[0] != true || admin[1] != false {
		t.Errorf("admin calls = %v, want [true false]", admin)
	}
}

func TestCommitRollsBackAutoStartWhenAdminRegistryFails(t *testing.T) {
	app := newTestApp(t)
	var autostart []bool
	app.writeAutoStart = func(enabled bool, _ string) error {
		autostart = append(autostart, enabled)
		return nil
	}
	app.writeRunAsAdmin = func(bool, string) error {
		return errors.New("access denied")
	}
	next := settings.Default()
	next.AutoStart = true
	next.RunAsAdmin = true
	if err := app.commit(next); err == nil {
		t.Fatal("commit succeeded, want registry error")
	}
	if len(autostart) != 2 || autostart[0] != true || autostart[1] != false {
		t.Errorf("autostart calls = %v, want [true false]", autostart)
	}
	loaded, err := settings.Load(app.dir)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.AutoStart || loaded.RunAsAdmin {
		t.Errorf("settings changed despite error: %+v", loaded)
	}
}

func TestOnTrayClickShowsWindowOnSingleActivation(t *testing.T) {
	app := newTestApp(t)
	if app.showPending {
		t.Fatal("showPending = true before tray click, want false")
	}
	app.onTrayClick()
	if !app.showPending {
		t.Fatal("showPending = false after single tray click, want true")
	}
	app.onTrayClick()
	if !app.showPending {
		t.Fatal("showPending = false after repeated tray click, want true")
	}
}
