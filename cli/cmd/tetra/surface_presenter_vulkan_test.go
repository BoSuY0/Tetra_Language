package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"tetra_language/compiler"
)

func TestSurfacePresenterVulkanV2PresentsIntoOneRealWaylandLease(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" || os.Getenv("WAYLAND_DISPLAY") == "" || os.Getenv("XDG_RUNTIME_DIR") == "" {
		t.Skip("real Linux Wayland target unavailable")
	}
	repoRoot, err := findRepoRoot()
	if err != nil {
		t.Fatal(err)
	}
	tmp := t.TempDir()
	sourcePath := filepath.Join(tmp, "app", "main.tetra")
	binaryPath := filepath.Join(tmp, "presenter-vulkan")
	const source = `module app.main
import lib.core.scene as scene
import lib.core.surface_frame as frame
import lib.core.surface_renderer as cpu
import lib.core.surface_gpu as gpu
import lib.core.surface_host_runtime_v2 as host
import lib.core.surface_presenter_vulkan_v2 as presenter
import lib.core.surface as surface

func main() -> Int
uses alloc, capability, mem, surface:
    var command_words: []i32 = core.make_i32(512)
    var span_words: []i32 = core.make_i32(16)
    var list: scene.DisplayList = scene.display_list_init(command_words, span_words)
    var shadow_payload: []i32 = core.make_i32(15)
    shadow_payload[0] = 12 * 64
    shadow_payload[1] = 12 * 64
    shadow_payload[2] = 8 * 64
    shadow_payload[3] = 8 * 64
    shadow_payload[4] = scene.display_pack_rgba(30, 80, 130, 220)
    shadow_payload[5] = 0
    shadow_payload[6] = 0
    shadow_payload[7] = 64 * 64
    shadow_payload[8] = 0
    shadow_payload[9] = 2
    shadow_payload[10] = 255
    shadow_payload[11] = 4 * 64
    shadow_payload[12] = 4 * 64
    shadow_payload[13] = 4 * 64
    shadow_payload[14] = 4 * 64
    if scene.display_list_begin(list, 301) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_shadow_rrect(), scene.ref_none(), shadow_payload) != scene.error_ok() || scene.display_list_commit(list) != scene.error_ok():
        return 1
    var tile_words: []i32 = core.make_i32(16)
    var plan: frame.FramePlan = frame.init(tile_words)
    if frame.begin(plan, 301, 32, 32, 64) != scene.error_ok() || frame.mark_rect(plan, 0, 0, 32 * 64, 32 * 64, 32, 32, 64) != scene.error_ok() || frame.commit(plan, 301, 32, 32, 64) != scene.error_ok():
        return 2
    var empty_words: []i32 = core.make_i32(0)
    var empty_bytes: []u8 = core.make_u8(0)
    let resources: cpu.FrameResources = cpu.frame_resources(empty_words, empty_bytes, 0, empty_words, empty_bytes, 0)

    var spec_words: []i32 = core.make_i32(16)
    var handle_words: []i32 = core.make_i32(1)
    if host.window_create_configured(spec_words, handle_words, 32 * 64, 32 * 64, 64, 0, 0, "Surface 2 Vulkan") != scene.error_ok():
        return 3
    let handle: Int = handle_words[0]
    var device: []i32 = core.make_i32(4)
    if core.surface_v2_vulkan_device_create(device) != gpu.status_ok():
        let _destroy_device_window: Int = host.window_destroy(handle)
        return 4

    var hashes: []i32 = core.make_i32(24)
    var runtime_metrics: []i32 = core.make_i32(8)
    runtime_metrics[0] = 5
    var allocation_before: []i32 = core.make_i32(4)
    var allocation_after: []i32 = core.make_i32(4)
    if surface.allocation_snapshot(allocation_before) != surface.text_status_ok():
        let _destroy_snapshot_device: Int = core.surface_v2_vulkan_device_destroy(device)
        let _destroy_snapshot_window: Int = host.window_destroy(handle)
        return 5
    var scratch: []u8 = core.make_u8(8192)
    var clips: []i32 = core.make_i32(97)
    var display_storage: []u8 = core.make_u8(8192)
    var resource_storage: []u8 = core.make_u8(64)
    var damage_storage: []u8 = core.make_u8(128)
    var metrics_storage: []u8 = core.make_u8(48)
    var packet_storage: []u8 = core.make_u8(16384)
    var lease_words: []i32 = core.make_i32(6)
    var gpu_command_scratch: []i32 = core.make_i32(4096)
    var gpu_resource_packet: []i32 = core.make_i32(4096)
    var backend: []i32 = core.make_i32(1)
    let present_status: Int = presenter.render_and_present_vulkan(handle, 32 * 64, 32 * 64, 64, 301, list, resources, plan, hashes, runtime_metrics, allocation_before, allocation_after, device, gpu_command_scratch, gpu_resource_packet, backend, scratch, clips, display_storage, resource_storage, damage_storage, metrics_storage, packet_storage, lease_words)
    if present_status != scene.error_ok() || backend[0] != presenter.backend_vulkan():
        let _destroy_present_device: Int = core.surface_v2_vulkan_device_destroy(device)
        let _destroy_present_window: Int = host.window_destroy(handle)
        return 6
    var present_metrics: []i32 = core.make_i32(host.window_metrics_word_count())
    if host.metrics(handle, host.metrics_window(), present_metrics) != scene.error_ok() ||
       present_metrics[8] != 1:
        return 19

    // The window uses the Host's Vulkan device. Check the exact packet size
    // and dispatch count on the test device with a separate offscreen call.
    var packed_words: Int = 0
    let packed: Int = gpu.pack_display_list_vulkan(
        list, resources, gpu_command_scratch, gpu_resource_packet, 32, 32, packed_words
    )
    if packed != gpu.status_ok():
        return 19
    var pixels: []i32 = core.make_i32(32 * 32)
    let commands = gpu_command_scratch.prefix(packed_words)
    if core.surface_v2_vulkan_fill_bgra_batch(device, commands, pixels) != gpu.status_ok():
        return 19
    var stats: []i32 = core.make_i32(5)
    if core.surface_v2_vulkan_stats(device, stats) != gpu.status_ok() || stats[1] != 1 || stats[4] != (15 + 32 * 32 * 2) * 4:
        let _destroy_stats_device: Int = core.surface_v2_vulkan_device_destroy(device)
        let _destroy_stats_window: Int = host.window_destroy(handle)
        return 7

    // An undamaged frame uses the CPU lease path. Invalid timing data must
    // cancel the acquired lease and keep the previous frame visible.
    if scene.display_list_begin(list, 302) != scene.error_ok() ||
       scene.display_list_commit(list) != scene.error_ok() ||
       frame.begin(plan, 302, 32, 32, 64) != scene.error_ok() ||
       frame.commit(plan, 302, 32, 32, 64) != scene.error_ok():
        let _destroy_invalid_authoring_device: Int = core.surface_v2_vulkan_device_destroy(device)
        let _destroy_invalid_authoring_window: Int = host.window_destroy(handle)
        return 13
    runtime_metrics[1] = -1
    lease_words[0] = 0
    var invalid_backend: []i32 = core.make_i32(1)
    let invalid_status: Int = presenter.render_and_present_vulkan(
        handle, 32 * 64, 32 * 64, 64, 302, list, resources, plan, hashes, runtime_metrics,
        allocation_before, allocation_after, device, gpu_command_scratch, gpu_resource_packet,
        invalid_backend, scratch, clips, display_storage, resource_storage, damage_storage,
        metrics_storage, packet_storage, lease_words
    )
    if invalid_status != scene.error_invalid():
        let _destroy_invalid_device: Int = core.surface_v2_vulkan_device_destroy(device)
        let _destroy_invalid_window: Int = host.window_destroy(handle)
        return 20 + invalid_status
    runtime_metrics[1] = 0
    if invalid_backend[0] != presenter.backend_none() || lease_words[0] <= 0 ||
       host.cancel_frame(handle, lease_words[0]) != scene.error_state():
        let _destroy_invalid_backend_device: Int = core.surface_v2_vulkan_device_destroy(device)
        let _destroy_invalid_backend_window: Int = host.window_destroy(handle)
        return 30 + invalid_backend[0]
    if host.metrics(handle, host.metrics_window(), present_metrics) != scene.error_ok() ||
       present_metrics[8] != 1:
        return 39

    // Five radius-sixty-four shadows are valid CPU effects but exceed the
    // bounded Vulkan mask contract. They must present through a fresh
    // lease without adding a GPU dispatch.
    shadow_payload[7] = 4096
    if scene.display_list_begin(list, 303) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_shadow_rrect(), scene.ref_none(), shadow_payload) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_shadow_rrect(), scene.ref_none(), shadow_payload) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_shadow_rrect(), scene.ref_none(), shadow_payload) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_shadow_rrect(), scene.ref_none(), shadow_payload) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_shadow_rrect(), scene.ref_none(), shadow_payload) != scene.error_ok() || scene.display_list_commit(list) != scene.error_ok() || frame.begin(plan, 303, 32, 32, 64) != scene.error_ok() || frame.mark_rect(plan, 0, 0, 32 * 64, 32 * 64, 32, 32, 64) != scene.error_ok() || frame.commit(plan, 303, 32, 32, 64) != scene.error_ok():
        let _destroy_fallback_authoring_device: Int = core.surface_v2_vulkan_device_destroy(device)
        let _destroy_fallback_authoring_window: Int = host.window_destroy(handle)
        return 10
    if surface.allocation_snapshot(allocation_before) != surface.text_status_ok():
        let _destroy_fallback_snapshot_device: Int = core.surface_v2_vulkan_device_destroy(device)
        let _destroy_fallback_snapshot_window: Int = host.window_destroy(handle)
        return 11
    let fallback_status: Int = presenter.render_and_present_vulkan(handle, 32 * 64, 32 * 64, 64, 303, list, resources, plan, hashes, runtime_metrics, allocation_before, allocation_after, device, gpu_command_scratch, gpu_resource_packet, backend, scratch, clips, display_storage, resource_storage, damage_storage, metrics_storage, packet_storage, lease_words)
    if fallback_status != scene.error_ok():
        let _destroy_fallback_device: Int = core.surface_v2_vulkan_device_destroy(device)
        let _destroy_fallback_window: Int = host.window_destroy(handle)
        return 40 + fallback_status
    if backend[0] != presenter.backend_cpu():
        let _destroy_fallback_backend_device: Int = core.surface_v2_vulkan_device_destroy(device)
        let _destroy_fallback_backend_window: Int = host.window_destroy(handle)
        return 50 + backend[0]
    if host.metrics(handle, host.metrics_window(), present_metrics) != scene.error_ok() ||
       present_metrics[8] != 2:
        return 59
    let fallback_stats_status: Int = core.surface_v2_vulkan_stats(device, stats)
    if fallback_stats_status != gpu.status_ok() || stats[1] != 1:
        let _destroy_fallback_stats_device: Int = core.surface_v2_vulkan_device_destroy(device)
        let _destroy_fallback_stats_window: Int = host.window_destroy(handle)
        return 60 + fallback_stats_status
    var events: []i32 = core.make_i32(256)
    var required_words: []i32 = core.make_i32(1)
    var fallback_wait: Int = 0
    while fallback_wait < 4:
        if host.wait_events(events, required_words, 250) != scene.error_ok():
            let _destroy_fallback_wait_device: Int = core.surface_v2_vulkan_device_destroy(device)
            let _destroy_fallback_wait_window: Int = host.window_destroy(handle)
            return 18
        fallback_wait = fallback_wait + 1

    if host.wait_events(events, required_words, 1000) != scene.error_ok():
        let _destroy_wait_device: Int = core.surface_v2_vulkan_device_destroy(device)
        let _destroy_wait_window: Int = host.window_destroy(handle)
        return 8
    let destroy_device_status: Int = core.surface_v2_vulkan_device_destroy(device)
    let destroy_window_status: Int = host.window_destroy(handle)
    if destroy_device_status != gpu.status_ok() || destroy_window_status != scene.error_ok():
        return 9
    return 0
`
	if err := os.MkdirAll(filepath.Dir(sourcePath), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(sourcePath, []byte(source), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := compiler.BuildFileWithStatsOpt(sourcePath, binaryPath, "linux-x64", compiler.BuildOptions{
		DependencyRoots:     []compiler.ModuleRoot{{Root: repoRoot}},
		Jobs:                1,
		MemoryRuntimePolicy: compiler.MemoryRuntimeLegacy,
	}); err != nil {
		t.Fatalf("build Vulkan Host-lease fixture: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, binaryPath)
	cmd.Env = os.Environ()
	if output, err := cmd.CombinedOutput(); err != nil {
		if ctx.Err() != nil {
			t.Fatalf("Vulkan Host-lease fixture timed out: %v", ctx.Err())
		}
		t.Fatalf("run Vulkan Host-lease fixture: %v\n%s", err, output)
	}
}
