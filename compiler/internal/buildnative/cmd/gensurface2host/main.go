package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"tetra_language/compiler/internal/buildnative/internal/objectembed"
)

const packagePath = "../../../packages/tetra-surface/"
const sourcePath = packagePath + "native/surface_host_v2_linux_x64.c"
const outputPath = "surface_host_pins_generated.go"

var exports = []string{
	"__tetra_surface_host_v2_abi_version",
	"__tetra_surface_host_v2_window_create",
	"__tetra_surface_host_v2_window_destroy",
	"__tetra_surface_host_v2_wait_events",
	"__tetra_surface_host_v2_acquire_frame",
	"__tetra_surface_host_v2_frame_mapping",
	"__tetra_surface_host_v2_cancel_frame",
	"__tetra_surface_host_v2_present_damage",
	"__tetra_surface_host_v2_resource_upload",
	"__tetra_surface_host_v2_resource_release",
	"__tetra_surface_host_v2_set_cursor",
	"__tetra_surface_host_v2_clipboard",
	"__tetra_surface_host_v2_settings",
	"__tetra_surface_host_v2_ime",
	"__tetra_surface_host_v2_accessibility",
	"__tetra_surface_host_v2_metrics",
}

func main() {
	version, err := exec.Command("clang", "--version").CombinedOutput()
	fail(err)
	if first := strings.SplitN(strings.TrimSpace(string(version)), "\n", 2)[0]; first != "clang version 22.1.5" {
		fail(fmt.Errorf("clang version = %q, want clang version 22.1.5", first))
	}
	dir, err := os.MkdirTemp("", "tetra-surface-host-v2-")
	fail(err)
	defer os.RemoveAll(dir)
	compiledPath := filepath.Join(dir, "surface-host-v2-compiled.o")
	objectPath := filepath.Join(dir, "surface-host-v2.o")
	args := []string{
		"-std=c11", "-Oz", "-ffreestanding",
		"-fno-builtin", "-fno-stack-protector", "-fno-asynchronous-unwind-tables",
		"-fno-unwind-tables", "-fno-ident", "-fvisibility=hidden",
		"-c", sourcePath, "-o", compiledPath,
	}
	command := exec.Command("clang", args...)
	command.Env = append(os.Environ(), "LC_ALL=C", "SOURCE_DATE_EPOCH=0")
	output, err := command.CombinedOutput()
	if err != nil {
		fail(fmt.Errorf("compile Host v2 object: %w\n%s", err, output))
	}
	linkArgs := []string{
		"-r", "-T", packagePath + "native/surface_v2_text_linux_x64.ld", "--gc-sections",
	}
	for _, name := range exports {
		linkArgs = append(linkArgs, "--undefined="+name)
	}
	linkArgs = append(linkArgs, compiledPath, "-o", objectPath)
	link := exec.Command("ld", linkArgs...)
	link.Env = append(os.Environ(), "LC_ALL=C", "SOURCE_DATE_EPOCH=0")
	linkOutput, err := link.CombinedOutput()
	if err != nil {
		fail(fmt.Errorf("partial-link Host v2 object: %w\n%s", err, linkOutput))
	}
	object, err := os.ReadFile(objectPath)
	fail(err)
	source, err := os.ReadFile(sourcePath)
	fail(err)
	fail(objectembed.Write(outputPath, packagePath+"objects/surface_host_v2_linux_x64.o", object,
		objectembed.Sum("compilerOwnedSurfaceHostV2SourceSHA256", source),
		objectembed.Sum("compilerOwnedSurfaceHostV2ObjectSHA256", object),
	))
}

func fail(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
