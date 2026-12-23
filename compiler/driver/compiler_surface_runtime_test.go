package driver

import (
	"bytes"
	"context"
	"crypto/sha256"
	debugelf "debug/elf"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"time"

	"tetra_language/compiler/codegen/backend/wasm32_web"
	"tetra_language/compiler/runtime/buildruntime"
	"tetra_language/compiler/runtime/runtimeabi"
)

const surfaceV2HandshakeProgram = `
module surface_v2_handshake

import lib.core.surface as surface

func main() -> Int
uses surface:
    return surface.runtime_abi_version() + surface.text_capabilities()
`

func TestSurfaceV2HandshakeBuildsAndRunsLinuxX64(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	dir := t.TempDir()
	installSurfaceV2TestModule(t, dir)
	src := filepath.Join(dir, "surface_v2_handshake.tetra")
	out := filepath.Join(dir, "surface-v2-handshake")
	if err := os.WriteFile(src, []byte(surfaceV2HandshakeProgram), 0o644); err != nil {
		t.Fatalf("write source: %v", err)
	}
	if _, err := BuildFileWithStatsOpt(
		src,
		out,
		"linux-x64",
		BuildOptions{Jobs: 1, TrustedRuntimeBundleID: "surface-v2-core"},
	); err != nil {
		t.Fatalf("build Surface v2 handshake: %v", err)
	}
	stdout, exitCode := runBinary(t, out)
	if stdout != "" || exitCode != 9 {
		t.Fatalf("Surface v2 handshake = stdout %q exit %d, want empty/9", stdout, exitCode)
	}
}

func TestSurfaceHostV2CompilerOwnedRuntimeBuildsAndRunsLinuxX64(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	dir := t.TempDir()
	src := filepath.Join(dir, "surface_host_v2_handshake.tetra")
	out := filepath.Join(dir, "surface-host-v2-handshake")
	program := `
module surface_host_v2_handshake

func main() -> Int
uses surface:
    return core.surface_host_v2_abi_version()
`
	if err := os.WriteFile(src, []byte(program), 0o644); err != nil {
		t.Fatalf("write Host v2 handshake: %v", err)
	}
	if _, err := BuildFileWithStatsOpt(src, out, "linux-x64", BuildOptions{Jobs: 1}); err != nil {
		t.Fatalf("build compiler-owned Host v2 handshake: %v", err)
	}
	stdout, exitCode := runBinary(t, out)
	if stdout != "" || exitCode != 2 {
		t.Fatalf("Host v2 handshake = stdout %q exit %d, want empty/2", stdout, exitCode)
	}
}

