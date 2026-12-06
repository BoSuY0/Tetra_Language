package compiler_test

import "testing"

func TestSurfaceVulkanPresenterDispatchesOneCanonicalRendererIntoTheMapping(t *testing.T) {
	t.Parallel()
	src := `module app.main
import lib.core.scene as scene
import lib.core.surface_frame as frame
import lib.core.surface_renderer as cpu
import lib.core.surface_gpu as gpu
import lib.core.surface_presenter_vulkan_v2 as presenter

func main() -> Int
uses alloc, mem, surface:
    var empty_entries: []i32 = core.make_i32(0)
    var empty_pixels: []u8 = core.make_u8(0)
    let resources: cpu.FrameResources = cpu.glyph_mask_table(empty_entries, empty_pixels, 0)

    var command_words: []i32 = core.make_i32(512)
    var span_words: []i32 = core.make_i32(16)
    var list: scene.DisplayList = scene.display_list_init(command_words, span_words)
    if scene.display_list_begin(list, 201) != scene.error_ok() || scene.display_list_append(list, scene.display_op_fill_rect(), scene.ref_none(), 0, 0, 256, 256, 10, 20, 30, 255) != scene.error_ok() || scene.display_list_commit(list) != scene.error_ok():
        return 1
    var tile_words: []i32 = core.make_i32(16)
    var plan: frame.FramePlan = frame.init(tile_words)
    if frame.begin(plan, 201, 4, 4, 64) != scene.error_ok() || frame.mark_rect(plan, 0, 0, 256, 256, 4, 4, 64) != scene.error_ok() || frame.commit(plan, 201, 4, 4, 64) != scene.error_ok():
        return 2

    var device: []i32 = core.make_i32(4)
    if core.surface_v2_vulkan_device_create(device) != gpu.status_ok():
        return 3
    var pixels: []u8 = core.make_u8(256)
    var words: []i32 = core.make_i32(64)
    var scratch: []u8 = core.make_u8(4096)
    var clips: []i32 = core.make_i32(97)
    var target: cpu.CpuSurface = cpu.init_packed(pixels, words, scratch, clips, 4, 4, 16)
    var command_scratch: []i32 = core.make_i32(4096)
    var resource_packet: []i32 = core.make_i32(4096)
    var backend: []i32 = core.make_i32(1)
    let supported_status: Int = presenter.render_mapping_vulkan_or_cpu(true, device, target, list, resources, plan, 64, command_scratch, resource_packet, backend)
    if supported_status != scene.error_ok():
        let _destroy_supported: Int = core.surface_v2_vulkan_device_destroy(device)
        return 4
    if backend[0] != presenter.backend_vulkan():
        let _destroy_supported_backend: Int = core.surface_v2_vulkan_device_destroy(device)
        return 15 + backend[0]
    var pixel: Int = 0
    while pixel < 16:
        if words[pixel] != cpu.packed_opaque_bgra(10, 20, 30):
            let _destroy_supported_pixel: Int = core.surface_v2_vulkan_device_destroy(device)
            return 5
        pixel = pixel + 1

    // Five radius-sixty-four shadows exceed the bounded Vulkan mask contract.
    // The same committed commands are valid for CPU and must render into the
    // existing mapping rather than producing a blank or stale frame.
    var shadow_payload: []i32 = core.make_i32(15)
    shadow_payload[0] = 192
    shadow_payload[1] = 192
    shadow_payload[2] = 128
    shadow_payload[3] = 128
    shadow_payload[4] = scene.display_pack_rgba(30, 80, 130, 220)
    shadow_payload[5] = 0
    shadow_payload[6] = 0
    shadow_payload[7] = 4096
    shadow_payload[8] = 0
    shadow_payload[9] = 2
    shadow_payload[10] = 255
    shadow_payload[11] = 64
    shadow_payload[12] = 64
    shadow_payload[13] = 64
    shadow_payload[14] = 64
    if scene.display_list_begin(list, 202) != scene.error_ok():
        let _destroy_shadow_authoring: Int = core.surface_v2_vulkan_device_destroy(device)
        return 6
    var shadow_command: Int = 0
    while shadow_command < 5:
        if scene.display_list_append_words(list, scene.display_op_shadow_rrect(), scene.ref_none(), shadow_payload) != scene.error_ok():
            let _destroy_shadow_append: Int = core.surface_v2_vulkan_device_destroy(device)
            return 70 + shadow_command
        shadow_command = shadow_command + 1
    if scene.display_list_commit(list) != scene.error_ok():
        let _destroy_shadow_commit: Int = core.surface_v2_vulkan_device_destroy(device)
        return 80
    if frame.begin(plan, 202, 8, 8, 64) != scene.error_ok() || frame.mark_rect(plan, 0, 0, 512, 512, 8, 8, 64) != scene.error_ok() || frame.commit(plan, 202, 8, 8, 64) != scene.error_ok():
        let _destroy_shadow_plan: Int = core.surface_v2_vulkan_device_destroy(device)
        return 7
    var fallback_pixels: []u8 = core.make_u8(256)
    var fallback_words: []i32 = core.make_i32(64)
    var fallback_target: cpu.CpuSurface = cpu.init_packed(fallback_pixels, fallback_words, scratch, clips, 8, 8, 32)
    var reference_pixels: []u8 = core.make_u8(256)
    var reference_words: []i32 = core.make_i32(64)
    var reference_scratch: []u8 = core.make_u8(4096)
    var reference_clips: []i32 = core.make_i32(97)
    var reference_target: cpu.CpuSurface = cpu.init_packed(reference_pixels, reference_words, reference_scratch, reference_clips, 8, 8, 32)
    if cpu.render_damage_at_scale(reference_target, list, resources, plan, 64) != scene.error_ok():
        let _destroy_shadow_reference: Int = core.surface_v2_vulkan_device_destroy(device)
        return 8
    backend[0] = 99
    if presenter.render_mapping_vulkan_or_cpu(true, device, fallback_target, list, resources, plan, 64, command_scratch, resource_packet, backend) != scene.error_ok() || backend[0] != presenter.backend_cpu():
        let _destroy_shadow_fallback: Int = core.surface_v2_vulkan_device_destroy(device)
        return 9
    pixel = 0
    while pixel < 256:
        if fallback_pixels[pixel] != reference_pixels[pixel]:
            let _destroy_shadow_mismatch: Int = core.surface_v2_vulkan_device_destroy(device)
            return 10
        pixel = pixel + 1

    // Invalid canonical input must not be converted into a CPU success and
    // may not mutate the caller-owned mapping.
    if scene.display_list_begin(list, 203) != scene.error_ok() || scene.display_list_commit(list) != scene.error_ok():
        let _destroy_empty_authoring: Int = core.surface_v2_vulkan_device_destroy(device)
        return 11
    if frame.begin(plan, 203, 4, 4, 64) != scene.error_ok() || frame.mark_rect(plan, 0, 0, 256, 256, 4, 4, 64) != scene.error_ok() || frame.commit(plan, 203, 4, 4, 64) != scene.error_ok():
        let _destroy_empty_plan: Int = core.surface_v2_vulkan_device_destroy(device)
        return 12
    var invalid_pixels: []u8 = core.make_u8(64)
    var invalid_words: []i32 = core.make_i32(16)
    invalid_words[0] = 305419896
    var invalid_target: cpu.CpuSurface = cpu.init_packed(invalid_pixels, invalid_words, scratch, clips, 4, 4, 16)
    if presenter.render_mapping_vulkan_or_cpu(true, device, invalid_target, list, resources, plan, 64, command_scratch, resource_packet, backend) != scene.error_invalid() || invalid_words[0] != 305419896:
        let _destroy_invalid: Int = core.surface_v2_vulkan_device_destroy(device)
        return 13

    // A measured promotion probe must compare the real Vulkan pixels against
    // a fresh canonical CPU rerender before the policy can retain the device.
    if scene.display_list_begin(list, 204) != scene.error_ok() || scene.display_list_append(list, scene.display_op_fill_rect(), scene.ref_none(), 0, 0, 256, 256, 90, 70, 50, 255) != scene.error_ok() || scene.display_list_commit(list) != scene.error_ok():
        let _destroy_probe_authoring: Int = core.surface_v2_vulkan_device_destroy(device)
        return 16
    if frame.begin(plan, 204, 4, 4, 2) != scene.error_ok() || frame.mark_rect(plan, 128, 128, 128, 128, 4, 4, 2) != scene.error_ok() || frame.commit(plan, 204, 4, 4, 2) != scene.error_ok():
        let _destroy_probe_plan: Int = core.surface_v2_vulkan_device_destroy(device)
        return 19
    var probe_pixels: []u8 = core.make_u8(64)
    var probe_words: []i32 = core.make_i32(16)
    probe_words[0] = 305419896
    var probe_target: cpu.CpuSurface = cpu.init_packed(probe_pixels, probe_words, scratch, clips, 4, 4, 16)
    let probe_gpu_us: Int = presenter.render_verified_probe_mapping(device, probe_target, list, resources, plan, 64, command_scratch, resource_packet)
    if probe_gpu_us < 0:
        let _destroy_probe_render: Int = core.surface_v2_vulkan_device_destroy(device)
        return 17
    pixel = 0
    while pixel < 16:
        if probe_words[pixel] != cpu.packed_opaque_bgra(90, 70, 50):
            let _destroy_probe_pixel: Int = core.surface_v2_vulkan_device_destroy(device)
            return 20
        pixel = pixel + 1
    if core.surface_v2_vulkan_device_destroy(device) != gpu.status_ok():
        return 14
    return 42
`
	stdout, exitCode := buildAndRunSurfaceSceneOnArena(t, src)
	if stdout != "" || exitCode != 42 {
		t.Fatalf("Vulkan presenter dispatch contract mismatch: stdout=%q exit=%d", stdout, exitCode)
	}
}

