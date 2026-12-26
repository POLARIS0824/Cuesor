//go:build windows

package desktop

import (
	_ "embed"
	"fmt"
	"os"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"golang.org/x/sys/windows"

	"github.com/POLARIS0824/Cuesor/internal/engine"
	"github.com/POLARIS0824/Cuesor/internal/i18n"
	"github.com/POLARIS0824/Cuesor/internal/settings"
	"github.com/POLARIS0824/Cuesor/internal/winapi"
)

//go:embed tray.png
var trayPNG []byte

// App owns the MyGo window, tray icon and in-process controller.
type App struct {
	dir      string
	locale   i18n.Locale
	elevated bool
	model    *ViewModel

	win  *mygo.Window
	tray *mygo.Tray
	// showPending remembers a second-instance activation that arrived before
	// the window existed.
	showPending bool

	controllerStop windows.Handle
	controllerDone chan struct{}
	stopping       atomic.Bool
	startupErr     error

	// Injected registry writers; tests replace them to avoid touching HKCU.
	writeAutoStart  func(enabled bool, executable string) error
	writeRunAsAdmin func(enabled bool, executable string) error
}

// NewApp builds the shell state for directory and options.
func NewApp(directory string, options settings.Settings) *App {
	elevated, _ := winapi.ProcessElevated(uint32(os.Getpid()))
	a := &App{
		dir:             directory,
		locale:          i18n.Current(),
		elevated:        elevated,
		writeAutoStart:  winapi.SetAutoStart,
		writeRunAsAdmin: winapi.SetRunAsAdmin,
	}
	a.model = NewViewModel(
		a.locale,
		options,
		elevated,
		a.commit,
		a.requestElevation,
		a.quit,
		a.applyTheme,
	)
	return a
}

// StartupError reports an error that occurred while creating the tray or
// window.
func (a *App) StartupError() error { return a.startupErr }

// commit applies registry side effects and saves settings.json, rolling back a
// registry change if saving fails, as the Rust desktop did.
func (a *App) commit(next settings.Settings) error {
	if err := next.Validate(); err != nil {
		return err
	}
	old := a.model.Options()
	autoStartChanged := next.AutoStart != old.AutoStart
	adminChanged := next.RunAsAdmin != old.RunAsAdmin
	if !autoStartChanged && !adminChanged {
		return next.Save(a.dir)
	}
	executable, err := os.Executable()
	if err != nil {
		return err
	}
	if autoStartChanged {
		if err := a.writeAutoStart(next.AutoStart, executable); err != nil {
			return err
		}
	}
	if adminChanged {
		if err := a.writeRunAsAdmin(next.RunAsAdmin, executable); err != nil {
			if autoStartChanged {
				_ = a.writeAutoStart(old.AutoStart, executable)
			}
			return err
		}
	}
	if err := next.Save(a.dir); err != nil {
		if autoStartChanged {
			_ = a.writeAutoStart(old.AutoStart, executable)
		}
		if adminChanged {
			_ = a.writeRunAsAdmin(old.RunAsAdmin, executable)
		}
		return err
	}
	return nil
}

func (a *App) applyTheme(appearance settings.Appearance) {
	switch appearance {
	case settings.AppearanceLight:
		mygo.Theme.SetSource(mygo.ThemeLight)
	case settings.AppearanceDark:
		mygo.Theme.SetSource(mygo.ThemeDark)
	default:
		mygo.Theme.SetSource(mygo.ThemeSystem)
	}
}

func (a *App) requestElevation() {
	go func() {
		err := winapi.RestartElevated()
		if a.win != nil {
			a.win.Update(func() { a.model.ElevationFinished(err) })
		}
	}()
}

func (a *App) quit() {
	mygo.App.Quit()
}

// ShowWindow shows and focuses the settings window, creating nothing if it
// does not exist yet.
func (a *App) ShowWindow() {
	if a.win == nil {
		a.showPending = true
		return
	}
	if a.win.IsMinimized() {
		a.win.Restore()
	}
	a.win.Show()
	a.win.Focus()
}