func TestSurfaceV2VulkanProbeIsPublicAndUsageScopedLinuxX64(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	dir := t.TempDir()
	src := filepath.Join(dir, "surface_vulkan_probe.tetra")
	out := filepath.Join(dir, "surface-vulkan-probe")
	program := `
module surface_vulkan_probe

func main() -> Int
uses alloc, mem, surface:
    let started: Int = core.surface_now_ms()
    var version: []i32 = core.make_i32(1)
    if core.surface_v2_vulkan_abi_version() != 1:
        return 10
    if core.surface_v2_vulkan_probe(version) != 0:
        return 11
    var device: []i32 = core.make_i32(4)
    if core.surface_v2_vulkan_device_create(device) != 0:
        return 12
    var duplicate: []i32 = core.make_i32(4)
    if core.surface_v2_vulkan_device_create(duplicate) != 6:
        return 13
    if core.surface_v2_vulkan_submit_empty(device) != 0:
        return 16
    if core.surface_v2_vulkan_shader_probe(device) != 0:
        return 18
    var readback: []i32 = core.make_i32(1)
    if core.surface_v2_vulkan_compute_probe(device, readback) != 0:
        return 20
    var fill_spec: []i32 = core.make_i32(7)
    fill_spec[0] = 4
    fill_spec[1] = 3
    fill_spec[2] = 1
    fill_spec[3] = 1
    fill_spec[4] = 2
    fill_spec[5] = 1
    fill_spec[6] = 2133852176
    var pixels: []i32 = core.make_i32(12)
    var pixel_index: Int = 0
    while pixel_index < 12:
        pixels[pixel_index] = 16909060
        pixel_index = pixel_index + 1
    var too_small: []i32 = core.make_i32(11)
    if core.surface_v2_vulkan_fill_bgra(device, fill_spec, too_small) != 2:
        return 26
    fill_spec[0] = 0
    if core.surface_v2_vulkan_fill_bgra(device, fill_spec, pixels) != 2:
        return 27
    fill_spec[0] = 4
    if core.surface_v2_vulkan_fill_bgra(device, fill_spec, pixels) != 0:
        return 22
    pixel_index = 0
    while pixel_index < 12:
        if pixel_index == 5 || pixel_index == 6:
            if pixels[pixel_index] != 2133852176:
                return 23
        else:
            if pixels[pixel_index] != 16909060:
                return 24
        pixel_index = pixel_index + 1
    if core.surface_v2_vulkan_device_destroy(device) != 0:
        return 14
    if core.surface_v2_vulkan_submit_empty(device) != 6:
        return 17
    if core.surface_v2_vulkan_shader_probe(device) != 6:
        return 19
    if core.surface_v2_vulkan_compute_probe(device, readback) != 6:
        return 21
    if core.surface_v2_vulkan_fill_bgra(device, fill_spec, pixels) != 6:
        return 25
    if core.surface_v2_vulkan_device_destroy(device) != 6:
        return 15
    if started < 0 || core.surface_now_ms() < started:
        return 27
    return 42
`
	if err := os.WriteFile(src, []byte(program), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := BuildFileWithStatsOpt(src, out, "linux-x64", BuildOptions{
		Jobs: 1, MemoryRuntimePolicy: MemoryRuntimeV2,
	}); err != nil {
		t.Fatalf("build public Vulkan probe with global Memory: %v", err)
	}
	_, exitCode := runBinary(t, out)
	if exitCode != 42 {
		t.Fatalf("public Vulkan probe exit = %d, want 42", exitCode)
	}
	binary, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(binary, []byte("libvulkan.so.1")) {
		t.Fatal("Vulkan probe executable does not bind pinned loader SONAME")
	}
	plainSrc := filepath.Join(dir, "plain.tetra")
	plainOut := filepath.Join(dir, "plain")
	if err := os.WriteFile(plainSrc, []byte("module plain\nfunc main() -> Int:\n    return 0\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := BuildFileWithStatsOpt(plainSrc, plainOut, "linux-x64", BuildOptions{Jobs: 1}); err != nil {
		t.Fatalf("build non-Vulkan app: %v", err)
	}
	plainBinary, err := os.ReadFile(plainOut)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(plainBinary, []byte("libvulkan.so.1")) {
		t.Fatal("non-Vulkan app eagerly links Vulkan loader")
	}
}

func TestSurfaceHostV2CompilerOwnedRuntimeResolvesFullLinuxX64ABI(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	dir := t.TempDir()
	src := filepath.Join(dir, "surface_host_v2_full_abi.tetra")
	out := filepath.Join(dir, "surface-host-v2-full-abi")
	program := `
module surface_host_v2_full_abi

func probe(handle: Int) -> Int
uses surface, alloc, mem:
    var spec: []i32 = core.make_i32(8)
    var result: []i32 = core.make_i32(16)
    var required: []i32 = core.make_i32(1)
    var bytes: []u8 = core.make_u8(64)
    var key: []u8 = core.make_u8(8)
    let a: Int = core.surface_host_v2_window_create(spec, result)
    let b: Int = core.surface_host_v2_wait_events(result, required, 0)
    let c: Int = core.surface_host_v2_acquire_frame(handle, 64, result)
    let d: Int = core.surface_host_v2_resource_upload(handle, spec, bytes, result)
    let e: Int = core.surface_host_v2_resource_release(handle, 1)
    let f: Int = core.surface_host_v2_present_damage(handle, bytes)
    let g: Int = core.surface_host_v2_set_cursor(handle, 0)
    let h: Int = core.surface_host_v2_clipboard(handle, 1, bytes, required)
    let i: Int = core.surface_host_v2_settings(handle, 2, key, bytes, required)
    let j: Int = core.surface_host_v2_ime(handle, 1, spec, bytes)
    let k: Int = core.surface_host_v2_accessibility(handle, 1, bytes)
    let l: Int = core.surface_host_v2_metrics(handle, 0, result)
    let m: Int = core.surface_host_v2_window_destroy(handle)
    return a + b + c + d + e + f + g + h + i + j + k + l + m

func main() -> Int
uses surface:
    return core.surface_host_v2_abi_version()
`
	if err := os.WriteFile(src, []byte(program), 0o644); err != nil {
		t.Fatalf("write full Host v2 ABI fixture: %v", err)
	}
	if _, err := BuildFileWithStatsOpt(src, out, "linux-x64", BuildOptions{Jobs: 1}); err != nil {
		t.Fatalf("build full compiler-owned Host v2 ABI: %v", err)
	}
	stdout, exitCode := runBinary(t, out)
	if stdout != "" || exitCode != 2 {
		t.Fatalf("full Host v2 ABI fixture = stdout %q exit %d, want empty/2", stdout, exitCode)
	}
}

func TestSurfaceV2HarfBuzzShapesAndFreeTypeRastersPinnedFontLinuxX64(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	font, err := os.ReadFile(
		filepath.Join("testdata", "surface2", "fonts", "NotoSansTest-Regular.ttf"),
	)
	if err != nil {
		t.Fatalf("read pinned test font: %v", err)
	}
	if got := surfaceV2TestSHA256(font); got != "70f6f780859bd7ccdb61fe01d6d1ffa9d3cc38f54758071c2ba339f96b328224" {
		t.Fatalf("pinned test font sha256 = %s", got)
	}
	dir := t.TempDir()
	installSurfaceV2TestModule(t, dir)
	src := filepath.Join(dir, "surface_v2_text.tetra")
	out := filepath.Join(dir, "surface-v2-text")
	if err := os.WriteFile(src, []byte(surfaceV2TextProgram(font)), 0o644); err != nil {
		t.Fatalf("write text integration source: %v", err)
	}
	if _, err := BuildFileWithStatsOpt(
		src,
		out,
		"linux-x64",
		BuildOptions{Jobs: 1, TrustedRuntimeBundleID: "surface-v2-core"},
	); err != nil {
		t.Fatalf("build Surface v2 native text integration: %v", err)
	}
	assertSurfaceV2StaticExecutable(t, out)
	stdout, exitCode := runBinary(t, out)
	if stdout != "" || exitCode != 42 {
		t.Fatalf("Surface v2 native text = stdout %q exit %d, want empty/42", stdout, exitCode)
	}
}

func TestSurfaceV2BuiltinBaseFontPackShapesUkrainianLinuxX64(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	dir := t.TempDir()
	installSurfaceV2TestModule(t, dir)
	src := filepath.Join(dir, "surface_v2_builtin_font.tetra")
	out := filepath.Join(dir, "surface-v2-builtin-font")
	if err := os.WriteFile(src, []byte(surfaceV2BuiltinFontPackProgram([]byte("Привіт"))), 0o644); err != nil {
		t.Fatalf("write builtin font integration source: %v", err)
	}
	if _, err := BuildFileWithStatsOpt(src, out, "linux-x64", BuildOptions{Jobs: 1, TrustedRuntimeBundleID: "surface-v2-core"}); err != nil {
		t.Fatalf("build Surface v2 builtin font integration: %v", err)
	}
	assertSurfaceV2StaticExecutable(t, out)
	stdout, exitCode := runBinary(t, out)
	if stdout != "" || exitCode != 42 {
		t.Fatalf("Surface v2 builtin font = stdout %q exit %d, want empty/42", stdout, exitCode)
	}
}

func TestSurfaceV2BuiltinEmojiFontPackShapesAndRastersZWJSequenceLinuxX64(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	dir := t.TempDir()
	installSurfaceV2TestModule(t, dir)
	src := filepath.Join(dir, "surface_v2_builtin_font.tetra")
	out := filepath.Join(dir, "surface-v2-builtin-emoji-font")
	if err := os.WriteFile(src, []byte(surfaceV2BuiltinFontPackProgramForPack(6, []byte("👩‍💻"))), 0o644); err != nil {
		t.Fatalf("write builtin emoji font integration source: %v", err)
	}
	if _, err := BuildFileWithStatsOpt(src, out, "linux-x64", BuildOptions{Jobs: 1, TrustedRuntimeBundleID: "surface-v2-core"}); err != nil {
		t.Fatalf("build Surface v2 builtin emoji integration: %v", err)
	}
	assertSurfaceV2StaticExecutable(t, out)
	stdout, exitCode := runBinary(t, out)
	if stdout != "" || exitCode != 42 {
		t.Fatalf(
			"Surface v2 builtin emoji font = stdout %q exit %d, want empty/42",
			stdout,
			exitCode,
		)
	}
}

func TestSurfaceV2PinnedFontShapesRastersAndCompositesThroughCPURendererLinuxX64(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	font, err := os.ReadFile(
		filepath.Join("testdata", "surface2", "fonts", "NotoSansTest-Regular.ttf"),
	)
	if err != nil {
		t.Fatalf("read pinned test font: %v", err)
	}
	dir := t.TempDir()
	installSurfaceV2TestModule(t, dir)
	installSurfaceV2RendererTestModules(t, dir)
	src := filepath.Join(dir, "surface_v2_text_render.tetra")
	out := filepath.Join(dir, "surface-v2-text-render")
	if err := os.WriteFile(src, []byte(surfaceV2TextRenderProgram(font)), 0o644); err != nil {
		t.Fatalf("write text renderer integration source: %v", err)
	}
	if _, err := BuildFileWithStatsOpt(src, out, "linux-x64", BuildOptions{
		Jobs: 1, TrustedRuntimeBundleID: "surface-v2-core", MemoryRuntimePolicy: MemoryRuntimeLegacy,
	}); err != nil {
		t.Fatalf("build Surface v2 text renderer integration: %v", err)
	}
	assertSurfaceV2StaticExecutable(t, out)
	stdout, exitCode := runBinary(t, out)
	if stdout != "" || exitCode != 42 {
		t.Fatalf("Surface v2 text renderer = stdout %q exit %d, want empty/42", stdout, exitCode)
	}
}

func TestSurfacePersistentKernelPresenterBuildsWithClosedRegistryAndRunsLinuxX64(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	registry := buildruntime.SurfaceProgramDispatchRegistryV1()
	for laneCount := 1; laneCount <= int(runtimeabi.MaximumSurfaceLanesV1); laneCount++ {
		laneCount := laneCount
		t.Run(fmt.Sprintf("lanes-%d", laneCount), func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			installSurfaceV2TestModule(t, dir)
			installSurfaceV2RendererTestModules(t, dir)
			installSurfaceV2PresenterTestModules(t, dir)
			physicalWidth := laneCount * 64
			var markChecks strings.Builder
			for tile := 0; tile < laneCount; tile++ {
				fmt.Fprintf(
					&markChecks,
					" || frame.mark_tile(plan, %d, 0) != scene.error_ok()",
					tile,
				)
			}
			src := filepath.Join(
				dir,
				fmt.Sprintf("surface_persistent_kernel_presenter_%d.tetra", laneCount),
			)
			out := filepath.Join(
				dir,
				fmt.Sprintf("surface-persistent-kernel-presenter-%d", laneCount),
			)
			program := strings.NewReplacer(
				"__LANE_COUNT__", fmt.Sprint(laneCount),
				"__PHYSICAL_WIDTH__", fmt.Sprint(physicalWidth),
				"__MARK_CHECKS__", markChecks.String(),
			).Replace(`
module surface_persistent_kernel_presenter___LANE_COUNT__

import lib.core.scene as scene
import lib.core.surface_frame as frame
import lib.core.surface_host_runtime_v2 as host
import lib.core.surface_renderer as cpu
import lib.core.surface_presenter_v2 as presenter

func main() -> Int
uses alloc, capability, mem, runtime, surface:
    var rejection_record: []u8 = core.make_u8(88)
    unsafe:
        let rejection_memory: cap.mem = core.cap_mem()
        let rejection_out: ptr = core.ptr_add(rejection_record.ptr, 80, rejection_memory)
        if core.exec_v1_domain_open(99, rejection_record.ptr, 80, rejection_out) == 0 || core.exec_v1_prepare_batch(0, rejection_record.ptr, 80, rejection_out) == 0 || core.exec_v1_submit(0) == 0 || core.exec_v1_join(0, 0, rejection_record.ptr) == 0 || core.exec_v1_cancel(0, 1) == 0 || core.exec_v1_domain_close(0) == 0:
            return 39
    var command_words: []i32 = core.make_i32(64)
    var span_words: []i32 = core.make_i32(16)
    var list: scene.DisplayList = scene.display_list_init(command_words, span_words)
    if scene.display_list_begin(list, 1) != scene.error_ok() || scene.display_list_commit(list) != scene.error_ok():
        return 31
    var tile_words: []i32 = core.make_i32(32)
    var plan: frame.FramePlan = frame.init(tile_words)
    if frame.begin(plan, 1, __PHYSICAL_WIDTH__, 64, 64) != scene.error_ok()__MARK_CHECKS__ || frame.commit(plan, 1, __PHYSICAL_WIDTH__, 64, 64) != scene.error_ok():
        return 32
    var entries: []i32 = core.make_i32(0)
    var pixels: []u8 = core.make_u8(0)
    let resources: cpu.FrameResources = cpu.frame_resources(entries, pixels, 0, entries, pixels, 0)
    var hashes: []i32 = core.make_i32(24)
    hashes[0] = 1
    hashes[8] = 2
    hashes[16] = 3
    var runtime_metrics: []i32 = core.make_i32(8)
    var allocation_before: []i32 = core.make_i32(4)
    var allocation_after: []i32 = core.make_i32(4)
    var scratch: []u8 = core.make_u8(67584)
    var clips: []i32 = core.make_i32(128)
    var display_storage: []u8 = core.make_u8(4096)
    var resource_storage: []u8 = core.make_u8(4096)
    var damage_storage: []u8 = core.make_u8(4096)
    var metrics_storage: []u8 = core.make_u8(64)
    var packet_storage: []u8 = core.make_u8(4096)
    var lease_words: []i32 = core.make_i32(6)
    var spec: []i32 = core.make_i32(9)
    var out_handle: []i32 = core.make_i32(1)
    if host.window_create_configured(spec, out_handle, __PHYSICAL_WIDTH__ * 64, 64 * 64, 64, 0, 0, "x") != scene.error_ok():
        return 33
    let handle: Int = out_handle[0]
    var held_lease_words: []i32 = core.make_i32(6)
    if host.acquire_frame(handle, 64 * 64 * 4, held_lease_words) != scene.error_ok():
        let _destroy_after_acquire_failed: Int = host.window_destroy(handle)
        return 36
    let canceled_result: Int = presenter.render_and_present_cpu(handle, __PHYSICAL_WIDTH__ * 64, 64 * 64, 64, 1, list, resources, plan, hashes, runtime_metrics, allocation_before, allocation_after, scratch, clips, display_storage, resource_storage, damage_storage, metrics_storage, packet_storage, lease_words)
    if canceled_result != scene.error_state():
        let _cancel_failed: Int = host.cancel_frame(handle, held_lease_words[0])
        let _destroy_after_cancel_failed: Int = host.window_destroy(handle)
        return 37
    if host.cancel_frame(handle, held_lease_words[0]) != scene.error_ok():
        let _destroy_after_held_cancel_failed: Int = host.window_destroy(handle)
        return 38
    let result: Int = presenter.render_and_present_cpu(handle, __PHYSICAL_WIDTH__ * 64, 64 * 64, 64, 1, list, resources, plan, hashes, runtime_metrics, allocation_before, allocation_after, scratch, clips, display_storage, resource_storage, damage_storage, metrics_storage, packet_storage, lease_words)
    if result != scene.error_ok():
        let _destroy_failed: Int = host.window_destroy(handle)
        return 34
    if host.window_destroy(handle) != scene.error_ok():
        return 35
    return 42
			`)
			if err := os.WriteFile(src, []byte(program), 0o644); err != nil {
				t.Fatalf("write persistent Surface presenter integration source: %v", err)
			}
			if _, err := BuildFileWithStatsOpt(src, out, "linux-x64", BuildOptions{
				Jobs: 1, MemoryRuntimePolicy: MemoryRuntimeLegacy,
			}); err != nil {
				t.Fatalf("build persistent Surface presenter integration: %v", err)
			}
			assertSurfaceV2StaticExecutable(t, out)
			binary, err := os.ReadFile(out)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Contains(binary, registry) {
				t.Fatal(
					"persistent Surface presenter executable lacks the exact closed dispatch registry",
				)
			}
			t.Run("display", func(t *testing.T) {
				if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" ||
					os.Getenv("WAYLAND_DISPLAY") == "" || os.Getenv("XDG_RUNTIME_DIR") == "" {
					t.Skip("real Linux Wayland target unavailable")
				}
				stdout, exitCode := runKernelCombinedBinary(t, out)
				if stdout != "" || exitCode != 42 {
					t.Fatalf(
						"persistent Surface presenter lanes=%d = stdout %q exit %d, want empty/42",
						laneCount,
						stdout,
						exitCode,
					)
				}
			})
		})
	}
}

func runKernelCombinedBinary(t *testing.T, path string) (string, int) {
	t.Helper()
	outputPath := filepath.Join(t.TempDir(), "output")
	outputFile, err := os.Create(outputPath)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, path)
	command.Stdout = outputFile
	command.Stderr = outputFile
	if err := command.Start(); err != nil {
		_ = outputFile.Close()
		t.Fatal(err)
	}
	pid := command.Process.Pid
	reaped := false
	t.Cleanup(func() {
		if !reaped {
			_ = command.Process.Kill()
			_ = syscall.Kill(pid, syscall.SIGCONT)
			var status syscall.WaitStatus
			_, _ = syscall.Wait4(pid, &status, 0, nil)
		}
		_ = command.Process.Release()
		_ = outputFile.Close()
	})
	var status syscall.WaitStatus
	if _, err := syscall.Wait4(pid, &status, syscall.WUNTRACED, nil); err != nil {
		t.Fatal(err)
	}
	if !status.Stopped() || status.StopSignal() != syscall.SIGSTOP {
		t.Fatalf("Kernel combined evidence stop = %v", status)
	}
	if err := syscall.Kill(pid, syscall.SIGCONT); err != nil {
		t.Fatal(err)
	}
	if _, err := syscall.Wait4(pid, &status, 0, nil); err != nil {
		t.Fatal(err)
	}
	reaped = true
	if err := outputFile.Close(); err != nil {
		t.Fatal(err)
	}
	output, err := os.ReadFile(outputPath)
	if err != nil {
		t.Fatal(err)
	}
	if ctx.Err() != nil {
		t.Fatalf("Kernel combined execution timed out: %v", ctx.Err())
	}
	if status.Signaled() {
		t.Fatalf("Kernel combined execution terminated by %v; output %q", status.Signal(), output)
	}
	if !status.Exited() {
		t.Fatalf("Kernel combined execution status = %v; output %q", status, output)
	}
	return string(output), status.ExitStatus()
}

