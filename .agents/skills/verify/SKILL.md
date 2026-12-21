---
name: verify
description: Drive Cuesor's MyGo native-UI settings window on Windows with UI Automation, inspect saved state, and verify Windows Terminal cursor indication. Use after changing the Go engine, settings view, tray, or connection behavior.
---

# Verify Cuesor

Cuesor is one Go executable built with MyGo `v1.0.0-beta.14`: the settings window, tray, background controller and hidden `_auto-worker` processes all run from `Cuesor.exe`. The native UI exposes Windows UI Automation controls (switches use `TogglePattern`, segmented/radio choices and palette buttons use `SelectionItemPattern`, action buttons use `InvokePattern`).

## Build and prepare an isolated run

Use an interactive Windows desktop with PowerShell 7, Go 1.27+ and a running Windows Terminal. From the repository root:

```powershell
go test ./...
go tool mygo build -skip-installer
go tool mygo dev
pwsh -NoProfile -File tools/verify.ps1 -Action Launch -RunId <new-id>
```

Choose a new RunId for each run. Exit any daily Cuesor instance first; the driver refuses to run while another `Cuesor.exe` exists (App SingleInstance lock and terminal worker attachment are per user). `Launch` defaults to `artifacts/bin/release/windows-amd64/Cuesor.exe`; pass `-Executable` to test the portable package or a `go build` debug binary.

The driver starts the app with a private `CUESOR_DATA_DIR` using `CreateProcessW(..., bInheritHandles=false, ...)` so the GUI does not keep a caller's stdout pipe open. Do not replace it with plain `Start-Process -Redirect...` in automated environments: Windows handle inheritance can hang a piped caller until the app exits.

## Check and drive

```powershell
pwsh -NoProfile -File tools/verify.ps1 -Action Doctor -RunId <id>
pwsh -NoProfile -File tools/verify.ps1 -Action Drive -RunId <id> -Feature Appearance
pwsh -NoProfile -File tools/verify.ps1 -Action Snapshot -RunId <id>
pwsh -NoProfile -File tools/verify.ps1 -Action Cleanup -RunId <id>
```

Features for `-Feature`:

- `Appearance` — selects 浅色/深色/系统/深色 through the segmented radio buttons, checks `settings.json`, screenshots each theme, then restarts via `Cuesor.exe --quit` and checks persistence.
- `Colors` — selects all six color schemes, edits both Chinese and English colors through the in-app color picker's `Hex` edit field, verifies independent persistence in `settings.json`, checks closing the picker without edits, restarts, verifies all pairs and selection, then resets the active scheme and checks the reset button becomes disabled.
- `Pause` — toggles the indicator switch and restores it.
- `Tray` — sends `WM_CLOSE` to close-to-hide, verifies the controller/workers remain, launches a second `Cuesor.exe` and verifies the original window returns.
- `Window` — checks minimum size clamping, resizes to 920 × 640 DIP, quits, checks `window-state.json`, restarts and verifies the restored outer bounds within 2 physical pixels.
- `Background` — launches with `--background`, checks the window stays hidden while the controller runs, then launches a second instance to show it.

`Doctor` verifies the executable hash, visible window, accessible controls, six schemes, `runtime.json` ownership (`controller_pid` equals the GUI PID), that every `worker_pids` entry is a live child of the GUI at the same executable path, and that worker/session counts match.

## Inspect evidence and clean up

Read `artifacts/verify/<RunId>/evidence/actions.jsonl`, `verdict.json`, `cleanup.json`, PNG screenshots, `*.uia.json`, and saved JSON snapshots. A successful verdict never proves physical cursor colors: observe a real Windows Terminal session. The worker writes OSC 12 to `CONOUT$`; runtime attachment plus a ready worker is necessary but not sufficient proof of rendered colors.

Always finish with `Cleanup`, including after a failure. It requests a graceful `Cuesor.exe --quit`, falls back only to recorded owned PIDs, archives `final-data/`, removes only the run's `data/` directory and preserves evidence. Normal exit requires an empty `forced_pids` list.

## Manual routes

These routes need human observation and are not covered by the automated driver:

- Real cursor colors in Windows Terminal (toggle Microsoft Pinyin/English with Shift or the input indicator and watch the cursor block), other IMEs, WSL/SSH/TUI.
- UAC and non-admin/elevated terminal handling. `tools/check-terminal-access.ps1` compares `runtime.json` against running Windows Terminal processes; it requires a non-elevated shell to exercise the blocked-admin path. `CUESOR_REGISTRY_TEST=1 go test ./internal/winapi -run TestRegistryEntriesRoundTripAndRestore` verifies the HKCU Run and `AppCompatFlags\Layers` entries and restores the original Run value.
- Explorer's tray double-click and right-click menu gestures, and actual logoff/login for startup.
- `tools/check-settings-storage.ps1` verifies atomic JSON replacement in the real `%LOCALAPPDATA%\Cuesor` directory without touching a running instance.