func (a *App) ready() error {
	mygo.App.SetMenu(nil)
	a.applyTheme(a.model.Options().Appearance)

	tray, err := mygo.NewTray(mygo.TrayOptions{
		ID:      "cuesor",
		Icon:    trayPNG,
		ToolTip: i18n.TrayTooltip(a.locale),
	})
	if err != nil {
		return fmt.Errorf("%s: %w", i18n.TrayErrorIcon(a.locale), err)
	}
	a.tray = tray
	tray.OnClick(a.onTrayClick)
	tray.OnRightClick(a.onTrayRightClick)

	size := settings.LoadWindowSize(a.dir)
	hidden := a.backgroundLaunched() && !a.showPending
	a.showPending = false
	win := mygo.NewWindow(mygo.WindowOptions{
		Title:     i18n.WindowTitle(a.locale),
		Width:     int(size.Width),
		Height:    int(size.Height),
		MinWidth:  int(settings.MinWindowSize.Width),
		MinHeight: int(settings.MinWindowSize.Height),
		Hidden:    hidden,
		StateKey:  "settings",
		Content:   ui.View(a.model.Render),
	})
	a.win = win
	win.OnClose(func(e *mygo.CloseEvent) {
		if !e.Quitting {
			e.PreventDefault()
			win.Hide()
		}
	})
	mygo.App.OnWillQuit(func(*mygo.QuitEvent) {
		if a.tray != nil {
			a.tray.Destroy()
		}
	})
	a.startController()
	return nil
}

func (a *App) backgroundLaunched() bool {
	for _, arg := range os.Args[1:] {
		if arg == "--background" {
			return true
		}
	}
	return false
}

func (a *App) onTrayClick() {
	a.ShowWindow()
}

func (a *App) onTrayRightClick() {
	if a.tray == nil {
		return
	}
	actionLabel := i18n.TrayMenuPause(a.locale)
	if !a.model.Options().Enabled {
		actionLabel = i18n.TrayMenuResume(a.locale)
	}
	menu := mygo.NewMenu([]*mygo.MenuItem{
		{Label: i18n.TrayMenuOpenSettings(a.locale), Click: func(*mygo.MenuItem, *mygo.Window) {
			a.ShowWindow()
		}},
		{Label: actionLabel, Click: func(*mygo.MenuItem, *mygo.Window) {
			a.model.ToggleEnabled()
		}},
		mygo.Separator(),
		{Label: i18n.TrayMenuExit(a.locale), Click: func(*mygo.MenuItem, *mygo.Window) {
			mygo.App.Quit()
		}},
	})
	a.tray.SetMenu(menu)
	defer a.tray.SetMenu(nil)
	a.tray.PopUpMenu()
}

func (a *App) startController() {
	self, err := winapi.OpenShellProcess(uint32(os.Getpid()))
	if err != nil {
		a.model.MarkControllerStopped()
		return
	}
	created, err := winapi.CreatedAt(self)
	if err != nil {
		_ = windows.CloseHandle(self)
		a.model.MarkControllerStopped()
		return
	}
	var stop windows.Handle
	stopNonce, nonceErr := engine.GenerateStopNonce()
	sa, saErr := winapi.KernelObjectSecurityAttributes()
	if identity, identityErr := winapi.Identity(); identityErr == nil && nonceErr == nil && saErr == nil {
		if h, eventErr := winapi.CreateExclusiveEvent(sa, 1, 0, engine.StopEventName(identity, stopNonce)); eventErr == nil {
			stop = h
		} else if fresh, freshErr := engine.GenerateStopNonce(); freshErr == nil {
			// Avoid passing a collided/squatted stop nonce to workers when
			// falling back to an unnamed event.
			stopNonce = fresh
		}
	}
	if stop == 0 {
		stop, err = winapi.CreateExclusiveEvent(sa, 1, 0, "")
		if err != nil {
			_ = windows.CloseHandle(self)
			a.model.MarkControllerStopped()
			return
		}
	}
	a.controllerStop = stop
	a.controllerDone = make(chan struct{})
	go func() {
		defer close(a.controllerDone)
		err := engine.RunController(engine.ControllerOptions{
			ControllerPID:    uint32(os.Getpid()),
			Created:          created,
			Directory:        a.dir,
			ControllerHandle: self,
			StopEvent:        stop,
			StopNonce:        stopNonce,
			OnStatus: func(status engine.RuntimeStatus) {
				if a.win != nil {
					a.win.Update(func() { a.model.UpdateRuntime(status) })
				}
			},
		})
		_ = windows.CloseHandle(self)
		if err != nil && !a.stopping.Load() && a.win != nil {
			a.win.Update(func() { a.model.MarkControllerStopped() })
		}
	}()
}

// Ready is the MyGo WhenReady callback.
func (a *App) Ready() {
	if err := a.ready(); err != nil {
		a.startupErr = err
		mygo.App.Quit()
	}
}

// Shutdown signals the controller and waits for it to restore cursor colors.
func (a *App) Shutdown() {
	a.stopping.Store(true)
	if a.controllerStop != 0 {
		_ = windows.SetEvent(a.controllerStop)
	}
	if a.controllerDone != nil {
		select {
		case <-a.controllerDone:
		case <-time.After(10 * time.Second):
		}
	}
	if a.controllerStop != 0 {
		_ = windows.CloseHandle(a.controllerStop)
		a.controllerStop = 0
	}
}