func TestSurfaceV2SelectsFirstCompleteFallbackFontLinuxX64(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	font, err := os.ReadFile(
		filepath.Join("testdata", "surface2", "fonts", "NotoSansTest-Regular.ttf"),
	)
	if err != nil {
		t.Fatalf("read pinned test font: %v", err)
	}
	missing := surfaceV2FontWithoutThaiE71(t, font)
	dir := t.TempDir()
	installSurfaceV2TestModule(t, dir)
	src := filepath.Join(dir, "surface_v2_fallback.tetra")
	out := filepath.Join(dir, "surface-v2-fallback")
	if err := os.WriteFile(src, []byte(surfaceV2FallbackProgram(missing, font)), 0o644); err != nil {
		t.Fatalf("write fallback integration source: %v", err)
	}
	if _, err := BuildFileWithStatsOpt(
		src,
		out,
		"linux-x64",
		BuildOptions{Jobs: 1, TrustedRuntimeBundleID: "surface-v2-core"},
	); err != nil {
		t.Fatalf("build Surface v2 fallback integration: %v", err)
	}
	stdout, exitCode := runBinary(t, out)
	if stdout != "" || exitCode != 42 {
		t.Fatalf("Surface v2 fallback = stdout %q exit %d, want empty/42", stdout, exitCode)
	}
}

func TestSurfaceV2DecodesPinnedPNGJPEGWebPAndHashesBytesLinuxX64(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	png := surfaceV2DecodeBase64(
		t,
		"iVBORw0KGgoAAAANSUhEUgAAAAIAAAACCAYAAABytg0kAAAAF0lEQVQI1wXBAQEAAACCIKb33EAkQ8EBOtwFf"+
			"L5ifzgAAAAASUVORK5CYII=",
	)
	jpeg := surfaceV2DecodeBase64(
		t,
		"/9j/2wCEAAMCAgMCAgMDAwMEAwMEBQgFBQQEBQoHBwYIDAoMDAsKCwsNDhIQDQ4RDgsLEBYQERMUFRUVDA8XG"+
			"BYUGBIUFRQBAwQEBQQFCQUFCRQNCw0UFBQUFBQUF"+
			"BQUFBQUFBQUFBQUFBQUFBQUFBQUFBQUFBQUFBQUF"+
			"BQUFBQUFBQUFBQUFP/AABEIAAIAAgMBIgACEQEDE"+
			"QH/xAGiAAABBQEBAQEBAQAAAAAAAAAAAQIDBAUGB"+
			"wgJCgsQAAIBAwMCBAMFBQQEAAABfQECAwAEEQUSI"+
			"TFBBhNRYQcicRQygZGhCCNCscEVUtHwJDNicoIJC"+
			"hYXGBkaJSYnKCkqNDU2Nzg5OkNERUZHSElKU1RVV"+
			"ldYWVpjZGVmZ2hpanN0dXZ3eHl6g4SFhoeIiYqSk"+
			"5SVlpeYmZqio6Slpqeoqaqys7S1tre4ubrCw8TFx"+
			"sfIycrS09TV1tfY2drh4uPk5ebn6Onq8fLz9PX29"+
			"/j5+gEAAwEBAQEBAQEBAQAAAAAAAAECAwQFBgcIC"+
			"QoLEQACAQIEBAMEBwUEBAABAncAAQIDEQQFITEGE"+
			"kFRB2FxEyIygQgUQpGhscEJIzNS8BVictEKFiQ04"+
			"SXxFxgZGiYnKCkqNTY3ODk6Q0RFRkdISUpTVFVWV"+
			"1hZWmNkZWZnaGlqc3R1dnd4eXqCg4SFhoeIiYqSk"+
			"5SVlpeYmZqio6Slpqeoqaqys7S1tre4ubrCw8TFx"+
			"sfIycrS09TV1tfY2dri4+Tl5ufo6ery8/T19vf4+"+
			"fr/2gAMAwEAAhEDEQA/APzhu/i/48s7ua3t/G3iK"+
			"CCJ2jjij1adVRQcBQA+AAOMVF/wuj4g/wDQ9+Jv/"+
			"Bxcf/F1y2qf8hO7/wCuz/8AoRqtW2a5fg1mGISox"+
			"+OX2V/M/I81Zfg6i550YtvVtxV2/uP/2Q==",
	)
	webp := surfaceV2DecodeBase64(
		t,
		"UklGRi4AAABXRUJQVlA4TCEAAAAvAUAAEB8w/wKCIv9HExAU+T+agKDouuUCeGfCOkT0PwIA",
	)
	dir := t.TempDir()
	installSurfaceV2TestModule(t, dir)
	src := filepath.Join(dir, "surface_v2_assets.tetra")
	out := filepath.Join(dir, "surface-v2-assets")
	if err := os.WriteFile(src, []byte(surfaceV2AssetProgram(png, jpeg, webp)), 0o644); err != nil {
		t.Fatalf("write asset integration source: %v", err)
	}
	if _, err := BuildFileWithStatsOpt(src, out, "linux-x64", BuildOptions{Jobs: 1, TrustedRuntimeBundleID: "surface-v2-core"}); err != nil {
		t.Fatalf("build Surface v2 native asset integration: %v", err)
	}
	assertSurfaceV2StaticExecutable(t, out)
	stdout, exitCode := runBinary(t, out)
	if stdout != "" || exitCode != 42 {
		t.Fatalf("Surface v2 native assets = stdout %q exit %d, want empty/42", stdout, exitCode)
	}
}

