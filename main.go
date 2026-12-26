package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"

	"github.com/egoist/mygo"

	"github.com/POLARIS0824/Cuesor/internal/desktop"
	"github.com/POLARIS0824/Cuesor/internal/engine"
	"github.com/POLARIS0824/Cuesor/internal/settings"
	"github.com/POLARIS0824/Cuesor/internal/winapi"
)

const appVersion = "0.3.0"

func main() {
	args := os.Args[1:]
	if handled, code := runInternal(args); handled {
		os.Exit(code)
	}
	if index := slices.Index(args, "--wait-for"); index >= 0 && index+1 < len(args) {
		if pid, err := strconv.ParseUint(args[index+1], 10, 32); err == nil {
			winapi.WaitForProcess(uint32(pid), 5000)
		}
	}
	mygo.App.SetName("Cuesor")
	mygo.App.SetVersion(appVersion)
	if hasArg(args, "--quit") {
		// Ask the running instance to quit through the single-instance
		// channel. With no instance running there is nothing to stop.
		if !mygo.App.RequestSingleInstanceLock() {
			return
		}
		return
	}
	if !mygo.App.RequestSingleInstanceLock() {
		return
	}
	if err := run(args); err != nil {
		winapi.ShowError(err.Error())
		os.Exit(1)
	}
}

func run(args []string) error {
	directory, err := settings.DataDirectory()
	if err != nil {
		return err
	}
	options, err := settings.Load(directory)
	if err != nil {
		return err
	}
	// Normalize the file and finish legacy format conversion on startup, as
	// earlier releases did. Invalid files have already failed Load above.
	if err := options.Save(directory); err != nil {
		return err
	}
	elevated, _ := winapi.ProcessElevated(uint32(os.Getpid()))
	if options.RunAsAdmin && !elevated && !hasArg(args, "--no-elevate") && !hasArg(args, "--wait-for") {
		if err := winapi.RestartElevated(); err == nil {
			return nil
		}
	}
	mygo.App.SetPath(mygo.PathUserData, directory)
	app := desktop.NewApp(directory, options)
	mygo.App.OnWindowAllClosed(func() {})
	mygo.App.OnSecondInstance(func(forwarded []string, _ string) {
		if hasArg(forwarded, "--quit") {
			mygo.App.Quit()
			return
		}
		app.ShowWindow()
	})
	mygo.App.WhenReady(app.Ready)
	if err := mygo.App.Run(); err != nil {
		return err
	}
	app.Shutdown()
	if err := app.StartupError(); err != nil {
		return err
	}
	return nil
}

func hasArg(args []string, name string) bool {
	return slices.Contains(args, name)
}

func runInternal(args []string) (bool, int) {
	if len(args) == 0 {
		return false, 0
	}
	switch args[0] {
	case "--version":
		fmt.Printf("Cuesor %s\n", appVersion)
		return true, 0
	case "discover":
		if len(args) != 2 {
			fmt.Fprintln(os.Stderr, "discover requires exactly one JSON report path")
			return true, 1
		}
		sessions, err := engine.Discover()
		if err != nil {
			fmt.Fprintln(os.Stderr, "discover:", err)
			return true, 1
		}
		if err := settings.WriteJSON(args[1], sessions); err != nil {
			fmt.Fprintln(os.Stderr, "discover:", err)
			return true, 1
		}
		return true, 0
	case "diagnose":
		if len(args) != 2 {
			fmt.Fprintln(os.Stderr, "diagnose requires exactly one JSON report path")
			return true, 1
		}
		report, err := engine.DiscoverReport()
		if err != nil {
			fmt.Fprintln(os.Stderr, "diagnose:", err)
			return true, 1
		}
		if err := settings.WriteJSON(args[1], report); err != nil {
			fmt.Fprintln(os.Stderr, "diagnose:", err)
			return true, 1
		}
		return true, 0
	case "_auto-worker":
		return true, runWorkerCommand(args)
	default:
		return false, 0
	}
}

type workerErrorReport struct {
	ControllerPID uint32 `json:"controller_pid"`
	WorkerPID     uint32 `json:"worker_pid"`
	ShellPID      string `json:"shell_pid"`
	Error         string `json:"error"`
}

func parseWorkerArgs(args []string) (engine.WorkerArgs, error) {
	if len(args) != 8 {
		return engine.WorkerArgs{}, errors.New("invalid controller arguments")
	}
	controllerPID, err := strconv.ParseUint(args[1], 10, 32)
	if err != nil {
		return engine.WorkerArgs{}, fmt.Errorf("invalid controller arguments: %w", err)
	}
	created, err := strconv.ParseUint(args[2], 10, 64)
	if err != nil {
		return engine.WorkerArgs{}, fmt.Errorf("invalid controller arguments: %w", err)
	}
	directory := args[3]
	shellPID, err := strconv.ParseUint(args[4], 10, 32)
	if err != nil {
		return engine.WorkerArgs{}, fmt.Errorf("invalid controller arguments: %w", err)
	}
	shellCreated, err := strconv.ParseUint(args[5], 10, 64)
	if err != nil {
		return engine.WorkerArgs{}, fmt.Errorf("invalid controller arguments: %w", err)
	}
	console, err := strconv.ParseUint(args[6], 10, 64)
	if err != nil {
		return engine.WorkerArgs{}, fmt.Errorf("invalid controller arguments: %w", err)
	}
	stopNonce := args[7]
	if !engine.ValidStopNonce(stopNonce) {
		return engine.WorkerArgs{}, errors.New("invalid controller arguments: invalid stop nonce")
	}
	return engine.WorkerArgs{
		ControllerPID: uint32(controllerPID),
		Created:       created,
		Directory:     directory,
		ShellPID:      uint32(shellPID),
		ShellCreated:  shellCreated,
		Console:       uintptr(console),
		StopNonce:     stopNonce,
	}, nil
}

func runWorkerCommand(args []string) int {
	workerArgs, err := parseWorkerArgs(args)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	workerErr := engine.RunWorker(workerArgs)
	if workerErr == nil {
		return 0
	}
	if workerArgs.Directory == "" {
		return 1
	}
	report := workerErrorReport{
		ControllerPID: workerArgs.ControllerPID,
		WorkerPID:     uint32(os.Getpid()),
		ShellPID:      args[4],
		Error:         workerErr.Error(),
	}
	if err := settings.WriteJSON(filepath.Join(workerArgs.Directory, "last-worker-error.json"), report); err != nil {
		fmt.Fprintln(os.Stderr, errors.Join(workerErr, err))
	}
	return 1
}
