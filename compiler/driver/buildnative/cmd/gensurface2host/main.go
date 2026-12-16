package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"tetra_language/compiler/driver/buildnative/internal/objectembed"
)

const packagePath = "../../../packages/tetra-surface/"
const sourcePath = packagePath + "native/surface_host_v2_linux_x64.c"
const outputPath = "surface_host_pins_generated.go"
const clangVersion = "clang version 23.1.4"
const presentScene = "__tetra_surface_host_v2_present_scene"
const linuxDispatch = "tetra_surface_linux"

var graphSources = []string{
	"surface_linux_device.c", "surface_linux_graph.c", "surface_linux_window.c",
	"surface_linux_wayland.c", "surface_linux_x11.c", "surface_linux_atlas.c",
	"surface_linux_dispatch.c", "surface_linux_batch.c", "surface_linux_vulkan.c",
}

var graphHeaders = []string{
	"surface_linux.h", "surface_linux_device.h", "surface_linux_graph.h",
	"surface_linux_window.h", "surface_linux_wayland_wire.h", "surface_linux_vulkan.h",
}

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
	sources := []string{sourcePath, native + "surface_wayland_transport.c",
		native + "canvas_present.c"}
	for _, name := range graphSources {
		sources = append(sources, native+name)
	}
	managed := compile(dir, true, sources...)
	pins := []objectembed.Pin{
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
	}
	for _, name := range append(graphSources, graphHeaders...) {
		pin := "compilerOwned"
		for _, part := range strings.FieldsFunc(name, func(r rune) bool {
			return r == '_' || r == '.'
		}) {
			pin += strings.ToUpper(part[:1]) + part[1:]
		}
		pins = append(pins, objectembed.Sum(pin, read(native+name)))
	}
	fail(objectembed.Write("surface_wayland_pins_generated.go",
		packagePath+"objects/surface_host_wayland_linux_x64.o", managed, pins...))
}

func compile(dir string, managed bool, sources ...string) []byte {
	args := []string{
		"-std=c11", "-Oz", "-ffreestanding",
		"-fno-builtin", "-fno-stack-protector", "-fno-asynchronous-unwind-tables",
		"-fno-unwind-tables", "-fno-ident", "-fvisibility=hidden",
	}
	if managed {
		args = append(args, "-DTETRA_SURFACE_MANAGED_WAYLAND", "-fno-jump-tables")
		config := exec.Command("pkg-config", "--cflags", "vulkan", "wayland-client", "wayland-cursor",
			"x11", "x11-xcb", "xcb", "xi", "xrandr", "xcursor", "xkbcommon", "xkbcommon-x11",
			"harfbuzz", "freetype2")
		flags, err := config.Output()
		fail(err)
		args = append(args, strings.Fields(string(flags))...)
	}
	public := exports
	if managed {
		public = append(append([]string(nil), exports...), linuxDispatch)
	}
	compiled := make([]string, 0, len(sources))
	for i, source := range sources {
		output := filepath.Join(dir, fmt.Sprintf("host-%t-%d.o", managed, i))
		flags := args
		if strings.HasSuffix(source, "surface_linux_batch.c") {
			// The distance calculation only takes square roots of sums of squares.
			flags = append(flags, "-fno-math-errno")
		}
		run("clang", append(flags, "-c", source, "-o", output)...)
		compiled = append(compiled, output)
	}
	objectPath := filepath.Join(dir, fmt.Sprintf("host-%t.o", managed))
	linkArgs := []string{
		"-r", "-T", packagePath + "native/surface_v2_text_linux_x64.ld", "--gc-sections",
	}
	for _, name := range public {
		linkArgs = append(linkArgs, "--undefined="+name)
	}
	linkArgs = append(linkArgs, compiled...)
	run("ld", append(linkArgs, "-o", objectPath)...)
	if managed {
		// Keep the legacy host ABI and one programmable host entry.
		keep := make([]string, 0, len(public)+1)
		for _, name := range public {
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