func surfaceV2DecodeBase64(t *testing.T, encoded string) []byte {
	t.Helper()
	raw, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		t.Fatalf("decode Surface v2 asset fixture: %v", err)
	}
	return raw
}

func surfaceV2FontWithoutThaiE71(t *testing.T, font []byte) []byte {
	t.Helper()
	result := append([]byte(nil), font...)
	if len(result) < 12 {
		t.Fatal("pinned fallback test font has no SFNT header")
	}
	tableCount := int(binary.BigEndian.Uint16(result[4:6]))
	for index := 0; index < tableCount; index++ {
		record := 12 + index*16
		if record+16 > len(result) || string(result[record:record+4]) != "cmap" {
			continue
		}
		offset := int(binary.BigEndian.Uint32(result[record+8 : record+12]))
		if offset < 0 || offset+20 > len(result) {
			t.Fatal("pinned fallback cmap is truncated")
		}
		encodingCount := int(binary.BigEndian.Uint16(result[offset+2 : offset+4]))
		if encodingCount == 0 || offset+4+encodingCount*8 > len(result) {
			t.Fatal("pinned fallback cmap has no encoding records")
		}
		subtable := offset + int(binary.BigEndian.Uint32(result[offset+8:offset+12]))
		if subtable < 0 || subtable+20 > len(result) ||
			binary.BigEndian.Uint16(result[subtable:subtable+2]) != 4 {
			t.Fatal("pinned fallback cmap is not format 4")
		}
		segmentCount := int(binary.BigEndian.Uint16(result[subtable+6:subtable+8])) / 2
		endCounts := subtable + 14
		startCounts := endCounts + segmentCount*2 + 2
		for segment := 0; segment < segmentCount; segment++ {
			end := binary.BigEndian.Uint16(result[endCounts+segment*2 : endCounts+segment*2+2])
			start := binary.BigEndian.Uint16(
				result[startCounts+segment*2 : startCounts+segment*2+2],
			)
			if start == 0x0e70 && end == 0x0e71 {
				binary.BigEndian.PutUint16(
					result[endCounts+segment*2:endCounts+segment*2+2],
					0x0e70,
				)
				return result
			}
		}
		t.Fatal("pinned fallback cmap lacks Thai U+0E70..U+0E71 segment")
	}
	t.Fatal("pinned fallback test font has no cmap table")
	return nil
}

func assertSurfaceV2StaticExecutable(t *testing.T, path string) {
	t.Helper()
	file, err := debugelf.Open(path)
	if err != nil {
		t.Fatalf("open Surface v2 executable ELF: %v", err)
	}
	defer file.Close()
	if file.Section(".dynamic") != nil {
		t.Fatal("Surface v2 static executable unexpectedly contains .dynamic")
	}
	for _, program := range file.Progs {
		if program.Type == debugelf.PT_INTERP {
			t.Fatal("Surface v2 static executable unexpectedly contains PT_INTERP")
		}
	}
}

func TestSurfaceV2FreeTypeMalformedCmapIsContainedLinuxX64(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	font, err := os.ReadFile(
		filepath.Join("testdata", "surface2", "fonts", "NotoSansTest-Regular.ttf"),
	)
	if err != nil {
		t.Fatalf("read pinned test font: %v", err)
	}
	font = append([]byte(nil), font...)
	corruptSurfaceV2TestCmap(t, font)
	dir := t.TempDir()
	installSurfaceV2TestModule(t, dir)
	src := filepath.Join(dir, "surface_v2_malformed_cmap.tetra")
	out := filepath.Join(dir, "surface-v2-malformed-cmap")
	if err := os.WriteFile(src, []byte(surfaceV2RegistrationContainmentProgram(font)), 0o644); err != nil {
		t.Fatalf("write malformed cmap integration source: %v", err)
	}
	if _, err := BuildFileWithStatsOpt(
		src,
		out,
		"linux-x64",
		BuildOptions{Jobs: 1, TrustedRuntimeBundleID: "surface-v2-core"},
	); err != nil {
		t.Fatalf("build malformed cmap integration: %v", err)
	}
	stdout, exitCode := runBinary(t, out)
	if stdout != "" || exitCode != 42 {
		t.Fatalf("malformed cmap containment = stdout %q exit %d, want empty/42", stdout, exitCode)
	}
}

func corruptSurfaceV2TestCmap(t *testing.T, font []byte) {
	t.Helper()
	if len(font) < 12 {
		t.Fatal("pinned test font has no SFNT header")
	}
	tableCount := int(binary.BigEndian.Uint16(font[4:6]))
	for index := 0; index < tableCount; index++ {
		record := 12 + index*16
		if record+16 > len(font) {
			t.Fatal("pinned test font table directory is truncated")
		}
		if string(font[record:record+4]) != "cmap" {
			continue
		}
		offset := int(binary.BigEndian.Uint32(font[record+8 : record+12]))
		length := int(binary.BigEndian.Uint32(font[record+12 : record+16]))
		if offset < 0 || length < 12 || offset > len(font)-length {
			t.Fatal("pinned test font cmap bounds are invalid")
		}
		encodingCount := int(binary.BigEndian.Uint16(font[offset+2 : offset+4]))
		if encodingCount == 0 || offset+4+encodingCount*8 > offset+length {
			t.Fatal("pinned test font cmap has no encoding records")
		}
		subtable := offset + int(binary.BigEndian.Uint32(font[offset+8:offset+12]))
		if subtable < offset || subtable+8 > offset+length {
			t.Fatal("pinned test font cmap subtable bounds are invalid")
		}
		format := binary.BigEndian.Uint16(font[subtable : subtable+2])
		switch format {
		case 0, 2, 4, 6:
			binary.BigEndian.PutUint16(font[subtable+2:subtable+4], 1)
		case 8, 10, 12, 13:
			binary.BigEndian.PutUint32(font[subtable+4:subtable+8], 1)
		default:
			t.Fatalf("unsupported pinned cmap format %d", format)
		}
		return
	}
	t.Fatal("pinned test font has no cmap table")
}

func surfaceV2RegistrationContainmentProgram(font []byte) string {
	var source strings.Builder
	fmt.Fprintf(&source, `module surface_v2_malformed_cmap

import lib.core.surface as surface

func main() -> Int
uses alloc, mem, surface:
    var font: []u8 = core.make_u8(%d)
`, len(font))
	for index, value := range font {
		fmt.Fprintf(&source, "    font[%d] = %d\n", index, value)
	}
	source.WriteString(`    var font_handle: []i32 = core.make_i32(1)
    let registration: surface.FontRegistration = surface.register_font(font, 0, 0, font_handle)
    if registration.status == surface.text_status_ok():
        if surface.release_font(registration.font) != surface.text_status_ok():
            return 8
        return 42
    if registration.status == surface.text_status_backend_failure():
        return 42
    return 10 + registration.status
`)
	return source.String()
}

func surfaceV2TextProgram(font []byte) string {
	var source strings.Builder
	fmt.Fprintf(&source, `module surface_v2_text

import lib.core.surface as surface

func main() -> Int
uses alloc, mem, surface:
    var font: []u8 = core.make_u8(%d)
`, len(font))
	for index, value := range font {
		fmt.Fprintf(&source, "    font[%d] = %d\n", index, value)
	}
	source.WriteString(`    var input: []u8 = core.make_u8(3)
    input[0] = 224
    input[1] = 185
    input[2] = 176
    var font_handle: []i32 = core.make_i32(1)
    let registration: surface.FontRegistration = surface.register_font(font, 0, 0, font_handle)
    if registration.status != surface.text_status_ok() || registration.font.value <= 0:
        return 9
    var glyph_words: []i32 = core.make_i32(64)
    var required: []i32 = core.make_i32(1)
    let shaped: surface.TextShapeResult = surface.shape_utf8(registration.font, input, 1024, 1, glyph_words, required)
    if surface.text_capabilities() != 7:
        return 10
    if shaped.status != surface.text_status_ok() || shaped.glyph_count <= 0:
        return 20 + shaped.status
    var empty_text: []u8 = core.make_u8(0)
    let empty: surface.TextShapeResult = surface.shape_utf8(registration.font, empty_text, 1024, 1, glyph_words, required)
    if empty.status != surface.text_status_ok() || empty.required_words != 0 || empty.glyph_count != 0:
        return 11
    if glyph_words[0] <= 0:
        return 30
    var pixels: []u8 = core.make_u8(4096)
    var metrics: []i32 = core.make_i32(8)
    let raster: surface.GlyphRasterResult = surface.raster_glyph(registration.font, glyph_words[0], 1024, pixels, metrics, required)
    if raster.status != surface.text_status_ok() || raster.required_bytes <= 0 || metrics[0] <= 0 || metrics[1] <= 0 || metrics[7] != raster.required_bytes:
        return 2
    var tiny_words: []i32 = core.make_i32(1)
    let tiny: surface.TextShapeResult = surface.shape_utf8(registration.font, input, 1024, 1, tiny_words, required)
    if tiny.status != surface.text_status_insufficient_capacity() || tiny.required_words != 6:
        return 4
    var invalid_utf8: []u8 = core.make_u8(1)
    invalid_utf8[0] = 255
    let invalid: surface.TextShapeResult = surface.shape_utf8(registration.font, invalid_utf8, 1024, 1, glyph_words, required)
    if invalid.status != surface.text_status_invalid_utf8():
        return 5
    let invalid_direction: surface.TextShapeResult = surface.shape_utf8(registration.font, input, 1024, 3, glyph_words, required)
    if invalid_direction.status != surface.text_status_invalid_direction():
        return 6
    if surface.release_font(registration.font) != surface.text_status_ok():
        return 3
    let stale: surface.TextShapeResult = surface.shape_utf8(registration.font, input, 1024, 1, glyph_words, required)
    if stale.status != surface.text_status_invalid_font_handle():
        return 7
    if surface.release_font(registration.font) != surface.text_status_invalid_font_handle():
        return 8
    return 42
`)
	return source.String()
}

