//go:build windows

package winapi

import (
	"errors"
	"os"
	"testing"

	"golang.org/x/sys/windows/registry"
)

func TestRegistryEntriesRoundTripAndRestore(t *testing.T) {
	if os.Getenv("CUESOR_REGISTRY_TEST") == "" {
		t.Skip("set CUESOR_REGISTRY_TEST=1 to exercise the real HKCU Run and Layers entries")
	}
	run, _, err := registry.CreateKey(registry.CURRENT_USER, runKey, registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		t.Fatal(err)
	}
	original, _, originalErr := run.GetStringValue("Cuesor")
	hadOriginal := originalErr == nil
	t.Cleanup(func() {
		if hadOriginal {
			_ = run.SetStringValue("Cuesor", original)
		} else {
			_ = run.DeleteValue("Cuesor")
		}
		_ = run.Close()
	})

	executable := `C:\Temp\Cuesor Test 路径\Cuesor.exe`
	if err := SetAutoStart(true, executable); err != nil {
		t.Fatal(err)
	}
	got, _, err := run.GetStringValue("Cuesor")
	if err != nil {
		t.Fatal(err)
	}
	want := `"` + executable + `" --background`
	if got != want {
		t.Errorf("Run value = %q, want %q", got, want)
	}
	if err := SetAutoStart(false, executable); err != nil {
		t.Fatal(err)
	}
	if _, _, err := run.GetStringValue("Cuesor"); !errors.Is(err, registry.ErrNotExist) {
		t.Errorf("Run value still present after disable: %v", err)
	}

	layerPath := `C:\Temp\Cuesor Registry Test 路径\Cuesor.exe`
	t.Cleanup(func() { _ = SetRunAsAdmin(false, layerPath) })
	if err := SetRunAsAdmin(true, layerPath); err != nil {
		t.Fatal(err)
	}
	layers, err := registry.OpenKey(registry.CURRENT_USER, layersKey, registry.QUERY_VALUE)
	if err != nil {
		t.Fatal(err)
	}
	flag, _, err := layers.GetStringValue(layerPath)
	_ = layers.Close()
	if err != nil || flag != "~ RUNASADMIN" {
		t.Errorf("Layers value = %q, %v; want ~ RUNASADMIN", flag, err)
	}
	if err := SetRunAsAdmin(false, layerPath); err != nil {
		t.Fatal(err)
	}
	layers, err = registry.OpenKey(registry.CURRENT_USER, layersKey, registry.QUERY_VALUE)
	if err == nil {
		_, _, err = layers.GetStringValue(layerPath)
		_ = layers.Close()
	}
	if !errors.Is(err, registry.ErrNotExist) {
		t.Errorf("Layers value still present after disable: %v", err)
	}
}
