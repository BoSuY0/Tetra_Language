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
const clangVersion = "clang version 23.1.4"
const presentScene = "__tetra_surface_host_v2_present_scene"

var exports = []string{
	"__tetra_surface_host_v2_abi_version",
	"__tetra_surface_host_v2_window_create",
	"__tetra_surface_host_v2_window_destroy",
	"__tetra_surface_host_v2_wait_events",
	"__tetra_surface_host_v2_acquire_frame",
	"__tetra_surface_host_v2_frame_mapping",
	"__tetra_surface_host_v2_cancel_frame",
	"__tetra_surface_host_v2_present_damage",
	presentScene,
	"__tetra_surface_host_v2_release_swapchain",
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
	if first := strings.SplitN(strings.TrimSpace(string(version)), "\n", 2)[0]; first != clangVersion {
		fail(fmt.Errorf("clang version = %q, want %s", first, clangVersion))
	}
	dir, err := os.MkdirTemp("", "tetra-surface-host-v2-")
	fail(err)
	defer os.RemoveAll(dir)
	source := read(sourcePath)
	raw := compile(dir, false, sourcePath)
	fail(objectembed.Write(outputPath, packagePath+"objects/surface_host_v2_linux_x64.o", raw,
		objectembed.Sum("compilerOwnedSurfaceHostV2SourceSHA256", source),
		objectembed.Sum("compilerOwnedSurfaceHostV2ObjectSHA256", raw),
	))

	const native = packagePath + "native/"
	managed := compile(dir, true, sourcePath, native+"surface_wayland_transport.c",
		native+"canvas_present.c")
	fail(objectembed.Write("surface_wayland_pins_generated.go",
		packagePath+"objects/surface_host_wayland_linux_x64.o", managed,
		objectembed.Sum("compilerOwnedSurfaceWaylandObjectSHA256", managed),
		objectembed.Sum("compilerOwnedSurfaceWaylandTransportSHA256",
			read(native+"surface_wayland_transport.c")),
		objectembed.Sum("compilerOwnedSurfaceWaylandTransportHeaderSHA256",
			read(native+"surface_wayland_transport.h")),
		objectembed.Sum("compilerOwnedSurfaceWaylandProtocolSHA256",
			read(native+"surface_wayland_protocols.inc")),
		objectembed.Sum("compilerOwnedSurfaceWaylandCanvasSHA256", read(native+"canvas_present.c")),
		objectembed.Sum("compilerOwnedSurfaceWaylandCanvasHeaderSHA256",
			read(native+"surface_vulkan_wayland.h")),
	))
}

func compile(dir string, managed bool, sources ...string) []byte {
	args := []string{
		"-std=c11", "-Oz", "-ffreestanding",
		"-fno-builtin", "-fno-stack-protector", "-fno-asynchronous-unwind-tables",
		"-fno-unwind-tables", "-fno-ident", "-fvisibility=hidden",
	}
	if managed {
		args = append(args, "-DTETRA_SURFACE_MANAGED_WAYLAND", "-fno-jump-tables")
	}
	compiled := make([]string, 0, len(sources))
	for i, source := range sources {
		output := filepath.Join(dir, fmt.Sprintf("host-%t-%d.o", managed, i))
		run("clang", append(args, "-c", source, "-o", output)...)
		compiled = append(compiled, output)
	}
	objectPath := filepath.Join(dir, fmt.Sprintf("host-%t.o", managed))
	linkArgs := []string{
		"-r", "-T", packagePath + "native/surface_v2_text_linux_x64.ld", "--gc-sections",
	}
	for _, name := range exports {
		linkArgs = append(linkArgs, "--undefined="+name)
	}
	linkArgs = append(linkArgs, compiled...)
	run("ld", append(linkArgs, "-o", objectPath)...)
	if managed {
		// Only the checked host ABI is public. The transport helpers are internal.
		keep := make([]string, 0, len(exports)+1)
		for _, name := range exports {
			keep = append(keep, "--keep-global-symbol="+name)
		}
		run("objcopy", append(keep, objectPath)...)
	}
	return read(objectPath)
}

func read(path string) []byte {
	raw, err := os.ReadFile(path)
	fail(err)
	return raw
}

func run(name string, args ...string) {
	command := exec.Command(name, args...)
	command.Env = append(os.Environ(), "LC_ALL=C", "SOURCE_DATE_EPOCH=0")
	if output, err := command.CombinedOutput(); err != nil {
		fail(fmt.Errorf("%s: %w\n%s", name, err, output))
	}
}

func fail(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