func surfaceV2BuiltinFontPackProgram(input []byte) string {
	return surfaceV2BuiltinFontPackProgramForPack(1, input)
}

func surfaceV2BuiltinFontPackProgramForPack(packID int, input []byte) string {
	var source strings.Builder
	fmt.Fprintf(&source, `module surface_v2_builtin_font

import lib.core.surface as surface

func main() -> Int
uses alloc, mem, surface:
    var input: []u8 = core.make_u8(%d)
`, len(input))
	for index, value := range input {
		fmt.Fprintf(&source, "    input[%d] = %d\n", index, value)
	}
	fmt.Fprintf(&source, `    var first_words: []i32 = core.make_i32(1)
    var second_words: []i32 = core.make_i32(1)
    let first: surface.FontRegistration = surface.register_font_pack(%d, first_words)
    let second: surface.FontRegistration = surface.register_font_pack(%d, second_words)
    if first.status != surface.text_status_ok() || second.status != surface.text_status_ok() || first.font.value <= 0 || second.font.value != first.font.value:
        return 1
    var invalid_words: []i32 = core.make_i32(1)
    invalid_words[0] = 777
    let invalid: surface.FontRegistration = surface.register_font_pack(99, invalid_words)
    if invalid.status != surface.text_status_invalid_argument() || invalid.font.value != 0:
        return 2
    var glyph_words: []i32 = core.make_i32(128)
    var required: []i32 = core.make_i32(1)
    let shaped: surface.TextShapeResult = surface.shape_utf8(first.font, input, 18 * 64, 1, glyph_words, required)
    if shaped.status != surface.text_status_ok() || shaped.glyph_count <= 0:
        return 3
    var glyph_index: Int = 0
    while glyph_index < shaped.glyph_count:
        if glyph_words[glyph_index * 6] <= 0:
            return 4
        glyph_index = glyph_index + 1
    var pixels: []u8 = core.make_u8(8192)
    var metrics: []i32 = core.make_i32(8)
    let raster: surface.GlyphRasterResult = surface.raster_glyph(first.font, glyph_words[0], 18 * 64, pixels, metrics, required)
    if raster.status != surface.text_status_ok() || raster.required_bytes <= 0 || metrics[0] <= 0 || metrics[1] <= 0:
        return 5
    if surface.release_font(first.font) != surface.text_status_ok():
        return 6
    let retained: surface.TextShapeResult = surface.shape_utf8(second.font, input, 18 * 64, 1, glyph_words, required)
    if retained.status != surface.text_status_ok():
        return 7
    if surface.release_font(second.font) != surface.text_status_ok():
        return 8
    let stale: surface.TextShapeResult = surface.shape_utf8(second.font, input, 18 * 64, 1, glyph_words, required)
    if stale.status != surface.text_status_invalid_font_handle():
        return 9
    return 42
`, packID, packID)
	return source.String()
}

func surfaceV2TextRenderProgram(font []byte) string {
	var source strings.Builder
	fmt.Fprintf(&source, `module surface_v2_text_render

import lib.core.surface as surface
import lib.core.scene as scene
import lib.core.surface_renderer as cpu

func main() -> Int
uses alloc, mem, surface:
    var font: []u8 = core.make_u8(%d)
`, len(font))
	for index, value := range font {
		fmt.Fprintf(&source, "    font[%d] = %d\n", index, value)
	}
	source.WriteString(`    var input: []u8 = core.make_u8(3)
    input[0] = 224
    input[1] = 185
    input[2] = 176
    var handle_words: []i32 = core.make_i32(1)
    let registration: surface.FontRegistration = surface.register_font(font, 0, 0, handle_words)
    if registration.status != surface.text_status_ok():
        return 1
    var shaped_words: []i32 = core.make_i32(6)
    var required: []i32 = core.make_i32(1)
    let shaped: surface.TextShapeResult = surface.shape_utf8(registration.font, input, 1024, 1, shaped_words, required)
    if shaped.status != surface.text_status_ok() || shaped.glyph_count != 1:
        return 2
    var mask_pixels: []u8 = core.make_u8(4096)
    var metrics: []i32 = core.make_i32(8)
    let raster: surface.GlyphRasterResult = surface.raster_glyph(registration.font, shaped_words[0], 1024, mask_pixels, metrics, required)
    if raster.status != surface.text_status_ok() || raster.required_bytes <= 0:
        return 3
    var entries: []i32 = core.make_i32(11)
    entries[0] = registration.font.value
    entries[1] = shaped_words[0]
    entries[2] = 1024
    entries[3] = metrics[0]
    entries[4] = metrics[1]
    entries[5] = metrics[2]
    entries[6] = metrics[3]
    entries[7] = metrics[4]
    entries[8] = 0
    entries[9] = raster.required_bytes
    entries[10] = 1
    let masks: cpu.FrameResources = cpu.glyph_mask_table(entries, mask_pixels, 1)
    var command_words: []i32 = core.make_i32(160)
    var span_words: []i32 = core.make_i32(8)
    var list: scene.DisplayList = scene.display_list_init(command_words, span_words)
    var payload: []i32 = core.make_i32(15)
    payload[2] = 4096
    payload[3] = 2048
    payload[4] = registration.font.value
    payload[5] = 1024
    payload[6] = -1
    payload[8] = 1
    var glyph_word: Int = 0
    while glyph_word < 6:
        payload[9 + glyph_word] = shaped_words[glyph_word]
        glyph_word = glyph_word + 1
    if scene.display_list_begin(list, 1) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_glyph_run(), scene.ref_none(), payload) != scene.error_ok() || scene.display_list_commit(list) != scene.error_ok():
        return 4
    var pixels: []u8 = core.make_u8(16384)
    var scratch: []u8 = core.make_u8(0)
    var clips: []i32 = core.make_i32(9)
    var target: cpu.CpuSurface = cpu.init(pixels, scratch, clips, 64, 64, 256)
    if cpu.render_with_glyphs(target, list, masks) != scene.error_ok():
        return 5
    var nonzero: Int = 0
    var pixel: Int = 3
    while pixel < pixels.len:
        if pixels[pixel] > 0:
            nonzero = nonzero + 1
        pixel = pixel + 4
    if nonzero <= 0:
        return 6
    if surface.release_font(registration.font) != surface.text_status_ok():
        return 7
    return 42
`)
	return source.String()
}

func surfaceV2FallbackProgram(firstFont []byte, secondFont []byte) string {
	var source strings.Builder
	fmt.Fprintf(&source, `module surface_v2_fallback

import lib.core.surface as surface
import lib.core.text as text

func main() -> Int
uses alloc, mem, surface:
    var first_font: []u8 = core.make_u8(%d)
`, len(firstFont))
	for index, value := range firstFont {
		fmt.Fprintf(&source, "    first_font[%d] = %d\n", index, value)
	}
	fmt.Fprintf(&source, `    var second_font: []u8 = core.make_u8(%d)
`, len(secondFont))
	for index, value := range secondFont {
		fmt.Fprintf(&source, "    second_font[%d] = %d\n", index, value)
	}
	source.WriteString(`    var handle_storage: []i32 = core.make_i32(1)
    let first: surface.FontRegistration = surface.register_font(first_font, 0, 0, handle_storage)
    if first.status != surface.text_status_ok():
        return 1
    let second: surface.FontRegistration = surface.register_font(second_font, 0, 0, handle_storage)
    if second.status != surface.text_status_ok():
        return 2
    var handles: []i32 = core.make_i32(2)
    handles[0] = first.font.value
    handles[1] = second.font.value
    let chain: text.FontFallbackChain = text.font_fallback_chain(handles, 2, text.font_pack_thai())
    var input: []u8 = core.make_u8(3)
    input[0] = 224
    input[1] = 185
    input[2] = 177
    var glyph_words: []i32 = core.make_i32(12)
    var required: []i32 = core.make_i32(1)
    let shaped: text.FallbackShapeResult = text.shape_fallback_cluster(chain, input, 1024, 1, glyph_words, required)
    if shaped.status != text.fallback_status_ok() || shaped.chain_index != 1 || shaped.font_handle != second.font.value || shaped.glyph_count != 1 || glyph_words[0] == 0:
        return 3
    let missing_chain: text.FontFallbackChain = text.font_fallback_chain(handles, 1, text.font_pack_thai())
    let missing: text.FallbackShapeResult = text.shape_fallback_cluster(missing_chain, input, 1024, 1, glyph_words, required)
    if missing.status != text.fallback_status_missing_script_pack() || missing.diagnostic != text.fallback_diagnostic_missing_script_pack() || missing.font_handle != 0:
        return 5
    var invalid_handles: []i32 = core.make_i32(1)
    let invalid_chain: text.FontFallbackChain = text.font_fallback_chain(invalid_handles, 1, text.font_pack_common())
    let invalid: text.FallbackShapeResult = text.shape_fallback_cluster(invalid_chain, input, 1024, 1, glyph_words, required)
    if invalid.status != surface.text_status_invalid_argument() || invalid.diagnostic != text.fallback_diagnostic_invalid_chain():
        return 6
    if surface.release_font(second.font) != surface.text_status_ok() || surface.release_font(first.font) != surface.text_status_ok():
        return 4
    return 42
`)
	return source.String()
}