func TestSurfaceVulkanPresenterFallsBackToExactCPUForAffineBlurredShadow(t *testing.T) {
	t.Parallel()
	src := `module app.main
import lib.core.scene as scene
import lib.core.surface_frame as frame
import lib.core.surface_renderer as cpu
import lib.core.surface_gpu as gpu
import lib.core.surface_presenter_vulkan_v2 as presenter

func main() -> Int
uses alloc, mem, surface:
    var command_words: []i32 = core.make_i32(256)
    var span_words: []i32 = core.make_i32(16)
    var list: scene.DisplayList = scene.display_list_init(command_words, span_words)
    var transform_payload: []i32 = core.make_i32(6)
    transform_payload[0] = 65536
    transform_payload[2] = 32768
    transform_payload[3] = 65536
    var shadow_payload: []i32 = core.make_i32(15)
    shadow_payload[0] = 64
    shadow_payload[1] = 64
    shadow_payload[2] = 128
    shadow_payload[3] = 128
    shadow_payload[4] = scene.display_pack_rgba(25, 65, 105, 210)
    shadow_payload[5] = 64
    shadow_payload[6] = -64
    shadow_payload[7] = 128
    shadow_payload[8] = 64
    shadow_payload[9] = 2
    shadow_payload[10] = 180
    shadow_payload[11] = 64
    shadow_payload[12] = 128
    shadow_payload[13] = 64
    var empty_payload: []i32 = core.make_i32(0)
    if scene.display_list_begin(list, 205) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_save(), scene.ref_none(), empty_payload) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_transform(), scene.ref_none(), transform_payload) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_shadow_rrect(), scene.ref_none(), shadow_payload) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_restore(), scene.ref_none(), empty_payload) != scene.error_ok() || scene.display_list_commit(list) != scene.error_ok():
        return 1

    var tile_words: []i32 = core.make_i32(16)
    var plan: frame.FramePlan = frame.init(tile_words)
    if frame.begin(plan, 205, 4, 4, 64) != scene.error_ok() || frame.mark_rect(plan, 0, 0, 256, 256, 4, 4, 64) != scene.error_ok() || frame.commit(plan, 205, 4, 4, 64) != scene.error_ok():
        return 2
    var empty_entries: []i32 = core.make_i32(0)
    var empty_pixels: []u8 = core.make_u8(0)
    let resources: cpu.FrameResources = cpu.glyph_mask_table(empty_entries, empty_pixels, 0)
    var reference_pixels: []u8 = core.make_u8(64)
    var reference_words: []i32 = core.make_i32(16)
    var reference_scratch: []u8 = core.make_u8(4096)
    var reference_clips: []i32 = core.make_i32(97)
    var reference_target: cpu.CpuSurface = cpu.init_packed(reference_pixels, reference_words, reference_scratch, reference_clips, 4, 4, 16)
    if cpu.render_damage_at_scale(reference_target, list, resources, plan, 64) != scene.error_ok():
        return 3

    var device: []i32 = core.make_i32(4)
    if core.surface_v2_vulkan_device_create(device) != gpu.status_ok():
        return 4
    var fallback_pixels: []u8 = core.make_u8(64)
    var fallback_words: []i32 = core.make_i32(16)
    var fallback_scratch: []u8 = core.make_u8(4096)
    var fallback_clips: []i32 = core.make_i32(97)
    var fallback_target: cpu.CpuSurface = cpu.init_packed(fallback_pixels, fallback_words, fallback_scratch, fallback_clips, 4, 4, 16)
    var command_scratch: []i32 = core.make_i32(4096)
    var resource_packet: []i32 = core.make_i32(4096)
    var backend: []i32 = core.make_i32(1)
    backend[0] = 99
    if presenter.render_mapping_vulkan_or_cpu(true, device, fallback_target, list, resources, plan, 64, command_scratch, resource_packet, backend) != scene.error_ok() || backend[0] != presenter.backend_cpu():
        let _destroy_fallback: Int = core.surface_v2_vulkan_device_destroy(device)
        return 5
    var pixel: Int = 0
    var nonzero: Bool = false
    while pixel < 64:
        if fallback_pixels[pixel] != reference_pixels[pixel]:
            let _destroy_mismatch: Int = core.surface_v2_vulkan_device_destroy(device)
            return 6
        if fallback_pixels[pixel] != 0:
            nonzero = true
        pixel = pixel + 1
    if !nonzero:
        let _destroy_blank: Int = core.surface_v2_vulkan_device_destroy(device)
        return 7
    if core.surface_v2_vulkan_device_destroy(device) != gpu.status_ok():
        return 8
    return 42
`
	stdout, exitCode := buildAndRunSurfaceSceneOnArena(t, src)
	if stdout != "" || exitCode != 42 {
		t.Fatalf("Vulkan presenter affine-blurred-shadow CPU fallback mismatch: stdout=%q exit=%d", stdout, exitCode)
	}
}
