// Package selfhostrt owns the compiler's Tetra runtime sources.
package selfhostrt

import (
	"bytes"
	"embed"
	"fmt"
)

//go:embed privacy_token_linux_x64.tetra
var privacyTokenLinuxX64 []byte

//go:embed surface_v2_linux_x64.tetra
var surfaceV2LinuxX64 []byte

func PrivacyTokenLinuxX64() []byte { return bytes.Clone(privacyTokenLinuxX64) }

func SurfaceV2LinuxX64() []byte { return bytes.Clone(surfaceV2LinuxX64) }

//go:embed actor_scheduler.tetra actor_scheduler_linux_x64.tetra actor_scheduler_macos_x64.tetra
//go:embed actor_monitor_linux_x64.tetra actor_compact_futures.tetra
//go:embed actors_sysv.tetra actors_i386.tetra actors_win64.tetra time_ilp32.tetra
//go:embed fault_linux_x64.tetra
var sources embed.FS

func Scheduler(target string) ([]byte, string, error) {
	var platform string
	switch target {
	case "linux-x64":
		platform = "actor_scheduler_linux_x64.tetra"
	case "macos-x64":
		platform = "actor_scheduler_macos_x64.tetra"
	default:
		return nil, "", fmt.Errorf("native scheduler unavailable for %s", target)
	}
	shared, _, err := read("actor_scheduler.tetra")
	if err != nil {
		return nil, "", err
	}
	adapter, filename, err := read(platform)
	if err != nil {
		return nil, "", err
	}
	compact, _, err := read("actor_compact_futures.tetra")
	if err != nil {
		return nil, "", err
	}
	compactDeclarations, compactCode, hasCompactCode := bytes.Cut(
		compact, []byte("// Compact future functions\n"),
	)
	declarations, functions, ok := bytes.Cut(adapter, []byte("// Platform functions\n"))
	module, body, hasModule := bytes.Cut(shared, []byte("\n"))
	if !ok || !hasModule || !hasCompactCode {
		return nil, "", fmt.Errorf("invalid embedded actor scheduler source for %s", target)
	}
	parts := [][]byte{module, declarations, compactDeclarations}
	var monitorFunctions []byte
	if target == "linux-x64" {
		monitor, _, err := read("actor_monitor_linux_x64.tetra")
		if err != nil {
			return nil, "", err
		}
		monitorDeclarations, monitorCode, found := bytes.Cut(monitor, []byte("// Monitor functions\n"))
		if !found {
			return nil, "", fmt.Errorf("invalid embedded actor monitor source")
		}
		parts = append(parts, monitorDeclarations)
		monitorFunctions = monitorCode
	}
	parts = append(parts, body, functions, monitorFunctions, compactCode)
	return bytes.Join(parts, []byte("\n")), filename, nil
}

func CompatibilityActors(target string) ([]byte, string, error) {
	switch target {
	case "linux-x32", "macos-x64":
		return read("actors_sysv.tetra")
	case "linux-x86":
		return read("actors_i386.tetra")
	case "windows-x64":
		return read("actors_win64.tetra")
	default:
		return nil, "", fmt.Errorf("compatibility actors unavailable for %s", target)
	}
}

func CompatibilityTime(target string) ([]byte, string, error) {
	if target != "linux-x86" {
		return nil, "", fmt.Errorf("compatibility clock unavailable for %s", target)
	}
	return read("time_ilp32.tetra")
}

func FaultReporter() ([]byte, string, error) {
	return read("fault_linux_x64.tetra")
}

func read(name string) ([]byte, string, error) {
	data, err := sources.ReadFile(name)
	return data, "<embedded runtime " + name + ">", err
}
