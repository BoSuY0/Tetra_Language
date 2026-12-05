package compiler

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestReleaseOptimizeCompilesOutDisabledSurfaceInspectorCallGraph(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	entry := filepath.Join(dir, "app", "main.tetra")
	source := `
module app.main

import dev.inspector as inspector

func build_frame() -> Int:
    var result: Int = 42
    if core.surface_inspector_enabled():
        result = inspector.marker()
    return result

@export("surface_web_step")
func surface_web_step() -> Int:
    return build_frame()

func main() -> Int:
    return build_frame()
`
	inspectorSource := `
module dev.inspector

pub func marker() -> Int:
    var total: Int = 0
    for byte in "TETRA_SURFACE_INSPECTOR_DEVTOOL":
        total = total + byte
    if total == 0:
        return 0
    return 41
`
	if err := os.MkdirAll(filepath.Dir(entry), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(entry, []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	inspectorPath := filepath.Join(dir, "dev", "inspector.tetra")
	if err := os.MkdirAll(filepath.Dir(inspectorPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(inspectorPath, []byte(inspectorSource), 0o644); err != nil {
		t.Fatal(err)
	}
	devPath := filepath.Join(dir, "dev-bin")
	if _, err := BuildFileWithStatsOpt(entry, devPath, "linux-x64", BuildOptions{Jobs: 1}); err != nil {
		t.Fatalf("dev build: %v", err)
	}
	if stdout, exitCode := runBinary(t, devPath); stdout != "" || exitCode != 41 {
		t.Fatalf("dev Inspector feature: stdout=%q exit=%d", stdout, exitCode)
	}
	devBytes, err := os.ReadFile(devPath)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(devBytes, []byte("TETRA_SURFACE_INSPECTOR_DEVTOOL")) {
		t.Fatal("dev build unexpectedly stripped Inspector marker")
	}

	releasePath := filepath.Join(dir, "release")
	if _, err := BuildFileWithStatsOpt(entry, releasePath, "linux-x64", BuildOptions{Jobs: 1, ReleaseOptimize: true}); err != nil {
		t.Fatalf("release build: %v", err)
	}
	if stdout, exitCode := runBinary(t, releasePath); stdout != "" || exitCode != 42 {
		t.Fatalf("release Inspector feature: stdout=%q exit=%d", stdout, exitCode)
	}
	releaseBytes, err := os.ReadFile(releasePath)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(releaseBytes, []byte("TETRA_SURFACE_INSPECTOR_DEVTOOL")) {
		t.Fatal("release build retained disabled Inspector marker")
	}
}