func surfaceV2AssetProgram(png, jpeg, webp []byte) string {
	var source strings.Builder
	source.WriteString(`module surface_v2_assets

import lib.core.assets as assets

func main() -> Int
uses alloc, mem, surface:
`)
	writeBytes := func(name string, raw []byte) {
		fmt.Fprintf(&source, "    var %s: []u8 = core.make_u8(%d)\n", name, len(raw))
		for index, value := range raw {
			fmt.Fprintf(&source, "    %s[%d] = %d\n", name, index, value)
		}
	}
	writeBytes("png", png)
	writeBytes("jpeg", jpeg)
	writeBytes("webp", webp)
	pngHash := sha256.Sum256(png)
	source.WriteString(`    if assets.native_asset_capabilities() != 15:
        return 1
    var hash_words: []i32 = core.make_i32(8)
    if assets.native_sha256(png, hash_words) != assets.native_status_ok():
        return 2
`)
	for index := 0; index < 8; index++ {
		fmt.Fprintf(
			&source,
			"    if hash_words[%d] != %d:\n        return %d\n",
			index,
			int32(binary.BigEndian.Uint32(pngHash[index*4:index*4+4])),
			3+index,
		)
	}
	source.WriteString(
		`    let limits: assets.DecodeLimits = assets.decode_limits(4096, 64, 64, 4096, 25)
    var info: []i32 = core.make_i32(6)
    var required: []i32 = core.make_i32(1)
    var tiny: []u8 = core.make_u8(1)
    let capacity: assets.NativeDecodeResult = assets.native_decode(png, assets.content_type_png(), limits, tiny, info, required)
    if capacity.status != assets.native_status_insufficient_capacity() || capacity.required_bytes != 16 || capacity.width != 2 || capacity.height != 2:
        return 12
    var pixels: []u8 = core.make_u8(16)
    let png_result: assets.NativeDecodeResult = assets.native_decode(png, assets.content_type_png(), limits, pixels, info, required)
    if png_result.status != assets.native_status_ok() || png_result.required_bytes != 16 || pixels[0] != 0 || pixels[1] != 0 || pixels[2] != 255 || pixels[3] != 255 || pixels[4] != 0 || pixels[5] < 127 || pixels[5] > 128 || pixels[6] != 0 || pixels[7] < 127 || pixels[7] > 128 || pixels[8] != 255 || pixels[9] != 0 || pixels[10] != 0 || pixels[11] != 255 || pixels[12] != 0 || pixels[13] != 0 || pixels[14] != 0 || pixels[15] != 0:
        return 13
    let jpeg_result: assets.NativeDecodeResult = assets.native_decode(jpeg, assets.content_type_jpeg(), limits, pixels, info, required)
    if jpeg_result.status != assets.native_status_ok():
        return 20 + jpeg_result.status
    if jpeg_result.width != 2:
        return 31
    if jpeg_result.height != 2:
        return 32
    if jpeg_result.required_bytes != 16:
        return 33
    let webp_result: assets.NativeDecodeResult = assets.native_decode(webp, assets.content_type_webp(), limits, pixels, info, required)
    if webp_result.status != assets.native_status_ok() || webp_result.width != 2 || webp_result.height != 2 || pixels[0] != 0 || pixels[2] != 255 || pixels[3] != 255:
        return 15
    var malformed: []u8 = core.make_u8(8)
    malformed[0] = 137
    malformed[1] = 80
    malformed[2] = 78
    malformed[3] = 71
    malformed[4] = 13
    malformed[5] = 10
    malformed[6] = 26
    malformed[7] = 10
    let invalid: assets.NativeDecodeResult = assets.native_decode(malformed, assets.content_type_png(), limits, pixels, info, required)
    if invalid.status != assets.native_status_invalid_data():
        return 16
    let narrow: assets.DecodeLimits = assets.decode_limits(4096, 1, 64, 4096, 25)
    let limited: assets.NativeDecodeResult = assets.native_decode(png, assets.content_type_png(), narrow, pixels, info, required)
    if limited.status != assets.native_status_limit_exceeded():
        return 17
    return 42
`,
	)
	return source.String()
}

func TestSurfaceV2HandshakeRejectsWASM32WebWithoutCallABIV3Adapter(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	installSurfaceV2TestModule(t, dir)
	src := filepath.Join(dir, "surface_v2_handshake.tetra")
	out := filepath.Join(dir, "surface-v2-handshake.wasm")
	if err := os.WriteFile(src, []byte(surfaceV2HandshakeProgram), 0o644); err != nil {
		t.Fatalf("write source: %v", err)
	}
	requireHiddenMemoryCallABIV3AdapterRejection(
		t,
		src,
		out,
		"wasm32-web",
		BuildOptions{Jobs: 1},
	)
}

func TestSurfaceV2WebTextRejectsWithoutCallABIV3Adapter(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	installSurfaceV2TestModule(t, dir)
	src := filepath.Join(dir, "surface_v2_builtin_font.tetra")
	out := filepath.Join(dir, "surface-v2-text.wasm")
	if err := os.WriteFile(src, []byte(surfaceV2BuiltinFontPackProgram([]byte("Привіт"))), 0o644); err != nil {
		t.Fatalf("write Web text integration source: %v", err)
	}
	requireHiddenMemoryCallABIV3AdapterRejection(
		t,
		src,
		out,
		"wasm32-web",
		BuildOptions{Jobs: 1},
	)
	for _, artifact := range []string{
		wasm32_web.TextRuntimeSidecarPath(out),
		wasmWebGenerationManifestPath(out),
		wasmWebLoaderPath(out),
	} {
		if _, err := os.Stat(artifact); !os.IsNotExist(err) {
			t.Fatalf("unsupported Surface text build wrote %s (stat error %v)", artifact, err)
		}
	}
}

func TestSurfaceV2WebAssetsRejectWithoutCallABIV3Adapter(t *testing.T) {
	t.Parallel()
	png := surfaceV2DecodeBase64(
		t,
		"iVBORw0KGgoAAAANSUhEUgAAAAIAAAACCAYAAABytg0kAAAAF0lEQVQI1wXBAQEAAACCIKb33EAkQ8EBOtwFf"+
			"L5ifzgAAAAASUVORK5CYII=",
	)
	jpeg := surfaceV2DecodeBase64(
		t,
		"/9j/2wCEAAMCAgMCAgMDAwMEAwMEBQgFBQQEBQoHBwYIDAoMDAsKCwsNDhIQDQ4RDgsLEBYQERMUFRUVDA8XG"+
			"BYUGBIUFRQBAwQEBQQFCQUFCRQNCw0UFBQUFBQUF"+
			"BQUFBQUFBQUFBQUFBQUFBQUFBQUFBQUFBQUFBQUF"+
			"BQUFBQUFBQUFBQUFP/AABEIAAIAAgMBIgACEQEDE"+
			"QH/xAGiAAABBQEBAQEBAQAAAAAAAAAAAQIDBAUGB"+
			"wgJCgsQAAIBAwMCBAMFBQQEAAABfQECAwAEEQUSI"+
			"TFBBhNRYQcicRQygZGhCCNCscEVUtHwJDNicoIJC"+
			"hYXGBkaJSYnKCkqNDU2Nzg5OkNERUZHSElKU1RVV"+
			"ldYWVpjZGVmZ2hpanN0dXZ3eHl6g4SFhoeIiYqSk"+
			"5SVlpeYmZqio6Slpqeoqaqys7S1tre4ubrCw8TFx"+
			"sfIycrS09TV1tfY2drh4uPk5ebn6Onq8fLz9PX29"+
			"/j5+gEAAwEBAQEBAQEBAQAAAAAAAAECAwQFBgcIC"+
			"QoLEQACAQIEBAMEBwUEBAABAncAAQIDEQQFITEGE"+
			"kFRB2FxEyIygQgUQpGhscEJIzNS8BVictEKFiQ04"+
			"SXxFxgZGiYnKCkqNTY3ODk6Q0RFRkdISUpTVFVWV"+
			"1hZWmNkZWZnaGlqc3R1dnd4eXqCg4SFhoeIiYqSk"+
			"5SVlpeYmZqio6Slpqeoqaqys7S1tre4ubrCw8TFx"+
			"sfIycrS09TV1tfY2dri4+Tl5ufo6ery8/T19vf4+"+
			"fr/2gAMAwEAAhEDEQA/APzhu/i/48s7ua3t/G3iK"+
			"CCJ2jjij1adVRQcBQA+AAOMVF/wuj4g/wDQ9+Jv/"+
			"Bxcf/F1y2qf8hO7/wCuz/8AoRqtW2a5fg1mGISox"+
			"+OX2V/M/I81Zfg6i550YtvVtxV2/uP/2Q==",
	)
	webp := surfaceV2DecodeBase64(
		t,
		"UklGRi4AAABXRUJQVlA4TCEAAAAvAUAAEB8w/wKCIv9HExAU+T+agKDouuUCeGfCOkT0PwIA",
	)
	dir := t.TempDir()
	installSurfaceV2TestModule(t, dir)
	src := filepath.Join(dir, "surface_v2_assets.tetra")
	out := filepath.Join(dir, "surface-v2-assets.wasm")
	if err := os.WriteFile(src, []byte(surfaceV2AssetProgram(png, jpeg, webp)), 0o644); err != nil {
		t.Fatalf("write Web asset integration source: %v", err)
	}
	requireHiddenMemoryCallABIV3AdapterRejection(
		t,
		src,
		out,
		"wasm32-web",
		BuildOptions{Jobs: 1},
	)
	for _, artifact := range []string{
		wasm32_web.TextRuntimeSidecarPath(out),
		wasmWebGenerationManifestPath(out),
		wasmWebLoaderPath(out),
	} {
		if _, err := os.Stat(artifact); !os.IsNotExist(err) {
			t.Fatalf("unsupported Surface asset build wrote %s (stat error %v)", artifact, err)
		}
	}
}

func TestSurfaceV2FallbackRejectsWASM32WebWithoutCallABIV3Adapter(t *testing.T) {
	t.Parallel()
	font, err := os.ReadFile(
		filepath.Join("testdata", "surface2", "fonts", "NotoSansTest-Regular.ttf"),
	)
	if err != nil {
		t.Fatalf("read pinned test font: %v", err)
	}
	dir := t.TempDir()
	installSurfaceV2TestModule(t, dir)
	src := filepath.Join(dir, "surface_v2_fallback.tetra")
	out := filepath.Join(dir, "surface-v2-fallback.wasm")
	if err := os.WriteFile(src, []byte(surfaceV2FallbackProgram(surfaceV2FontWithoutThaiE71(t, font), font)), 0o644); err != nil {
		t.Fatalf("write Web fallback source: %v", err)
	}
	requireHiddenMemoryCallABIV3AdapterRejection(
		t,
		src,
		out,
		"wasm32-web",
		BuildOptions{Jobs: 1},
	)
	for _, artifact := range []string{
		wasm32_web.TextRuntimeSidecarPath(out),
		wasmWebGenerationManifestPath(out),
		wasmWebLoaderPath(out),
	} {
		if _, err := os.Stat(artifact); !os.IsNotExist(err) {
			t.Fatalf("unsupported Surface fallback build wrote %s (stat error %v)", artifact, err)
		}
	}
}

func TestSurfaceV2WebBuildDoesNotLoadOrRetainTextRuntimeWhenUnused(t *testing.T) {
	t.Parallel()
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not found; skipping Surface v2 Web lazy text runtime execution")
	}
	dir := t.TempDir()
	src := filepath.Join(dir, "plain.tetra")
	out := filepath.Join(dir, "plain.wasm")
	if err := os.WriteFile(src, []byte("module plain\n\nfunc main() -> Int:\n    return 17\n"), 0o644); err != nil {
		t.Fatalf("write plain Web source: %v", err)
	}
	sidecarPath := wasm32_web.TextRuntimeSidecarPath(out)
	if err := os.WriteFile(sidecarPath, []byte("stale text runtime"), 0o644); err != nil {
		t.Fatalf("write stale Web text runtime: %v", err)
	}
	if _, err := BuildFileWithStatsOpt(src, out, "wasm32-web", BuildOptions{Jobs: 1}); err != nil {
		t.Fatalf("build plain Web app: %v", err)
	}
	if _, err := os.Stat(sidecarPath); !os.IsNotExist(err) {
		t.Fatalf("unused Web text runtime sidecar was retained: %v", err)
	}
	manifestRaw, err := os.ReadFile(wasmWebGenerationManifestPath(out))
	if err != nil {
		t.Fatalf("read unused Web generation manifest: %v", err)
	}
	var generation wasmWebGenerationManifest
	if err := json.Unmarshal(manifestRaw, &generation); err != nil {
		t.Fatalf("decode unused Web generation manifest: %v", err)
	}
	if generation.TextRuntime != nil {
		t.Fatalf(
			"unused Web generation manifest retained text runtime: %#v",
			generation.TextRuntime,
		)
	}

	server := httptest.NewServer(http.FileServer(http.Dir(dir)))
	defer server.Close()
	script := `
import { pathToFileURL } from "node:url";
const loader = await import(pathToFileURL(process.argv[1]));
const result = await loader.runTetra(process.argv[2]);
if ((result | 0) !== 17) throw new Error("tetra_main returned " + result + ", want 17");
console.log("surface-v2-web-no-text-ok");
`
	runOut, err := exec.Command(
		node, "--input-type=module", "-e", strings.TrimSpace(script),
		wasmWebLoaderPath(out), server.URL+"/"+filepath.Base(out),
	).CombinedOutput()
	if err != nil {
		t.Fatalf("run Web app without text runtime: %v\n%s", err, runOut)
	}
	if !strings.Contains(string(runOut), "surface-v2-web-no-text-ok") {
		t.Fatalf("plain Surface v2 Web loader output = %q", runOut)
	}
}

func TestSurfaceLaunchPagePathPreservesHandWrittenEntry(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	output := filepath.Join(dir, "studio.wasm")
	index := filepath.Join(dir, "index.html")
	generated := []byte("<title>Generated</title>")
	if got := surfaceLaunchPagePath(output, generated); got != index {
		t.Fatalf("new entry = %s, want %s", got, index)
	}
	if err := os.WriteFile(index, generated, 0o600); err != nil {
		t.Fatal(err)
	}
	if got := surfaceLaunchPagePath(output, generated); got != index {
		t.Fatalf("generated entry = %s, want %s", got, index)
	}
	if err := os.WriteFile(index, []byte("<title>Other page</title>"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := surfaceLaunchPagePath(output, generated); got != wasmWebSurfacePagePath(output) {
		t.Fatalf("fallback entry = %s", got)
	}
}

func TestWASMWebArtifactSetRollbackKeepsPreviousCompleteGeneration(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	outputPath := filepath.Join(dir, "app.wasm")
	paths := []string{
		outputPath,
		wasm32_web.TextRuntimeSidecarPath(outputPath),
		wasmWebLoaderPath(outputPath),
		wasmWebGenerationManifestPath(outputPath),
	}
	old := [][]byte{
		[]byte("old-app"),
		[]byte("old-sidecar"),
		[]byte("old-loader"),
		[]byte("old-manifest"),
	}
	for index, path := range paths {
		if err := os.WriteFile(path, old[index], 0o644); err != nil {
			t.Fatalf("write previous generation %s: %v", path, err)
		}
	}

	rename := func(from, to string) error {
		if to == wasmWebLoaderPath(outputPath) &&
			strings.Contains(from, ".tetra-web-generation-") &&
			!strings.Contains(from, ".backup-") {
			return fmt.Errorf("injected loader publish failure")
		}
		return os.Rename(from, to)
	}
	err := publishWASMWebArtifactSetWithRename(wasmWebArtifactSet{
		OutputPath:     outputPath,
		App:            []byte("new-app"),
		Loader:         []byte("new-loader"),
		TextRuntime:    []byte("new-sidecar"),
		HasTextRuntime: true,
	}, rename)
	if err == nil || !strings.Contains(err.Error(), "injected loader publish failure") {
		t.Fatalf("publish error = %v, want injected failure", err)
	}
	for index, path := range paths {
		got, readErr := os.ReadFile(path)
		if readErr != nil {
			t.Fatalf("read rolled-back generation %s: %v", path, readErr)
		}
		if !bytes.Equal(got, old[index]) {
			t.Fatalf("rolled-back %s = %q, want %q", path, got, old[index])
		}
	}
}

func TestWASMWebArtifactSetPublishesHashBoundManifestLast(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	outputPath := filepath.Join(dir, "app.wasm")
	set := wasmWebArtifactSet{
		OutputPath:     outputPath,
		App:            []byte("app-generation"),
		Loader:         []byte("loader-generation"),
		TextRuntime:    []byte("sidecar-generation"),
		HasTextRuntime: true,
	}
	if err := publishWASMWebArtifactSetWithRename(set, os.Rename); err != nil {
		t.Fatalf("publish Web artifact set: %v", err)
	}
	raw, err := os.ReadFile(wasmWebGenerationManifestPath(outputPath))
	if err != nil {
		t.Fatalf("read Web generation manifest: %v", err)
	}
	var manifest wasmWebGenerationManifest
	if err := json.Unmarshal(raw, &manifest); err != nil {
		t.Fatalf("decode Web generation manifest: %v", err)
	}
	if manifest.Schema != "tetra.wasm-web-generation.v1" ||
		manifest.App.SHA256 != surfaceV2TestSHA256(set.App) ||
		manifest.Loader.SHA256 != surfaceV2TestSHA256(set.Loader) ||
		manifest.TextRuntime == nil || manifest.TextRuntime.SHA256 != surfaceV2TestSHA256(set.TextRuntime) {
		t.Fatalf("Web generation manifest = %#v", manifest)
	}
}

func TestSurfaceV2HandshakeLinksVerifiedTrustedNativeObjectsAndArchivesLinuxX64(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	cc, err := exec.LookPath("cc")
	if err != nil {
		t.Skip("cc is required for trusted native archive integration coverage")
	}
	ar, err := exec.LookPath("ar")
	if err != nil {
		t.Skip("ar is required for trusted native archive integration coverage")
	}

	dir := t.TempDir()
	installSurfaceV2TestModule(t, dir)
	src := filepath.Join(dir, "surface_v2_handshake.tetra")
	nativeSource := filepath.Join(dir, "surface_v2_native.c")
	nativeObject := filepath.Join(dir, "surface_v2_native.o")
	nativeArchive := filepath.Join(dir, "libsurface_v2_native.a")
	license := filepath.Join(dir, "LICENSE")
	if err := os.WriteFile(src, []byte(surfaceV2HandshakeProgram), 0o644); err != nil {
		t.Fatalf("write source: %v", err)
	}
	nativeSourceRaw := []byte(strings.Join([]string{
		"int __tetra_surface_v2_abi_version(void) { return 2; }",
		"int __tetra_surface_v2_text_capabilities(void) { return 0; }",
		"",
	}, "\n"))
	licenseRaw := []byte("Apache-2.0 trusted native test fixture\n")
	if err := os.WriteFile(nativeSource, nativeSourceRaw, 0o644); err != nil {
		t.Fatalf("write native source: %v", err)
	}
	if err := os.WriteFile(license, licenseRaw, 0o644); err != nil {
		t.Fatalf("write native license: %v", err)
	}
	cmd := exec.Command(
		cc,
		"-c",
		"-O2",
		"-ffreestanding",
		"-fno-pic",
		"-fno-stack-protector",
		"-o",
		nativeObject,
		nativeSource,
	)
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("compile native runtime: %v\n%s", err, output)
	}
	cmd = exec.Command(ar, "rcs", nativeArchive, nativeObject)
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("archive native runtime: %v\n%s", err, output)
	}
	objectRaw, err := os.ReadFile(nativeObject)
	if err != nil {
		t.Fatal(err)
	}
	archiveRaw, err := os.ReadFile(nativeArchive)
	if err != nil {
		t.Fatal(err)
	}
	for _, artifact := range []struct {
		name string
		kind string
		path string
		raw  []byte
	}{
		{name: "object", kind: "elf-object", path: nativeObject, raw: objectRaw},
		{name: "archive", kind: "ar-archive", path: nativeArchive, raw: archiveRaw},
	} {
		t.Run(artifact.name, func(t *testing.T) {
			manifest := map[string]any{
				"schema": "tetra.trusted-native-runtime.v1",
				"id":     "surface-v2-native-integration-" + artifact.name,
				"target": "linux-x64",
				"abi":    "tetra.surface.runtime.v2",
				"artifact": map[string]any{
					"kind": artifact.kind, "path": filepath.Base(artifact.path),
					"sha256": surfaceV2TestSHA256(artifact.raw),
				},
				"boundary": map[string]any{
					"pointer_ownership": "caller-owned", "borrow_duration": "until-return",
					"callbacks": "forbidden", "thread": "ui-thread-only",
				},
				"symbols": []map[string]any{
					{"name": "__tetra_surface_v2_abi_version", "param_slots": 0, "return_slots": 1},
					{
						"name":         "__tetra_surface_v2_text_capabilities",
						"param_slots":  0,
						"return_slots": 1,
					},
				},
				"dependencies": []map[string]any{{
					"name": "surface-v2-native-integration", "version": "1.0.0",
					"source_path": filepath.Base(
						nativeSource,
					), "source_sha256": surfaceV2TestSHA256(nativeSourceRaw),
					"license": "Apache-2.0", "license_path": filepath.Base(license),
					"license_sha256": surfaceV2TestSHA256(licenseRaw),
					"build": map[string]any{
						"toolchain": "cc",
						"flags": []string{
							"-O2",
							"-ffreestanding",
							"-fno-pic",
							"-fno-stack-protector",
						},
					},
				}},
				"sbom": map[string]any{
					"format":    "spdx-2.3-json-input",
					"namespace": "https://tetra.dev/sbom/surface-v2-native-integration/1.0.0",
					"components": []map[string]any{{
						"name": "surface-v2-native-integration", "version": "1.0.0",
						"sha256": surfaceV2TestSHA256(nativeSourceRaw), "license": "Apache-2.0",
					}},
				},
			}
			manifestRaw, err := json.MarshalIndent(manifest, "", "  ")
			if err != nil {
				t.Fatal(err)
			}
			manifestPath := filepath.Join(dir, "trusted-native-runtime-"+artifact.name+".json")
			if err := os.WriteFile(manifestPath, append(manifestRaw, '\n'), 0o644); err != nil {
				t.Fatal(err)
			}
			out := filepath.Join(dir, "surface-v2-native-"+artifact.name)
			if _, err := BuildFileWithStatsOpt(
				src,
				out,
				"linux-x64",
				BuildOptions{
					Jobs: 1,
					UnsafeTrustedRuntimeBundleManifestPathForTesting: manifestPath,
				},
			); err != nil {
				t.Fatalf("build with trusted native %s: %v", artifact.name, err)
			}
			stdout, exitCode := runBinary(t, out)
			if stdout != "" || exitCode != 2 {
				t.Fatalf(
					"trusted native handshake = stdout %q exit %d, want empty/2",
					stdout,
					exitCode,
				)
			}
		})
	}
}

func TestSurfaceV2RejectsUnknownCompilerOwnedTrustedRuntimeBundleID(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("linux/amd64 only")
	}
	dir := t.TempDir()
	installSurfaceV2TestModule(t, dir)
	src := filepath.Join(dir, "surface_v2_handshake.tetra")
	out := filepath.Join(dir, "surface-v2-handshake")
	if err := os.WriteFile(src, []byte(surfaceV2HandshakeProgram), 0o644); err != nil {
		t.Fatalf("write source: %v", err)
	}
	_, err := BuildFileWithStatsOpt(src, out, "linux-x64", BuildOptions{
		Jobs:                   1,
		TrustedRuntimeBundleID: "filesystem:/tmp/untrusted.json",
	})
	if err == nil ||
		!strings.Contains(err.Error(), "unknown compiler-owned trusted runtime bundle") {
		t.Fatalf("unknown trusted runtime bundle error = %v", err)
	}
}

const surfaceTestCore = "../packages/tetra-surface/lib/core"

func installSurfaceV2TestModule(t *testing.T, root string) {
	t.Helper()
	coreDir := filepath.Join(root, "lib", "core")
	if err := os.MkdirAll(coreDir, 0o755); err != nil {
		t.Fatalf("create core module path: %v", err)
	}
	assetsRaw, err := os.ReadFile(filepath.Join("..", "lib", "core", "assets.tetra"))
	if err != nil {
		t.Fatalf("read Surface asset module: %v", err)
	}
	if err := os.WriteFile(filepath.Join(coreDir, "assets.tetra"), assetsRaw, 0o644); err != nil {
		t.Fatalf("write Surface asset module: %v", err)
	}
	dir := filepath.Join(root, "lib", "core", "surface")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("create Surface module path: %v", err)
	}
	for _, name := range []string{"surface.tetra", "text.tetra"} {
		raw, err := os.ReadFile(filepath.Join(surfaceTestCore, "surface", name))
		if err != nil {
			t.Fatalf("read Surface module %s: %v", name, err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), raw, 0o644); err != nil {
			t.Fatalf("write Surface module %s: %v", name, err)
		}
	}
	partsDir := filepath.Join(dir, "text.parts")
	if err := os.MkdirAll(partsDir, 0o755); err != nil {
		t.Fatalf("create Surface text parts path: %v", err)
	}
	for _, name := range []string{"bidi_linebreak.tetra", "grapheme_data.tetra"} {
		raw, err := os.ReadFile(filepath.Join(surfaceTestCore, "surface", "text.parts", name))
		if err != nil {
			t.Fatalf("read Surface text part %s: %v", name, err)
		}
		if err := os.WriteFile(filepath.Join(partsDir, name), raw, 0o644); err != nil {
			t.Fatalf("write Surface text part %s: %v", name, err)
		}
	}
}

func installSurfaceV2RendererTestModules(t *testing.T, root string) {
	t.Helper()
	coreDir := filepath.Join(root, "lib", "core")
	for _, name := range []string{"surface_renderer.tetra", "surface_frame.tetra"} {
		raw, err := os.ReadFile(filepath.Join(surfaceTestCore, name))
		if err != nil {
			t.Fatalf("read Surface renderer module %s: %v", name, err)
		}
		if err := os.WriteFile(filepath.Join(coreDir, name), raw, 0o644); err != nil {
			t.Fatalf("write Surface renderer module %s: %v", name, err)
		}
	}
	sceneDir := filepath.Join(coreDir, "surface")
	sceneRaw, err := os.ReadFile(filepath.Join(surfaceTestCore, "surface", "scene.tetra"))
	if err != nil {
		t.Fatalf("read Surface scene module: %v", err)
	}
	if err := os.WriteFile(filepath.Join(sceneDir, "scene.tetra"), sceneRaw, 0o644); err != nil {
		t.Fatalf("write Surface scene module: %v", err)
	}
	parts, err := os.ReadDir(filepath.Join(surfaceTestCore, "surface", "scene.parts"))
	if err != nil {
		t.Fatalf("read Surface scene parts: %v", err)
	}
	partsDir := filepath.Join(sceneDir, "scene.parts")
	if err := os.MkdirAll(partsDir, 0o755); err != nil {
		t.Fatalf("create Surface scene parts path: %v", err)
	}
	for _, part := range parts {
		if part.IsDir() || filepath.Ext(part.Name()) != ".tetra" {
			continue
		}
		raw, err := os.ReadFile(
			filepath.Join(surfaceTestCore, "surface", "scene.parts", part.Name()),
		)
		if err != nil {
			t.Fatalf("read Surface scene part %s: %v", part.Name(), err)
		}
		if err := os.WriteFile(filepath.Join(partsDir, part.Name()), raw, 0o644); err != nil {
			t.Fatalf("write Surface scene part %s: %v", part.Name(), err)
		}
	}
}

func installSurfaceV2PresenterTestModules(t *testing.T, root string) {
	t.Helper()
	coreDir := filepath.Join(root, "lib", "core")
	for _, name := range []string{
		"surface_presenter_v2.tetra",
		"surface_host_v2.tetra",
		"surface_host_runtime_v2.tetra",
	} {
		raw, err := os.ReadFile(filepath.Join(surfaceTestCore, name))
		if err != nil {
			t.Fatalf("read Surface presenter module %s: %v", name, err)
		}
		if err := os.WriteFile(filepath.Join(coreDir, name), raw, 0o644); err != nil {
			t.Fatalf("write Surface presenter module %s: %v", name, err)
		}
	}
}

func surfaceV2TestSHA256(raw []byte) string {
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}
