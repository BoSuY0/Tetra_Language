package compiler_test

import "testing"

var fixtureVulkanBatchHonorsBoundedDamageDispatch = vulkanFixtures.register(`module app.main
import lib.core.surface_renderer as cpu
import lib.core.surface_gpu as gpu

func main() -> Int
uses alloc, mem, surface:
    var device: []i32 = core.make_i32(32)
    if core.surface_v2_vulkan_device_create(device) != gpu.status_ok():
        return 1
    var packet: []i32 = core.make_i32(14)
    packet[0] = 2
    packet[1] = 2
    packet[2] = 1
    packet[3] = 1
    packet[6] = 2
    packet[7] = 2
    packet[8] = cpu.packed_opaque_bgra(40, 80, 120)
    var pixels: []i32 = core.make_i32(4)
    device[1] = 1 + 8192
    device[2] = 2 + 2 * 8192
    device[3] = 2
    if core.surface_v2_vulkan_fill_bgra_batch(device, packet, pixels) != gpu.status_ok():
        let _destroy_render_failure: Int = core.surface_v2_vulkan_device_destroy(device)
        return 2
    if pixels[0] != 0 || pixels[1] != 0 || pixels[2] != 0 || pixels[3] != cpu.packed_opaque_bgra(40, 80, 120):
        let _destroy_clip_failure: Int = core.surface_v2_vulkan_device_destroy(device)
        return 3
    var tile_packet: []i32 = core.make_i32(14)
    tile_packet[0] = 3
    tile_packet[1] = 1
    tile_packet[2] = 1
    tile_packet[3] = 1
    tile_packet[6] = 3
    tile_packet[7] = 1
    tile_packet[8] = cpu.packed_opaque_bgra(10, 20, 30)
    var tile_pixels: []i32 = core.make_i32(3)
    device[3] = 4
    device[4] = 1
    device[5] = 3
    device[6] = 1
    device[7] = 5
    if core.surface_v2_vulkan_fill_bgra_batch(device, tile_packet, tile_pixels) != gpu.status_ok() || tile_pixels[0] != cpu.packed_opaque_bgra(10, 20, 30) || tile_pixels[1] != 0 || tile_pixels[2] != cpu.packed_opaque_bgra(10, 20, 30):
        let _destroy_tile_failure: Int = core.surface_v2_vulkan_device_destroy(device)
        return 5
    device[3] = 1
    if core.surface_v2_vulkan_device_destroy(device) != gpu.status_ok():
        return 4
    return 42
`)

func TestSurfaceVulkanBatchHonorsBoundedDamageDispatch(t *testing.T) {
	t.Parallel()
	stdout, exitCode := fixtureVulkanBatchHonorsBoundedDamageDispatch.run(t)
	if stdout != "" || exitCode != 42 {
		t.Fatalf("Vulkan bounded damage dispatch mismatch: stdout=%q exit=%d", stdout, exitCode)
	}
}

var fixtureVulkanRendersCanonicalOpaqueFillDisplayListExactlyLikeCPU = vulkanFixtures.register(
	`module app.main
import lib.core.scene as scene
import lib.core.surface_renderer as cpu
import lib.core.surface_gpu as gpu

func main() -> Int
uses alloc, mem, surface:
    var command_words: []i32 = core.make_i32(256)
    var span_words: []i32 = core.make_i32(16)
    var list: scene.DisplayList = scene.display_list_init(command_words, span_words)
    if scene.display_list_begin(list, 71) != scene.error_ok() || scene.display_list_append(list, scene.display_op_fill_rect(), scene.ref_none(), 64, 64, 128, 64, 10, 20, 30, 255) != scene.error_ok() || scene.display_list_append(list, scene.display_op_fill_rect(), scene.ref_none(), 128, 64, 64, 128, 80, 70, 60, 255) != scene.error_ok() || scene.display_list_commit(list) != scene.error_ok():
        return 1

    var cpu_bytes: []u8 = core.make_u8(64)
    var cpu_words: []i32 = core.make_i32(16)
    var cpu_scratch: []u8 = core.make_u8(0)
    var cpu_clips: []i32 = core.make_i32(9)
    var empty_entries: []i32 = core.make_i32(0)
    var empty_pixels: []u8 = core.make_u8(0)
    let resources: cpu.FrameResources = cpu.glyph_mask_table(empty_entries, empty_pixels, 0)
    var cpu_target: cpu.CpuSurface = cpu.init_packed(cpu_bytes, cpu_words, cpu_scratch, cpu_clips, 4, 4, 16)
    if cpu.render(cpu_target, list, resources) != scene.error_ok():
        return 2

    var device: []i32 = core.make_i32(4)
    if core.surface_v2_vulkan_device_create(device) != gpu.status_ok():
        return 3
    var gpu_stats: []i32 = core.make_i32(5)
    var gpu_timing_stats: []i32 = core.make_i32(10)
    var too_small_stats: []i32 = core.make_i32(4)
    if core.surface_v2_vulkan_stats(device, too_small_stats) != gpu.status_invalid():
        let _small_stats_destroy: Int = core.surface_v2_vulkan_device_destroy(device)
        return 14
    let initial_stats_status: Int = core.surface_v2_vulkan_stats(device, gpu_stats)
    if initial_stats_status != gpu.status_ok():
        let _early_destroy: Int = core.surface_v2_vulkan_device_destroy(device)
        return 9
    if gpu_stats[0] != 1 || gpu_stats[1] != 0 || gpu_stats[2] != 0 || gpu_stats[3] != 0 || gpu_stats[4] != 0:
        let _early_stats_destroy: Int = core.surface_v2_vulkan_device_destroy(device)
        return 9
    var result: Int = 0
    var gpu_words: []i32 = core.make_i32(16)
    var gpu_spec: []i32 = core.make_i32(25)
    let render_status: Int = gpu.render_opaque_fill_display_list_vulkan(device, list, gpu_words, gpu_spec, 4, 4)
    if render_status != gpu.status_ok():
        result = 4
    if result == 0:
        let first_stats_status: Int = core.surface_v2_vulkan_stats(device, gpu_stats)
        if first_stats_status != gpu.status_ok() || gpu_stats[0] != 1 || gpu_stats[1] != 1 || gpu_stats[2] != 1 || gpu_stats[3] != 0 || gpu_stats[4] != 168:
            result = 10
    if result == 0:
        let first_timing_status: Int = core.surface_v2_vulkan_stats(device, gpu_timing_stats)
        if first_timing_status != gpu.status_ok() || gpu_timing_stats[5] < 0 || gpu_timing_stats[6] < 0 || gpu_timing_stats[7] < 0 || gpu_timing_stats[8] < 0 || gpu_timing_stats[9] <= 0 || gpu_timing_stats[5] + gpu_timing_stats[6] + gpu_timing_stats[7] + gpu_timing_stats[8] != gpu_timing_stats[9]:
            result = 22
    var pixel: Int = 0
    while result == 0 && pixel < 16:
        if gpu_words[pixel] != cpu_words[pixel]:
            result = 5
        pixel = pixel + 1
    if result == 0 && gpu.render_opaque_fill_display_list_vulkan(device, list, gpu_words, gpu_spec, 4, 4) != gpu.status_ok():
        result = 11
    if result == 0:
        let second_stats_status: Int = core.surface_v2_vulkan_stats(device, gpu_stats)
        if second_stats_status != gpu.status_ok() || gpu_stats[0] != 1 || gpu_stats[1] != 2 || gpu_stats[2] != 1 || gpu_stats[3] != 1 || gpu_stats[4] != 168:
            result = 12

    var large_cpu_bytes: []u8 = core.make_u8(256)
    var large_cpu_words: []i32 = core.make_i32(64)
    var large_cpu_clips: []i32 = core.make_i32(9)
    var large_cpu_target: cpu.CpuSurface = cpu.init_packed(large_cpu_bytes, large_cpu_words, cpu_scratch, large_cpu_clips, 8, 8, 32)
    if result == 0 && cpu.render(large_cpu_target, list, resources) != scene.error_ok():
        result = 15
    var large_gpu_words: []i32 = core.make_i32(64)
    if result == 0 && gpu.render_opaque_fill_display_list_vulkan(device, list, large_gpu_words, gpu_spec, 8, 8) != gpu.status_ok():
        result = 16
    pixel = 0
    while result == 0 && pixel < 64:
        if large_gpu_words[pixel] != large_cpu_words[pixel]:
            result = 17
        pixel = pixel + 1
    if result == 0:
        let grown_stats_status: Int = core.surface_v2_vulkan_stats(device, gpu_stats)
        if grown_stats_status != gpu.status_ok() || gpu_stats[0] != 1 || gpu_stats[1] != 3 || gpu_stats[2] != 2 || gpu_stats[3] != 1 || gpu_stats[4] != 360:
            result = 18

    var clip_words: []i32 = core.make_i32(192)
    var clip_spans: []i32 = core.make_i32(8)
    var clip_list: scene.DisplayList = scene.display_list_init(clip_words, clip_spans)
    if scene.display_list_begin(clip_list, 73) != scene.error_ok() || scene.display_list_append_payload(clip_list, scene.display_op_clip_rect(), scene.ref_none(), 4, 64, 64, 128, 128, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0) != scene.error_ok() || scene.display_list_append(clip_list, scene.display_op_fill_rect(), scene.ref_none(), 0, 0, 256, 256, 90, 40, 20, 255) != scene.error_ok() || scene.display_list_commit(clip_list) != scene.error_ok():
        result = 19
    var clip_cpu_bytes: []u8 = core.make_u8(64)
    var clip_cpu_words: []i32 = core.make_i32(16)
    var clip_cpu_clips: []i32 = core.make_i32(17)
    var clip_cpu_target: cpu.CpuSurface = cpu.init_packed(clip_cpu_bytes, clip_cpu_words, cpu_scratch, clip_cpu_clips, 4, 4, 16)
    if result == 0 && cpu.render(clip_cpu_target, clip_list, resources) != scene.error_ok():
        result = 20
    var clip_gpu_words: []i32 = core.make_i32(16)
    if result == 0 && gpu.render_opaque_fill_display_list_vulkan(device, clip_list, clip_gpu_words, gpu_spec, 4, 4) != gpu.status_ok():
        result = 21
    pixel = 0
    while result == 0 && pixel < 16:
        if clip_gpu_words[pixel] != clip_cpu_words[pixel]:
            result = 22
        pixel = pixel + 1
    if result == 0:
        let clipped_stats_status: Int = core.surface_v2_vulkan_stats(device, gpu_stats)
        if clipped_stats_status != gpu.status_ok() || gpu_stats[0] != 1 || gpu_stats[1] != 4 || gpu_stats[2] != 2 || gpu_stats[3] != 2 || gpu_stats[4] != 360:
            result = 23

    var scoped_words: []i32 = core.make_i32(256)
    var scoped_spans: []i32 = core.make_i32(12)
    var scoped_list: scene.DisplayList = scene.display_list_init(scoped_words, scoped_spans)
    if scene.display_list_begin(scoped_list, 74) != scene.error_ok() || scene.display_list_append_payload(scoped_list, scene.display_op_save(), scene.ref_none(), 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0) != scene.error_ok() || scene.display_list_append_payload(scoped_list, scene.display_op_clip_rect(), scene.ref_none(), 4, 64, 64, 128, 128, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0) != scene.error_ok() || scene.display_list_append(scoped_list, scene.display_op_fill_rect(), scene.ref_none(), 0, 0, 256, 256, 30, 60, 90, 255) != scene.error_ok() || scene.display_list_append_payload(scoped_list, scene.display_op_restore(), scene.ref_none(), 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0) != scene.error_ok() || scene.display_list_append(scoped_list, scene.display_op_fill_rect(), scene.ref_none(), 0, 0, 64, 64, 120, 100, 80, 255) != scene.error_ok() || scene.display_list_commit(scoped_list) != scene.error_ok():
        result = 24
    var scoped_cpu_bytes: []u8 = core.make_u8(64)
    var scoped_cpu_words: []i32 = core.make_i32(16)
    var scoped_cpu_clips: []i32 = core.make_i32(25)
    var scoped_cpu_target: cpu.CpuSurface = cpu.init_packed(scoped_cpu_bytes, scoped_cpu_words, cpu_scratch, scoped_cpu_clips, 4, 4, 16)
    if result == 0 && cpu.render(scoped_cpu_target, scoped_list, resources) != scene.error_ok():
        result = 25
    var scoped_gpu_words: []i32 = core.make_i32(16)
    var scoped_gpu_spec: []i32 = core.make_i32(58)
    if result == 0 && gpu.render_opaque_fill_display_list_vulkan(device, scoped_list, scoped_gpu_words, scoped_gpu_spec, 4, 4) != gpu.status_ok():
        result = 26
    pixel = 0
    while result == 0 && pixel < 16:
        if scoped_gpu_words[pixel] != scoped_cpu_words[pixel]:
            result = 27
        pixel = pixel + 1
    if result == 0:
        let scoped_stats_status: Int = core.surface_v2_vulkan_stats(device, gpu_stats)
        if scoped_stats_status != gpu.status_ok() || gpu_stats[0] != 1 || gpu_stats[1] != 5 || gpu_stats[2] != 2 || gpu_stats[3] != 3 || gpu_stats[4] != 360:
            result = 28

    var deep_words: []i32 = core.make_i32(512)
    var deep_spans: []i32 = core.make_i32(24)
    var deep_list: scene.DisplayList = scene.display_list_init(deep_words, deep_spans)
    if scene.display_list_begin(deep_list, 75) != scene.error_ok():
        result = 29
    var deep_index: Int = 0
    while result == 0 && deep_index < 9:
        if scene.display_list_append_payload(deep_list, scene.display_op_save(), scene.ref_none(), 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0) != scene.error_ok():
            result = 30
        deep_index = deep_index + 1
    while result == 0 && deep_index > 0:
        if scene.display_list_append_payload(deep_list, scene.display_op_restore(), scene.ref_none(), 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0) != scene.error_ok():
            result = 31
        deep_index = deep_index - 1
    if result == 0 && scene.display_list_commit(deep_list) != scene.error_ok():
        result = 32
    var deep_gpu_words: []i32 = core.make_i32(16)
    var deep_gpu_spec: []i32 = core.make_i32(201)
    deep_gpu_words[0] = 610839776
    if result == 0 && (gpu.render_opaque_fill_display_list_vulkan(device, deep_list, deep_gpu_words, deep_gpu_spec, 4, 4) != gpu.status_unsupported() || deep_gpu_words[0] != 610839776):
        result = 33
    if result == 0:
        let deep_stats_status: Int = core.surface_v2_vulkan_stats(device, gpu_stats)
        if deep_stats_status != gpu.status_ok() || gpu_stats[0] != 1 || gpu_stats[1] != 5 || gpu_stats[2] != 2 || gpu_stats[3] != 3 || gpu_stats[4] != 360:
            result = 34

    var translated_words: []i32 = core.make_i32(320)
    var translated_spans: []i32 = core.make_i32(16)
    var translated_list: scene.DisplayList = scene.display_list_init(translated_words, translated_spans)
    if scene.display_list_begin(translated_list, 76) != scene.error_ok() || scene.display_list_append_payload(translated_list, scene.display_op_save(), scene.ref_none(), 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0) != scene.error_ok() || scene.display_list_append_payload(translated_list, scene.display_op_transform(), scene.ref_none(), 6, 65536, 0, 0, 65536, 64, 0, 0, 0, 0, 0, 0, 0, 0, 0) != scene.error_ok() || scene.display_list_append_payload(translated_list, scene.display_op_clip_rect(), scene.ref_none(), 4, 0, 64, 128, 128, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0) != scene.error_ok() || scene.display_list_append(translated_list, scene.display_op_fill_rect(), scene.ref_none(), 0, 0, 128, 256, 25, 75, 125, 255) != scene.error_ok() || scene.display_list_append_payload(translated_list, scene.display_op_restore(), scene.ref_none(), 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0) != scene.error_ok() || scene.display_list_append(translated_list, scene.display_op_fill_rect(), scene.ref_none(), 0, 0, 64, 64, 150, 100, 50, 255) != scene.error_ok() || scene.display_list_commit(translated_list) != scene.error_ok():
        result = 35
    var translated_cpu_bytes: []u8 = core.make_u8(64)
    var translated_cpu_words: []i32 = core.make_i32(16)
    var translated_cpu_clips: []i32 = core.make_i32(33)
    var translated_cpu_target: cpu.CpuSurface = cpu.init_packed(translated_cpu_bytes, translated_cpu_words, cpu_scratch, translated_cpu_clips, 4, 4, 16)
    if result == 0 && cpu.render(translated_cpu_target, translated_list, resources) != scene.error_ok():
        result = 36
    var translated_gpu_words: []i32 = core.make_i32(16)
    var translated_gpu_spec: []i32 = core.make_i32(69)
    if result == 0 && gpu.render_opaque_fill_display_list_vulkan(device, translated_list, translated_gpu_words, translated_gpu_spec, 4, 4) != gpu.status_ok():
        result = 37
    pixel = 0
    while result == 0 && pixel < 16:
        if translated_gpu_words[pixel] != translated_cpu_words[pixel]:
            result = 38
        pixel = pixel + 1
    if result == 0:
        let translated_stats_status: Int = core.surface_v2_vulkan_stats(device, gpu_stats)
        if translated_stats_status != gpu.status_ok() || gpu_stats[0] != 1 || gpu_stats[1] != 6 || gpu_stats[2] != 2 || gpu_stats[3] != 4 || gpu_stats[4] != 360:
            result = 39

    var scaled_words: []i32 = core.make_i32(128)
    var scaled_spans: []i32 = core.make_i32(8)
    var scaled_list: scene.DisplayList = scene.display_list_init(scaled_words, scaled_spans)
    if scene.display_list_begin(scaled_list, 77) != scene.error_ok() || scene.display_list_append_payload(scaled_list, scene.display_op_transform(), scene.ref_none(), 6, 131072, 0, 0, 131072, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0) != scene.error_ok() || scene.display_list_append(scaled_list, scene.display_op_fill_rect(), scene.ref_none(), 0, 0, 64, 64, 200, 100, 50, 255) != scene.error_ok() || scene.display_list_commit(scaled_list) != scene.error_ok():
        result = 40
    var scaled_gpu_words: []i32 = core.make_i32(16)
    var scaled_gpu_spec: []i32 = core.make_i32(25)
    scaled_gpu_words[0] = 324508639
    if result == 0 && (gpu.render_opaque_fill_display_list_vulkan(device, scaled_list, scaled_gpu_words, scaled_gpu_spec, 4, 4) != gpu.status_unsupported() || scaled_gpu_words[0] != 324508639):
        result = 41
    if result == 0:
        let scaled_stats_status: Int = core.surface_v2_vulkan_stats(device, gpu_stats)
        if scaled_stats_status != gpu.status_ok() || gpu_stats[0] != 1 || gpu_stats[1] != 6 || gpu_stats[2] != 2 || gpu_stats[3] != 4 || gpu_stats[4] != 360:
            result = 43

    var rounded_words: []i32 = core.make_i32(128)
    var rounded_spans: []i32 = core.make_i32(8)
    var rounded_list: scene.DisplayList = scene.display_list_init(rounded_words, rounded_spans)
    if scene.display_list_begin(rounded_list, 78) != scene.error_ok() || scene.display_list_append_payload(rounded_list, scene.display_op_fill_rrect(), scene.ref_none(), 13, 0, 0, 256, 256, 1, 40, 80, 120, 255, 64, 64, 64, 64, 0) != scene.error_ok() || scene.display_list_commit(rounded_list) != scene.error_ok():
        result = 44
    var rounded_cpu_bytes: []u8 = core.make_u8(64)
    var rounded_cpu_clips: []i32 = core.make_i32(9)
    var rounded_cpu_target: cpu.CpuSurface = cpu.init(rounded_cpu_bytes, cpu_scratch, rounded_cpu_clips, 4, 4, 16)
    if result == 0 && cpu.render(rounded_cpu_target, rounded_list, resources) != scene.error_ok():
        result = 45
    var rounded_gpu_words: []i32 = core.make_i32(16)
    var rounded_gpu_spec: []i32 = core.make_i32(14)
    if result == 0 && gpu.render_opaque_fill_display_list_vulkan(device, rounded_list, rounded_gpu_words, rounded_gpu_spec, 4, 4) != gpu.status_ok():
        result = 46
    pixel = 0
    while result == 0 && pixel < 16:
        if rounded_gpu_words[pixel] != cpu.resource_byte_word(rounded_cpu_bytes, 0, pixel):
            result = 47
        pixel = pixel + 1
    if result == 0:
        let rounded_stats_status: Int = core.surface_v2_vulkan_stats(device, gpu_stats)
        if rounded_stats_status != gpu.status_ok() || gpu_stats[0] != 1 || gpu_stats[1] != 7 || gpu_stats[2] != 2 || gpu_stats[3] != 5 || gpu_stats[4] != 360:
            result = 48

    var rounded_clip_words: []i32 = core.make_i32(160)
    var rounded_clip_spans: []i32 = core.make_i32(8)
    var rounded_clip_list: scene.DisplayList = scene.display_list_init(rounded_clip_words, rounded_clip_spans)
    if scene.display_list_begin(rounded_clip_list, 79) != scene.error_ok() || scene.display_list_append_payload(rounded_clip_list, scene.display_op_clip_rrect(), scene.ref_none(), 8, 0, 0, 256, 256, 64, 64, 64, 64, 0, 0, 0, 0, 0, 0) != scene.error_ok() || scene.display_list_append(rounded_clip_list, scene.display_op_fill_rect(), scene.ref_none(), 0, 0, 256, 256, 70, 110, 150, 255) != scene.error_ok() || scene.display_list_commit(rounded_clip_list) != scene.error_ok():
        result = 49
    var rounded_clip_cpu_bytes: []u8 = core.make_u8(64)
    var rounded_clip_cpu_clips: []i32 = core.make_i32(17)
    var rounded_clip_cpu_target: cpu.CpuSurface = cpu.init(rounded_clip_cpu_bytes, cpu_scratch, rounded_clip_cpu_clips, 4, 4, 16)
    if result == 0 && cpu.render(rounded_clip_cpu_target, rounded_clip_list, resources) != scene.error_ok():
        result = 50
    var rounded_clip_gpu_words: []i32 = core.make_i32(16)
    var rounded_clip_gpu_spec: []i32 = core.make_i32(25)
    if result == 0 && gpu.render_opaque_fill_display_list_vulkan(device, rounded_clip_list, rounded_clip_gpu_words, rounded_clip_gpu_spec, 4, 4) != gpu.status_ok():
        result = 51
    pixel = 0
    while result == 0 && pixel < 16:
        if rounded_clip_gpu_words[pixel] != cpu.resource_byte_word(rounded_clip_cpu_bytes, 0, pixel):
            result = 52
        pixel = pixel + 1
    if result == 0:
        let rounded_clip_stats_status: Int = core.surface_v2_vulkan_stats(device, gpu_stats)
        if rounded_clip_stats_status != gpu.status_ok() || gpu_stats[0] != 1 || gpu_stats[1] != 8 || gpu_stats[2] != 2 || gpu_stats[3] != 6 || gpu_stats[4] != 360:
            result = 53

    var gradient_words: []i32 = core.make_i32(160)
    var gradient_spans: []i32 = core.make_i32(8)
    var gradient_list: scene.DisplayList = scene.display_list_init(gradient_words, gradient_spans)
    var gradient_payload: []i32 = core.make_i32(18)
    gradient_payload[0] = 2
    gradient_payload[3] = 256
    gradient_payload[4] = 64
    gradient_payload[7] = 256
    gradient_payload[9] = 1677721855
    gradient_payload[11] = 25855
    gradient_payload[12] = 65536
    gradient_payload[13] = 1
    if scene.display_list_begin(gradient_list, 80) != scene.error_ok() || scene.display_list_append_words(gradient_list, scene.display_op_gradient_rrect(), scene.ref_none(), gradient_payload) != scene.error_ok() || scene.display_list_commit(gradient_list) != scene.error_ok():
        result = 54
    var gradient_cpu_bytes: []u8 = core.make_u8(16)
    var gradient_cpu_clips: []i32 = core.make_i32(9)
    var gradient_cpu_target: cpu.CpuSurface = cpu.init(gradient_cpu_bytes, cpu_scratch, gradient_cpu_clips, 4, 1, 16)
    if result == 0 && cpu.render(gradient_cpu_target, gradient_list, resources) != scene.error_ok():
        result = 55
    var gradient_gpu_words: []i32 = core.make_i32(4)
    var gradient_gpu_spec: []i32 = core.make_i32(14)
    if result == 0 && gpu.render_opaque_fill_display_list_vulkan(device, gradient_list, gradient_gpu_words, gradient_gpu_spec, 4, 1) != gpu.status_ok():
        result = 56
    pixel = 0
    while result == 0 && pixel < 4:
        if gradient_gpu_words[pixel] != cpu.resource_byte_word(gradient_cpu_bytes, 0, pixel):
            result = 57
        pixel = pixel + 1
    if result == 0:
        let gradient_stats_status: Int = core.surface_v2_vulkan_stats(device, gpu_stats)
        if gradient_stats_status != gpu.status_ok() || gpu_stats[0] != 1 || gpu_stats[1] != 9 || gpu_stats[2] != 2 || gpu_stats[3] != 7 || gpu_stats[4] != 360:
            result = 58

    var border_words: []i32 = core.make_i32(128)
    var border_spans: []i32 = core.make_i32(8)
    var border_list: scene.DisplayList = scene.display_list_init(border_words, border_spans)
    if scene.display_list_begin(border_list, 81) != scene.error_ok() || scene.display_list_append_payload(border_list, scene.display_op_border_rrect(), scene.ref_none(), 13, 0, 0, 256, 256, 64, 55, 95, 135, 255, 64, 64, 64, 64, 0) != scene.error_ok() || scene.display_list_commit(border_list) != scene.error_ok():
        result = 59
    var border_cpu_bytes: []u8 = core.make_u8(64)
    var border_cpu_clips: []i32 = core.make_i32(9)
    var border_cpu_target: cpu.CpuSurface = cpu.init(border_cpu_bytes, cpu_scratch, border_cpu_clips, 4, 4, 16)
    if result == 0 && cpu.render(border_cpu_target, border_list, resources) != scene.error_ok():
        result = 60
    var border_gpu_words: []i32 = core.make_i32(16)
    var border_gpu_spec: []i32 = core.make_i32(14)
    if result == 0 && gpu.render_opaque_fill_display_list_vulkan(device, border_list, border_gpu_words, border_gpu_spec, 4, 4) != gpu.status_ok():
        result = 61
    pixel = 0
    while result == 0 && pixel < 16:
        if border_gpu_words[pixel] != cpu.resource_byte_word(border_cpu_bytes, 0, pixel):
            result = 62
        pixel = pixel + 1
    if result == 0:
        let border_stats_status: Int = core.surface_v2_vulkan_stats(device, gpu_stats)
        if border_stats_status != gpu.status_ok() || gpu_stats[0] != 1 || gpu_stats[1] != 10 || gpu_stats[2] != 2 || gpu_stats[3] != 8 || gpu_stats[4] != 360:
            result = 63

    var bad_words: []i32 = core.make_i32(128)
    var bad_spans: []i32 = core.make_i32(8)
    var bad_list: scene.DisplayList = scene.display_list_init(bad_words, bad_spans)
    if scene.display_list_begin(bad_list, 72) != scene.error_ok() || scene.display_list_append(bad_list, scene.display_op_fill_rect(), scene.ref_none(), 0, 0, 64, 64, 1, 2, 3, 255) != scene.error_ok() || scene.display_list_append_payload(bad_list, scene.display_op_clip_rrect(), scene.ref_none(), 8, 0, 0, 64, 64, 8, 8, 8, 8, 0, 0, 0, 0, 0, 0) != scene.error_ok() || scene.display_list_commit(bad_list) != scene.error_ok():
        return 6
    gpu_words[0] = 305419896
    if result == 0 && (gpu.render_opaque_fill_display_list_vulkan(device, bad_list, gpu_words, gpu_spec, 4, 4) != gpu.status_unsupported() || gpu_words[0] != 305419896):
        result = 7
    if core.surface_v2_vulkan_device_destroy(device) != gpu.status_ok():
        return 8
    if core.surface_v2_vulkan_stats(device, gpu_stats) != gpu.status_state():
        return 13
    if result != 0:
        return result
    return 42
`)

func TestSurfaceVulkanRendersCanonicalOpaqueFillDisplayListExactlyLikeCPU(t *testing.T) {
	t.Parallel()
	stdout, exitCode := fixtureVulkanRendersCanonicalOpaqueFillDisplayListExactlyLikeCPU.run(t)
	if stdout != "" || exitCode != 42 {
		t.Fatalf("canonical DisplayList Vulkan/CPU parity mismatch: stdout=%q exit=%d", stdout, exitCode)
	}
}

var fixtureVulkanPacksGenerationBoundPathBlobResourcesTransactionally = vulkanFixtures.register(
	`module app.main
import lib.core.scene as scene
import lib.core.surface_renderer as cpu
import lib.core.surface_gpu as gpu

func put_word(bytes: inout []u8, index: Int, value: Int) -> Int
uses mem:
    let base: Int = index * 4
    bytes[base] = value % 256
    bytes[base + 1] = value / 256 % 256
    bytes[base + 2] = value / 65536 % 256
    bytes[base + 3] = value / 16777216 % 256
    return 0

func main() -> Int
uses alloc, mem, surface:
    var path_bytes: []u8 = core.make_u8(88)
    put_word(path_bytes, 0, 826429524)
    put_word(path_bytes, 1, 1)
    put_word(path_bytes, 4, 128)
    put_word(path_bytes, 5, 128)
    put_word(path_bytes, 6, 4)
    put_word(path_bytes, 7, 22)
    put_word(path_bytes, 8, 1)
    put_word(path_bytes, 9, 2)
    put_word(path_bytes, 12, 2)
    put_word(path_bytes, 13, 2)
    put_word(path_bytes, 14, 128)
    put_word(path_bytes, 16, 2)
    put_word(path_bytes, 17, 2)
    put_word(path_bytes, 19, 128)
    put_word(path_bytes, 20, 6)

    var words: []i32 = core.make_i32(512)
    var spans: []i32 = core.make_i32(8)
    var list: scene.DisplayList = scene.display_list_init(words, spans)
    var empty_payload: []i32 = core.make_i32(0)
    var payload: []i32 = core.make_i32(18)
    payload[2] = 128
    payload[3] = 128
    var hash_index: Int = 0
    while hash_index < 8:
        payload[4 + hash_index] = 401 + hash_index * 23
        hash_index = hash_index + 1
    payload[12] = -1
    payload[13] = 2
    payload[16] = 128
    payload[17] = 128
    if scene.display_list_begin(list, 90) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_fill_path(), scene.ref_none(), payload) != scene.error_ok() || scene.display_list_commit(list) != scene.error_ok():
        return 1

    var entries: []i32 = core.make_i32(15)
    hash_index = 0
    while hash_index < 8:
        entries[hash_index] = 401 + hash_index * 23
        hash_index = hash_index + 1
    entries[8] = 90
    entries[9] = 2
    entries[10] = 2
    entries[13] = 88
    entries[14] = cpu.resource_format_path_blob()
    var empty_words: []i32 = core.make_i32(0)
    var empty_bytes: []u8 = core.make_u8(0)
    let resources: cpu.FrameResources = cpu.frame_resources(empty_words, empty_bytes, 0, entries, path_bytes, 1)
    var packet: []i32 = core.make_i32(80)
    if gpu.pack_path_resources_vulkan(list, resources, packet) != gpu.status_ok():
        return 2
    if packet[0] != gpu.path_resource_packet_magic() || packet[1] != 90 || packet[2] != 1 || packet[3] != 28 || packet[4] != 0 || packet[5] != 22:
        return 3
    var path_word: Int = 0
    while path_word < 22:
        if packet[6 + path_word] != cpu.resource_byte_word(path_bytes, 0, path_word):
            return 4
        path_word = path_word + 1

    var cpu_pixels: []u8 = core.make_u8(16)
    var cpu_scratch: []u8 = core.make_u8(0)
    var cpu_clips: []i32 = core.make_i32(9)
    var cpu_target: cpu.CpuSurface = cpu.init(cpu_pixels, cpu_scratch, cpu_clips, 2, 2, 8)
    if cpu.render(cpu_target, list, resources) != scene.error_ok():
        return 6
    var device: []i32 = core.make_i32(4)
    if core.surface_v2_vulkan_device_create(device) != gpu.status_ok():
        return 7
    var gpu_pixels: []i32 = core.make_i32(4)
    var command_scratch: []i32 = core.make_i32(160)
    if gpu.render_path_display_list_vulkan(device, list, resources, gpu_pixels, command_scratch, packet, 2, 2) != gpu.status_ok():
        let _destroy_failed_path: Int = core.surface_v2_vulkan_device_destroy(device)
        return 8
    var pixel: Int = 0
    while pixel < 4:
        if gpu_pixels[pixel] != cpu.resource_byte_word(cpu_pixels, 0, pixel):
            let _destroy_mismatch_path: Int = core.surface_v2_vulkan_device_destroy(device)
            return 9
        pixel = pixel + 1
    if core.surface_v2_vulkan_device_destroy(device) != gpu.status_ok():
        return 10

    put_word(path_bytes, 6, 3)
    put_word(path_bytes, 7, 20)
    put_word(path_bytes, 8, 1)
    put_word(path_bytes, 9, 2)
    put_word(path_bytes, 10, 0)
    put_word(path_bytes, 11, 128)
    put_word(path_bytes, 12, 3)
    put_word(path_bytes, 13, 4)
    put_word(path_bytes, 14, 64)
    put_word(path_bytes, 15, 0)
    put_word(path_bytes, 16, 128)
    put_word(path_bytes, 17, 128)
    put_word(path_bytes, 18, 6)
    put_word(path_bytes, 19, 0)
    hash_index = 0
    while hash_index < 8:
        payload[4 + hash_index] = 701 + hash_index * 29
        entries[hash_index] = payload[4 + hash_index]
        hash_index = hash_index + 1
    entries[8] = 91
    entries[13] = 80
    if scene.display_list_begin(list, 91) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_fill_path(), scene.ref_none(), payload) != scene.error_ok() || scene.display_list_commit(list) != scene.error_ok():
        return 11
    var quadratic_cpu_pixels: []u8 = core.make_u8(16)
    var quadratic_cpu_scratch: []u8 = core.make_u8(0)
    var quadratic_cpu_clips: []i32 = core.make_i32(9)
    var quadratic_cpu_target: cpu.CpuSurface = cpu.init(quadratic_cpu_pixels, quadratic_cpu_scratch, quadratic_cpu_clips, 2, 2, 8)
    if cpu.render(quadratic_cpu_target, list, resources) != scene.error_ok():
        return 12
    if core.surface_v2_vulkan_device_create(device) != gpu.status_ok():
        return 13
    var quadratic_gpu_pixels: []i32 = core.make_i32(4)
    if gpu.render_path_display_list_vulkan(device, list, resources, quadratic_gpu_pixels, command_scratch, packet, 2, 2) != gpu.status_ok():
        let _destroy_failed_quadratic: Int = core.surface_v2_vulkan_device_destroy(device)
        return 14
    pixel = 0
    while pixel < 4:
        if quadratic_gpu_pixels[pixel] != cpu.resource_byte_word(quadratic_cpu_pixels, 0, pixel):
            let _destroy_mismatch_quadratic: Int = core.surface_v2_vulkan_device_destroy(device)
            return 15
        pixel = pixel + 1
    if core.surface_v2_vulkan_device_destroy(device) != gpu.status_ok():
        return 16

    put_word(path_bytes, 6, 3)
    put_word(path_bytes, 7, 22)
    put_word(path_bytes, 8, 1)
    put_word(path_bytes, 9, 2)
    put_word(path_bytes, 10, 0)
    put_word(path_bytes, 11, 128)
    put_word(path_bytes, 12, 4)
    put_word(path_bytes, 13, 6)
    put_word(path_bytes, 14, 0)
    put_word(path_bytes, 15, 0)
    put_word(path_bytes, 16, 128)
    put_word(path_bytes, 17, 0)
    put_word(path_bytes, 18, 128)
    put_word(path_bytes, 19, 128)
    put_word(path_bytes, 20, 6)
    put_word(path_bytes, 21, 0)
    hash_index = 0
    while hash_index < 8:
        payload[4 + hash_index] = 901 + hash_index * 31
        entries[hash_index] = payload[4 + hash_index]
        hash_index = hash_index + 1
    entries[8] = 92
    entries[13] = 88
    if scene.display_list_begin(list, 92) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_fill_path(), scene.ref_none(), payload) != scene.error_ok() || scene.display_list_commit(list) != scene.error_ok():
        return 17
    var cubic_cpu_pixels: []u8 = core.make_u8(16)
    var cubic_cpu_scratch: []u8 = core.make_u8(0)
    var cubic_cpu_clips: []i32 = core.make_i32(9)
    var cubic_cpu_target: cpu.CpuSurface = cpu.init(cubic_cpu_pixels, cubic_cpu_scratch, cubic_cpu_clips, 2, 2, 8)
    if cpu.render(cubic_cpu_target, list, resources) != scene.error_ok():
        return 18
    if core.surface_v2_vulkan_device_create(device) != gpu.status_ok():
        return 19
    var cubic_gpu_pixels: []i32 = core.make_i32(4)
    if gpu.render_path_display_list_vulkan(device, list, resources, cubic_gpu_pixels, command_scratch, packet, 2, 2) != gpu.status_ok():
        let _destroy_failed_cubic: Int = core.surface_v2_vulkan_device_destroy(device)
        return 20
    pixel = 0
    while pixel < 4:
        if cubic_gpu_pixels[pixel] != cpu.resource_byte_word(cubic_cpu_pixels, 0, pixel):
            let _destroy_mismatch_cubic: Int = core.surface_v2_vulkan_device_destroy(device)
            return 21
        pixel = pixel + 1
    if core.surface_v2_vulkan_device_destroy(device) != gpu.status_ok():
        return 22

    hash_index = 0
    while hash_index < 8:
        payload[4 + hash_index] = 1101 + hash_index * 37
        entries[hash_index] = payload[4 + hash_index]
        hash_index = hash_index + 1
    payload[13] = 64
    entries[8] = 93
    if scene.display_list_begin(list, 93) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_stroke_path(), scene.ref_none(), payload) != scene.error_ok() || scene.display_list_commit(list) != scene.error_ok():
        return 23
    var stroke_cpu_pixels: []u8 = core.make_u8(16)
    var stroke_cpu_scratch: []u8 = core.make_u8(0)
    var stroke_cpu_clips: []i32 = core.make_i32(9)
    var stroke_cpu_target: cpu.CpuSurface = cpu.init(stroke_cpu_pixels, stroke_cpu_scratch, stroke_cpu_clips, 2, 2, 8)
    if cpu.render(stroke_cpu_target, list, resources) != scene.error_ok():
        return 24
    if core.surface_v2_vulkan_device_create(device) != gpu.status_ok():
        return 25
    var stroke_gpu_pixels: []i32 = core.make_i32(4)
    if gpu.render_path_display_list_vulkan(device, list, resources, stroke_gpu_pixels, command_scratch, packet, 2, 2) != gpu.status_ok():
        let _destroy_failed_stroke: Int = core.surface_v2_vulkan_device_destroy(device)
        return 26
    pixel = 0
    while pixel < 4:
        if stroke_gpu_pixels[pixel] != cpu.resource_byte_word(stroke_cpu_pixels, 0, pixel):
            let _destroy_mismatch_stroke: Int = core.surface_v2_vulkan_device_destroy(device)
            return 27
        pixel = pixel + 1
    if core.surface_v2_vulkan_device_destroy(device) != gpu.status_ok():
        return 28

    hash_index = 0
    while hash_index < 8:
        payload[4 + hash_index] = 1301 + hash_index * 41
        entries[hash_index] = payload[4 + hash_index]
        hash_index = hash_index + 1
    payload[13] = 2
    entries[8] = 94
    if scene.display_list_begin(list, 94) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_clip_path(), scene.ref_none(), payload) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_fill_path(), scene.ref_none(), payload) != scene.error_ok() || scene.display_list_commit(list) != scene.error_ok():
        return 29
    var clip_cpu_pixels: []u8 = core.make_u8(16)
    var clip_cpu_scratch: []u8 = core.make_u8(0)
    var clip_cpu_clips: []i32 = core.make_i32(17)
    var clip_cpu_target: cpu.CpuSurface = cpu.init(clip_cpu_pixels, clip_cpu_scratch, clip_cpu_clips, 2, 2, 8)
    if cpu.render(clip_cpu_target, list, resources) != scene.error_ok():
        return 30
    if core.surface_v2_vulkan_device_create(device) != gpu.status_ok():
        return 31
    var clip_gpu_pixels: []i32 = core.make_i32(4)
    if gpu.render_path_display_list_vulkan(device, list, resources, clip_gpu_pixels, command_scratch, packet, 2, 2) != gpu.status_ok():
        let _destroy_failed_clip: Int = core.surface_v2_vulkan_device_destroy(device)
        return 32
    pixel = 0
    while pixel < 4:
        if clip_gpu_pixels[pixel] != cpu.resource_byte_word(clip_cpu_pixels, 0, pixel):
            let _destroy_mismatch_clip: Int = core.surface_v2_vulkan_device_destroy(device)
            return 33
        pixel = pixel + 1
    if core.surface_v2_vulkan_device_destroy(device) != gpu.status_ok():
        return 34

    hash_index = 0
    while hash_index < 8:
        payload[4 + hash_index] = 1501 + hash_index * 43
        entries[hash_index] = payload[4 + hash_index]
        hash_index = hash_index + 1
    entries[8] = 95
    if scene.display_list_begin(list, 95) != scene.error_ok():
        return 35
    if scene.display_list_append_payload(list, scene.display_op_save(), scene.ref_none(), 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0) != scene.error_ok():
        return 41
    if scene.display_list_append_words(list, scene.display_op_clip_path(), scene.ref_none(), payload) != scene.error_ok():
        return 42
    if scene.display_list_append_words(list, scene.display_op_fill_path(), scene.ref_none(), payload) != scene.error_ok():
        return 43
    if scene.display_list_append_payload(list, scene.display_op_restore(), scene.ref_none(), 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0) != scene.error_ok():
        return 44
    if scene.display_list_append_words(list, scene.display_op_fill_path(), scene.ref_none(), payload) != scene.error_ok():
        return 45
    if scene.display_list_commit(list) != scene.error_ok():
        return 46
    var scoped_cpu_pixels: []u8 = core.make_u8(16)
    var scoped_cpu_scratch: []u8 = core.make_u8(0)
    var scoped_cpu_clips: []i32 = core.make_i32(25)
    var scoped_cpu_target: cpu.CpuSurface = cpu.init(scoped_cpu_pixels, scoped_cpu_scratch, scoped_cpu_clips, 2, 2, 8)
    if cpu.render(scoped_cpu_target, list, resources) != scene.error_ok():
        return 36
    if core.surface_v2_vulkan_device_create(device) != gpu.status_ok():
        return 37
    var scoped_gpu_pixels: []i32 = core.make_i32(4)
    if gpu.render_path_display_list_vulkan(device, list, resources, scoped_gpu_pixels, command_scratch, packet, 2, 2) != gpu.status_ok():
        let _destroy_failed_scoped_clip: Int = core.surface_v2_vulkan_device_destroy(device)
        return 38
    pixel = 0
    while pixel < 4:
        if scoped_gpu_pixels[pixel] != cpu.resource_byte_word(scoped_cpu_pixels, 0, pixel):
            let _destroy_mismatch_scoped_clip: Int = core.surface_v2_vulkan_device_destroy(device)
            return 39
        pixel = pixel + 1
    if core.surface_v2_vulkan_device_destroy(device) != gpu.status_ok():
        return 40

    entries[8] = 94
    packet[0] = 305419896
    if gpu.pack_path_resources_vulkan(list, resources, packet) != gpu.status_state() || packet[0] != 305419896:
        return 5
    return 42
`)

func TestSurfaceVulkanPacksGenerationBoundPathBlobResourcesTransactionally(t *testing.T) {
	t.Parallel()
	stdout, exitCode := fixtureVulkanPacksGenerationBoundPathBlobResourcesTransactionally.run(t)
	if stdout != "" || exitCode != 42 {
		t.Fatalf("Vulkan PathBlob resource packet mismatch: stdout=%q exit=%d", stdout, exitCode)
	}
}

var fixtureVulkanRendersGenerationBoundBGRAImageResourceExactlyLikeCPU = vulkanFixtures.register(
	`module app.main
import lib.core.scene as scene
import lib.core.surface_renderer as cpu
import lib.core.surface_gpu as gpu

func main() -> Int
uses alloc, mem, surface:
    var words: []i32 = core.make_i32(192)
    var spans: []i32 = core.make_i32(8)
    var list: scene.DisplayList = scene.display_list_init(words, spans)
    var payload: []i32 = core.make_i32(18)
    payload[2] = 128
    payload[3] = 128
    payload[4] = 3
    var hash_index: Int = 0
    while hash_index < 8:
        payload[5 + hash_index] = 1701 + hash_index * 47
        hash_index = hash_index + 1
    payload[13] = 2
    payload[14] = 2
    payload[17] = 1
    if scene.display_list_begin(list, 96) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_image(), scene.ref_none(), payload) != scene.error_ok() || scene.display_list_commit(list) != scene.error_ok():
        return 1
    var entries: []i32 = core.make_i32(15)
    hash_index = 0
    while hash_index < 8:
        entries[hash_index] = 1701 + hash_index * 47
        hash_index = hash_index + 1
    entries[8] = 96
    entries[9] = 2
    entries[10] = 2
    entries[11] = 8
    entries[13] = 16
    entries[14] = cpu.image_format_bgra8_premultiplied()
    var image_bytes: []u8 = core.make_u8(16)
    image_bytes[0] = 20
    image_bytes[1] = 30
    image_bytes[2] = 40
    image_bytes[3] = 128
    image_bytes[4] = 45
    image_bytes[5] = 55
    image_bytes[6] = 65
    image_bytes[7] = 255
    image_bytes[8] = 75
    image_bytes[9] = 85
    image_bytes[10] = 95
    image_bytes[11] = 255
    image_bytes[12] = 105
    image_bytes[13] = 115
    image_bytes[14] = 125
    image_bytes[15] = 255
    var empty_words: []i32 = core.make_i32(0)
    var empty_bytes: []u8 = core.make_u8(0)
    let resources: cpu.FrameResources = cpu.frame_resources(empty_words, empty_bytes, 0, entries, image_bytes, 1)
    var cpu_pixels: []u8 = core.make_u8(16)
    cpu_pixels[0] = 10
    cpu_pixels[1] = 11
    cpu_pixels[2] = 12
    cpu_pixels[3] = 100
    var cpu_scratch: []u8 = core.make_u8(0)
    var cpu_clips: []i32 = core.make_i32(9)
    var cpu_target: cpu.CpuSurface = cpu.init(cpu_pixels, cpu_scratch, cpu_clips, 2, 2, 8)
    if cpu.render(cpu_target, list, resources) != scene.error_ok():
        return 2
    var device: []i32 = core.make_i32(4)
    if core.surface_v2_vulkan_device_create(device) != gpu.status_ok():
        return 3
    var gpu_pixels: []i32 = core.make_i32(4)
    gpu_pixels[0] = 1678510858
    var packet: []i32 = core.make_i32(32)
    var command_scratch: []i32 = core.make_i32(32)
    if gpu.render_resource_display_list_vulkan(device, list, resources, gpu_pixels, command_scratch, packet, 2, 2) != gpu.status_ok():
        let _destroy_failed_image: Int = core.surface_v2_vulkan_device_destroy(device)
        return 4
    var pixel: Int = 0
    while pixel < 4:
        if gpu_pixels[pixel] != cpu.resource_byte_word(cpu_pixels, 0, pixel):
            let _destroy_mismatch_image: Int = core.surface_v2_vulkan_device_destroy(device)
            return 5
        pixel = pixel + 1
    if core.surface_v2_vulkan_device_destroy(device) != gpu.status_ok():
        return 6
    return 42
`)

func TestSurfaceVulkanRendersGenerationBoundBGRAImageResourceExactlyLikeCPU(t *testing.T) {
	t.Parallel()
	stdout, exitCode := fixtureVulkanRendersGenerationBoundBGRAImageResourceExactlyLikeCPU.run(t)
	if stdout != "" || exitCode != 42 {
		t.Fatalf("Vulkan generation-bound image mismatch: stdout=%q exit=%d", stdout, exitCode)
	}
}

var fixtureVulkanRendersGenerationBoundGlyphMaskExactlyLikeCPU = vulkanFixtures.register(
	`module app.main
import lib.core.scene as scene
import lib.core.surface_renderer as cpu
import lib.core.surface_gpu as gpu

func main() -> Int
uses alloc, mem, surface:
    var words: []i32 = core.make_i32(160)
    var spans: []i32 = core.make_i32(8)
    var list: scene.DisplayList = scene.display_list_init(words, spans)
    var payload: []i32 = core.make_i32(15)
    payload[2] = 256
    payload[3] = 256
    payload[4] = 7
    payload[5] = 896
    payload[6] = scene.display_pack_rgba(80, 60, 40, 128)
    payload[8] = 1
    payload[9] = 41
    payload[11] = 64
    if scene.display_list_begin(list, 97) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_glyph_run(), scene.ref_none(), payload) != scene.error_ok() || scene.display_list_commit(list) != scene.error_ok():
        return 1

    var glyph_entries: []i32 = core.make_i32(11)
    glyph_entries[0] = 7
    glyph_entries[1] = 41
    glyph_entries[2] = 896
    glyph_entries[3] = 2
    glyph_entries[4] = 2
    glyph_entries[5] = 2
    glyph_entries[7] = 2
    glyph_entries[9] = 4
    glyph_entries[10] = 97
    var glyph_pixels: []u8 = core.make_u8(4)
    glyph_pixels[0] = 255
    glyph_pixels[1] = 128
    glyph_pixels[2] = 64
    let resources: cpu.FrameResources = cpu.glyph_mask_table(glyph_entries, glyph_pixels, 1)

    var cpu_pixels: []u8 = core.make_u8(64)
    cpu_pixels[32] = 10
    cpu_pixels[33] = 11
    cpu_pixels[34] = 12
    cpu_pixels[35] = 100
    var cpu_scratch: []u8 = core.make_u8(0)
    var cpu_clips: []i32 = core.make_i32(9)
    var cpu_target: cpu.CpuSurface = cpu.init(cpu_pixels, cpu_scratch, cpu_clips, 4, 4, 16)
    if cpu.render_with_glyphs(cpu_target, list, resources) != scene.error_ok():
        return 2

    var device: []i32 = core.make_i32(4)
    if core.surface_v2_vulkan_device_create(device) != gpu.status_ok():
        return 3
    var gpu_pixels: []i32 = core.make_i32(16)
    gpu_pixels[8] = 1678510858
    var packet: []i32 = core.make_i32(32)
    var command_scratch: []i32 = core.make_i32(32)
    if gpu.render_resource_display_list_vulkan(device, list, resources, gpu_pixels, command_scratch, packet, 4, 4) != gpu.status_ok():
        let _destroy_failed_glyph: Int = core.surface_v2_vulkan_device_destroy(device)
        return 4
    var pixel: Int = 0
    while pixel < 16:
        if gpu_pixels[pixel] != cpu.resource_byte_word(cpu_pixels, 0, pixel):
            let _destroy_mismatch_glyph: Int = core.surface_v2_vulkan_device_destroy(device)
            return 5
        pixel = pixel + 1
    glyph_entries[10] = 96
    gpu_pixels[0] = 305419896
    packet[0] = 1432778632
    if gpu.render_resource_display_list_vulkan(device, list, resources, gpu_pixels, command_scratch, packet, 4, 4) != gpu.status_state() || gpu_pixels[0] != 305419896 || packet[0] != 1432778632:
        let _destroy_stale_glyph: Int = core.surface_v2_vulkan_device_destroy(device)
        return 6
    if core.surface_v2_vulkan_device_destroy(device) != gpu.status_ok():
        return 7
    return 42
`)

func TestSurfaceVulkanRendersGenerationBoundGlyphMaskExactlyLikeCPU(t *testing.T) {
	t.Parallel()
	stdout, exitCode := fixtureVulkanRendersGenerationBoundGlyphMaskExactlyLikeCPU.run(t)
	if stdout != "" || exitCode != 42 {
		t.Fatalf("Vulkan generation-bound glyph mask mismatch: stdout=%q exit=%d", stdout, exitCode)
	}
}

var fixtureVulkanExpandsShapedMultiGlyphRunInPaintOrder = vulkanFixtures.register(`module app.main
import lib.core.scene as scene
import lib.core.surface_renderer as cpu
import lib.core.surface_gpu as gpu

func main() -> Int
uses alloc, mem, surface:
    var words: []i32 = core.make_i32(192)
    var spans: []i32 = core.make_i32(8)
    var list: scene.DisplayList = scene.display_list_init(words, spans)
    var payload: []i32 = core.make_i32(21)
    payload[2] = 256
    payload[3] = 256
    payload[4] = 7
    payload[5] = 896
    payload[6] = scene.display_pack_rgba(30, 90, 150, 255)
    payload[8] = 2
    payload[9] = 41
    payload[11] = 64
    payload[15] = 42
    var overlay: []i32 = core.make_i32(15)
    overlay[0] = 64
    overlay[2] = 256
    overlay[3] = 256
    overlay[4] = 7
    overlay[5] = 896
    overlay[6] = scene.display_pack_rgba(180, 30, 60, 128)
    overlay[8] = 1
    overlay[9] = 41
    if scene.display_list_begin(list, 98) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_glyph_run(), scene.ref_none(), payload) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_glyph_run(), scene.ref_none(), overlay) != scene.error_ok() || scene.display_list_commit(list) != scene.error_ok():
        return 1

    var glyph_entries: []i32 = core.make_i32(22)
    glyph_entries[0] = 7
    glyph_entries[1] = 41
    glyph_entries[2] = 896
    glyph_entries[3] = 1
    glyph_entries[4] = 1
    glyph_entries[5] = 1
    glyph_entries[7] = 2
    glyph_entries[9] = 1
    glyph_entries[10] = 98
    glyph_entries[11] = 7
    glyph_entries[12] = 42
    glyph_entries[13] = 896
    glyph_entries[14] = 1
    glyph_entries[15] = 1
    glyph_entries[16] = 1
    glyph_entries[18] = 2
    glyph_entries[19] = 1
    glyph_entries[20] = 1
    glyph_entries[21] = 98
    var glyph_pixels: []u8 = core.make_u8(2)
    glyph_pixels[0] = 255
    glyph_pixels[1] = 128
    let resources: cpu.FrameResources = cpu.glyph_mask_table(glyph_entries, glyph_pixels, 2)

    var cpu_pixels: []u8 = core.make_u8(64)
    var cpu_scratch: []u8 = core.make_u8(0)
    var cpu_clips: []i32 = core.make_i32(9)
    var cpu_target: cpu.CpuSurface = cpu.init(cpu_pixels, cpu_scratch, cpu_clips, 4, 4, 16)
    if cpu.render_with_glyphs(cpu_target, list, resources) != scene.error_ok():
        return 2

    var device: []i32 = core.make_i32(4)
    if core.surface_v2_vulkan_device_create(device) != gpu.status_ok():
        return 3
    var gpu_pixels: []i32 = core.make_i32(16)
    var packet: []i32 = core.make_i32(48)
    var command_scratch: []i32 = core.make_i32(64)
    if gpu.render_resource_display_list_vulkan(device, list, resources, gpu_pixels, command_scratch, packet, 4, 4) != gpu.status_ok():
        let _destroy_failed_multi_glyph: Int = core.surface_v2_vulkan_device_destroy(device)
        return 4
    var pixel: Int = 0
    while pixel < 16:
        if gpu_pixels[pixel] != cpu.resource_byte_word(cpu_pixels, 0, pixel):
            let _destroy_mismatch_multi_glyph: Int = core.surface_v2_vulkan_device_destroy(device)
            return 5
        pixel = pixel + 1
    if core.surface_v2_vulkan_device_destroy(device) != gpu.status_ok():
        return 6
    return 42
`)

func TestSurfaceVulkanExpandsShapedMultiGlyphRunInPaintOrder(t *testing.T) {
	t.Parallel()
	stdout, exitCode := fixtureVulkanExpandsShapedMultiGlyphRunInPaintOrder.run(t)
	if stdout != "" || exitCode != 42 {
		t.Fatalf("Vulkan multi-glyph shaped run mismatch: stdout=%q exit=%d", stdout, exitCode)
	}
}

var fixtureVulkanRendersProductionSizedGlyphRunExactlyLikeCPU = vulkanFixtures.register(
	`module app.main
import lib.core.scene as scene
import lib.core.surface_renderer as cpu
import lib.core.surface_gpu as gpu

func main() -> Int
uses alloc, mem, surface:
    let glyph_count: Int = 300
    var words: []i32 = core.make_i32(4096)
    var spans: []i32 = core.make_i32(8)
    var list: scene.DisplayList = scene.display_list_init(words, spans)
    var empty_payload: []i32 = core.make_i32(0)
    var payload: []i32 = core.make_i32(9 + glyph_count * 6)
    payload[2] = 64
    payload[3] = 64
    payload[4] = 7
    payload[5] = 896
    payload[6] = scene.display_pack_rgba(30, 90, 150, 255)
    payload[8] = glyph_count
    var glyph: Int = 0
    while glyph < glyph_count:
        payload[9 + glyph * 6] = 41
        if glyph % 2 == 1:
            payload[9 + glyph * 6] = 42
        payload[9 + glyph * 6 + 2] = 32
        glyph = glyph + 1
    if scene.display_list_begin(list, 124) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_save(), scene.ref_none(), empty_payload) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_glyph_run(), scene.ref_none(), payload) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_restore(), scene.ref_none(), empty_payload) != scene.error_ok() || scene.display_list_commit(list) != scene.error_ok():
        return 1

    var glyph_entries: []i32 = core.make_i32(22)
    glyph_entries[0] = 7
    glyph_entries[1] = 41
    glyph_entries[2] = 896
    glyph_entries[3] = 1
    glyph_entries[4] = 1
    glyph_entries[5] = 2
    glyph_entries[7] = 1
    glyph_entries[9] = 2
    glyph_entries[10] = 124
    glyph_entries[11] = 7
    glyph_entries[12] = 42
    glyph_entries[13] = 896
    glyph_entries[19] = 2
    glyph_entries[21] = 124
    var glyph_pixels: []u8 = core.make_u8(2)
    glyph_pixels[0] = 255
    let resources: cpu.FrameResources = cpu.glyph_mask_table(glyph_entries, glyph_pixels, 2)
    var cpu_pixels: []u8 = core.make_u8(4)
    var cpu_scratch: []u8 = core.make_u8(0)
    var cpu_clips: []i32 = core.make_i32(9)
    var cpu_target: cpu.CpuSurface = cpu.init(cpu_pixels, cpu_scratch, cpu_clips, 1, 1, 4)
    if cpu.render_with_glyphs(cpu_target, list, resources) != scene.error_ok():
        return 2
    var device: []i32 = core.make_i32(4)
    if core.surface_v2_vulkan_device_create(device) != gpu.status_ok():
        return 3
    var gpu_pixels: []i32 = core.make_i32(1)
    var packet: []i32 = core.make_i32(4096)
    var command_scratch: []i32 = core.make_i32(8192)
    let render_status: Int = gpu.render_resource_display_list_vulkan(device, list, resources, gpu_pixels, command_scratch, packet, 1, 1)
    if render_status != gpu.status_ok():
        let _destroy_render_failure: Int = core.surface_v2_vulkan_device_destroy(device)
        return 70 + render_status
    if command_scratch[13] != 1:
        let _destroy_missing_scope_bounds: Int = core.surface_v2_vulkan_device_destroy(device)
        return 67
    let matching_restore: Int = command_scratch[12]
    if matching_restore <= 0 || matching_restore >= command_scratch[2] || command_scratch[3 + matching_restore * 11] != 4:
        let _destroy_missing_scope_jump: Int = core.surface_v2_vulkan_device_destroy(device)
        return 68
    let first_glyph_chunk: Int = 3 + 11
    let first_glyph_chunk_end: Int = command_scratch[first_glyph_chunk + 9]
    if command_scratch[first_glyph_chunk] != 19 || first_glyph_chunk_end <= 1 || first_glyph_chunk_end >= matching_restore || command_scratch[3 + first_glyph_chunk_end * 11] != 14:
        let _destroy_missing_glyph_chunk_jump: Int = core.surface_v2_vulkan_device_destroy(device)
        return 69
    if gpu_pixels[0] != cpu.resource_byte_word(cpu_pixels, 0, 0):
        let _destroy_pixel_mismatch: Int = core.surface_v2_vulkan_device_destroy(device)
        return 5
    let valid_chunk_width: Int = command_scratch[first_glyph_chunk + 3]
    command_scratch[first_glyph_chunk + 3] = valid_chunk_width + 1
    gpu_pixels[0] = 1234
    if core.surface_v2_vulkan_fill_bgra_batch(device, command_scratch, gpu_pixels) != gpu.status_invalid() || gpu_pixels[0] != 1234:
        let _destroy_accepted_corrupt_chunk: Int = core.surface_v2_vulkan_device_destroy(device)
        return 7
    command_scratch[first_glyph_chunk + 3] = valid_chunk_width
    if core.surface_v2_vulkan_device_destroy(device) != gpu.status_ok():
        return 6
    return 42
`)

func TestSurfaceVulkanRendersProductionSizedGlyphRunExactlyLikeCPU(t *testing.T) {
	t.Parallel()
	stdout, exitCode := fixtureVulkanRendersProductionSizedGlyphRunExactlyLikeCPU.run(t)
	if stdout != "" || exitCode != 42 {
		t.Fatalf("Vulkan production-sized glyph run mismatch: stdout=%q exit=%d", stdout, exitCode)
	}
}

var fixtureVulkanRendersMixedImageAndGlyphResourcesInPaintOrder = vulkanFixtures.register(
	`module app.main
import lib.core.scene as scene
import lib.core.surface_renderer as cpu
import lib.core.surface_gpu as gpu

func put_mixed_word(bytes: inout []u8, byte_start: Int, word_index: Int, value: Int) -> Int
uses mem:
    let base: Int = byte_start + word_index * 4
    bytes[base] = value % 256
    bytes[base + 1] = value / 256 % 256
    bytes[base + 2] = value / 65536 % 256
    bytes[base + 3] = value / 16777216 % 256
    return 0

func main() -> Int
uses alloc, mem, surface:
    var words: []i32 = core.make_i32(1024)
    var spans: []i32 = core.make_i32(32)
    var list: scene.DisplayList = scene.display_list_init(words, spans)
    var image_payload: []i32 = core.make_i32(18)
    image_payload[2] = 128
    image_payload[3] = 128
    image_payload[4] = 3
    var hash_index: Int = 0
    while hash_index < 8:
        image_payload[5 + hash_index] = 2101 + hash_index * 53
        hash_index = hash_index + 1
    image_payload[13] = 2
    image_payload[14] = 2
    image_payload[17] = 1
    var path_payload: []i32 = core.make_i32(18)
    path_payload[2] = 128
    path_payload[3] = 128
    hash_index = 0
    while hash_index < 8:
        path_payload[4 + hash_index] = 4101 + hash_index * 59
        hash_index = hash_index + 1
    path_payload[12] = scene.display_pack_rgba(40, 180, 90, 255)
    path_payload[13] = 2
    path_payload[16] = 128
    path_payload[17] = 128
    var rounded_clip_payload: []i32 = core.make_i32(8)
    rounded_clip_payload[2] = 128
    rounded_clip_payload[3] = 128
    rounded_clip_payload[4] = 64
    rounded_clip_payload[5] = 64
    rounded_clip_payload[6] = 64
    rounded_clip_payload[7] = 64
    var transform_payload: []i32 = core.make_i32(6)
    transform_payload[0] = 65536
    transform_payload[3] = 65536
    transform_payload[4] = 64
    var opacity_payload: []i32 = core.make_i32(1)
    opacity_payload[0] = 128
    var shadow_payload: []i32 = core.make_i32(15)
    shadow_payload[2] = 64
    shadow_payload[3] = 64
    shadow_payload[4] = scene.display_pack_rgba(20, 30, 40, 160)
    shadow_payload[5] = 64
    shadow_payload[7] = 64
    shadow_payload[9] = 2
    shadow_payload[10] = 200
    shadow_payload[11] = 64
    shadow_payload[12] = 64
    shadow_payload[13] = 64
    shadow_payload[14] = 64
    var glyph_payload: []i32 = core.make_i32(15)
    glyph_payload[2] = 128
    glyph_payload[3] = 64
    glyph_payload[4] = 7
    glyph_payload[5] = 896
    glyph_payload[6] = scene.display_pack_rgba(200, 40, 80, 128)
    glyph_payload[8] = 1
    glyph_payload[9] = 41
    var empty_payload: []i32 = core.make_i32(0)
    if scene.display_list_begin(list, 99) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_save(), scene.ref_none(), empty_payload) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_clip_rrect(), scene.ref_none(), rounded_clip_payload) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_image(), scene.ref_none(), image_payload) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_shadow_rrect(), scene.ref_none(), shadow_payload) != scene.error_ok():
        return 1
    var opacity_depth: Int = 0
    while opacity_depth < 5:
        if scene.display_list_append_words(list, scene.display_op_push_opacity(), scene.ref_none(), opacity_payload) != scene.error_ok():
            return 1
        opacity_depth = opacity_depth + 1
    if scene.display_list_append_words(list, scene.display_op_transform(), scene.ref_none(), transform_payload) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_clip_path(), scene.ref_none(), path_payload) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_fill_path(), scene.ref_none(), path_payload) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_glyph_run(), scene.ref_none(), glyph_payload) != scene.error_ok():
        return 1
    opacity_depth = 0
    while opacity_depth < 5:
        if scene.display_list_append_words(list, scene.display_op_pop_layer(), scene.ref_none(), empty_payload) != scene.error_ok():
            return 1
        opacity_depth = opacity_depth + 1
    if scene.display_list_append_words(list, scene.display_op_restore(), scene.ref_none(), empty_payload) != scene.error_ok() || scene.display_list_commit(list) != scene.error_ok():
        return 1

    var glyph_entries: []i32 = core.make_i32(11)
    glyph_entries[0] = 7
    glyph_entries[1] = 41
    glyph_entries[2] = 896
    glyph_entries[3] = 1
    glyph_entries[4] = 1
    glyph_entries[5] = 1
    glyph_entries[7] = 1
    glyph_entries[9] = 1
    glyph_entries[10] = 99
    var glyph_pixels: []u8 = core.make_u8(1)
    glyph_pixels[0] = 192

    var image_entries: []i32 = core.make_i32(30)
    hash_index = 0
    while hash_index < 8:
        image_entries[hash_index] = 2101 + hash_index * 53
        hash_index = hash_index + 1
    image_entries[8] = 99
    image_entries[9] = 2
    image_entries[10] = 2
    image_entries[11] = 8
    image_entries[13] = 16
    image_entries[14] = cpu.image_format_bgra8_premultiplied()
    hash_index = 0
    while hash_index < 8:
        image_entries[15 + hash_index] = 4101 + hash_index * 59
        hash_index = hash_index + 1
    image_entries[23] = 99
    image_entries[27] = 16
    image_entries[28] = 88
    image_entries[29] = cpu.resource_format_path_blob()
    var image_pixels: []u8 = core.make_u8(104)
    image_pixels[0] = 20
    image_pixels[1] = 30
    image_pixels[2] = 40
    image_pixels[3] = 255
    image_pixels[4] = 50
    image_pixels[5] = 60
    image_pixels[6] = 70
    image_pixels[7] = 255
    image_pixels[8] = 80
    image_pixels[9] = 90
    image_pixels[10] = 100
    image_pixels[11] = 255
    image_pixels[12] = 110
    image_pixels[13] = 120
    image_pixels[14] = 130
    image_pixels[15] = 255
    put_mixed_word(image_pixels, 16, 0, 826429524)
    put_mixed_word(image_pixels, 16, 1, 1)
    put_mixed_word(image_pixels, 16, 4, 128)
    put_mixed_word(image_pixels, 16, 5, 128)
    put_mixed_word(image_pixels, 16, 6, 4)
    put_mixed_word(image_pixels, 16, 7, 22)
    put_mixed_word(image_pixels, 16, 8, 1)
    put_mixed_word(image_pixels, 16, 9, 2)
    put_mixed_word(image_pixels, 16, 12, 2)
    put_mixed_word(image_pixels, 16, 13, 2)
    put_mixed_word(image_pixels, 16, 14, 128)
    put_mixed_word(image_pixels, 16, 16, 2)
    put_mixed_word(image_pixels, 16, 17, 2)
    put_mixed_word(image_pixels, 16, 19, 128)
    put_mixed_word(image_pixels, 16, 20, 6)
    let resources: cpu.FrameResources = cpu.frame_resources(glyph_entries, glyph_pixels, 1, image_entries, image_pixels, 2)

    var cpu_pixels: []u8 = core.make_u8(16)
    var cpu_scratch: []u8 = core.make_u8(88)
    var cpu_clips: []i32 = core.make_i32(97)
    var cpu_target: cpu.CpuSurface = cpu.init(cpu_pixels, cpu_scratch, cpu_clips, 2, 2, 8)
    if cpu.render(cpu_target, list, resources) != scene.error_ok():
        return 2

    var device: []i32 = core.make_i32(4)
    if core.surface_v2_vulkan_device_create(device) != gpu.status_ok():
        return 3
    var gpu_pixels: []i32 = core.make_i32(4)
    var malformed_shadow_packet: []i32 = core.make_i32(25)
    malformed_shadow_packet[0] = 2
    malformed_shadow_packet[1] = 2
    malformed_shadow_packet[2] = 1
    malformed_shadow_packet[3] = 17
    malformed_shadow_packet[6] = 1
    malformed_shadow_packet[7] = 1
    malformed_shadow_packet[13] = 16895
    gpu_pixels[0] = 991
    if core.surface_v2_vulkan_fill_bgra_batch(device, malformed_shadow_packet, gpu_pixels) != gpu.status_invalid() || gpu_pixels[0] != 991:
        let _destroy_malformed_shadow: Int = core.surface_v2_vulkan_device_destroy(device)
        return 18
    var too_many_shadow_packet: []i32 = core.make_i32(58)
    too_many_shadow_packet[0] = 2
    too_many_shadow_packet[1] = 2
    too_many_shadow_packet[2] = 5
    var native_shadow: Int = 0
    while native_shadow < 5:
        let native_shadow_base: Int = 3 + native_shadow * 11
        too_many_shadow_packet[native_shadow_base] = 17
        too_many_shadow_packet[native_shadow_base + 3] = 1
        too_many_shadow_packet[native_shadow_base + 4] = 1
        too_many_shadow_packet[native_shadow_base + 10] = 16639
        native_shadow = native_shadow + 1
    gpu_pixels[0] = 996
    if core.surface_v2_vulkan_fill_bgra_batch(device, too_many_shadow_packet, gpu_pixels) != gpu.status_invalid() || gpu_pixels[0] != 996:
        let _destroy_too_many_native_shadows: Int = core.surface_v2_vulkan_device_destroy(device)
        return 73
    malformed_shadow_packet[0] = 2048
    malformed_shadow_packet[1] = 1024
    malformed_shadow_packet[13] = 4351
    var over_budget_pixels: []i32 = core.make_i32(2097152)
    over_budget_pixels[0] = 1432778632
    if core.surface_v2_vulkan_fill_bgra_batch(device, malformed_shadow_packet, over_budget_pixels) != gpu.status_unsupported() || over_budget_pixels[0] != 1432778632:
        let _destroy_large_shadow_budget: Int = core.surface_v2_vulkan_device_destroy(device)
        return 74
    malformed_shadow_packet[0] = 2
    malformed_shadow_packet[1] = 2
    malformed_shadow_packet[12] = 268435456
    malformed_shadow_packet[13] = 255
    gpu_pixels[0] = 992
    if core.surface_v2_vulkan_fill_bgra_batch(device, malformed_shadow_packet, gpu_pixels) != gpu.status_invalid() || gpu_pixels[0] != 992:
        let _destroy_malformed_radii: Int = core.surface_v2_vulkan_device_destroy(device)
        return 22
    var malformed_field: Int = 4
    while malformed_field < 14:
        malformed_shadow_packet[malformed_field] = 0
        malformed_field = malformed_field + 1
    malformed_shadow_packet[3] = 5
    malformed_shadow_packet[6] = 9
    malformed_shadow_packet[7] = 1
    gpu_pixels[0] = 993
    if core.surface_v2_vulkan_fill_bgra_batch(device, malformed_shadow_packet, gpu_pixels) != gpu.status_invalid() || gpu_pixels[0] != 993:
        let _destroy_malformed_scale: Int = core.surface_v2_vulkan_device_destroy(device)
        return 26
    malformed_field = 4
    while malformed_field < 14:
        malformed_shadow_packet[malformed_field] = 0
        malformed_field = malformed_field + 1
    malformed_shadow_packet[3] = 18
    malformed_shadow_packet[4] = 1
    malformed_shadow_packet[5] = 1
    malformed_shadow_packet[6] = -1
    gpu_pixels[0] = 994
    if core.surface_v2_vulkan_fill_bgra_batch(device, malformed_shadow_packet, gpu_pixels) != gpu.status_invalid() || gpu_pixels[0] != 994:
        let _destroy_malformed_affine: Int = core.surface_v2_vulkan_device_destroy(device)
        return 32
    malformed_field = 3
    while malformed_field < 25:
        malformed_shadow_packet[malformed_field] = 0
        malformed_field = malformed_field + 1
    malformed_shadow_packet[2] = 2
    malformed_shadow_packet[3] = 3
    malformed_shadow_packet[14] = 18
    malformed_shadow_packet[15] = 65536
    malformed_shadow_packet[17] = 32768
    malformed_shadow_packet[18] = 65536
    gpu_pixels[0] = 995
    if core.surface_v2_vulkan_fill_bgra_batch(device, malformed_shadow_packet, gpu_pixels) != gpu.status_invalid() || gpu_pixels[0] != 995:
        let _destroy_unclosed_affine: Int = core.surface_v2_vulkan_device_destroy(device)
        return 40
    malformed_shadow_packet[2] = 1
    gpu_pixels[0] = 0
    var packet: []i32 = core.make_i32(128)
    var command_scratch: []i32 = core.make_i32(384)
    if gpu.render_resource_display_list_vulkan(device, list, resources, gpu_pixels, command_scratch, packet, 2, 2) != gpu.status_ok():
        let _destroy_failed_mixed: Int = core.surface_v2_vulkan_device_destroy(device)
        return 4
    var pixel: Int = 0
    while pixel < 4:
        if gpu_pixels[pixel] != cpu.resource_byte_word(cpu_pixels, 0, pixel):
            let _destroy_mismatch_mixed: Int = core.surface_v2_vulkan_device_destroy(device)
            return 5
        pixel = pixel + 1
    if scene.display_list_begin(list, 100) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_glyph_run(), scene.ref_none(), glyph_payload) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_image(), scene.ref_none(), image_payload) != scene.error_ok() || scene.display_list_commit(list) != scene.error_ok():
        let _destroy_reverse_authoring: Int = core.surface_v2_vulkan_device_destroy(device)
        return 6
    glyph_entries[10] = 100
    image_entries[8] = 100
    pixel = 0
    while pixel < 4:
        cpu_pixels[pixel * 4] = 0
        cpu_pixels[pixel * 4 + 1] = 0
        cpu_pixels[pixel * 4 + 2] = 0
        cpu_pixels[pixel * 4 + 3] = 0
        gpu_pixels[pixel] = 0
        pixel = pixel + 1
    if cpu.render(cpu_target, list, resources) != scene.error_ok() || gpu.render_resource_display_list_vulkan(device, list, resources, gpu_pixels, command_scratch, packet, 2, 2) != gpu.status_ok():
        let _destroy_reverse_render: Int = core.surface_v2_vulkan_device_destroy(device)
        return 7
    pixel = 0
    while pixel < 4:
        if gpu_pixels[pixel] != cpu.resource_byte_word(cpu_pixels, 0, pixel):
            let _destroy_reverse_mismatch: Int = core.surface_v2_vulkan_device_destroy(device)
            return 8
        pixel = pixel + 1
    if scene.display_list_begin(list, 101) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_image(), scene.ref_none(), image_payload) != scene.error_ok():
        let _destroy_depth_authoring: Int = core.surface_v2_vulkan_device_destroy(device)
        return 9
    opacity_depth = 0
    while opacity_depth < 9:
        if scene.display_list_append_words(list, scene.display_op_push_opacity(), scene.ref_none(), opacity_payload) != scene.error_ok():
            let _destroy_depth_push: Int = core.surface_v2_vulkan_device_destroy(device)
            return 10
        opacity_depth = opacity_depth + 1
    if scene.display_list_append_words(list, scene.display_op_glyph_run(), scene.ref_none(), glyph_payload) != scene.error_ok():
        let _destroy_depth_glyph: Int = core.surface_v2_vulkan_device_destroy(device)
        return 11
    opacity_depth = 0
    while opacity_depth < 9:
        if scene.display_list_append_words(list, scene.display_op_pop_layer(), scene.ref_none(), empty_payload) != scene.error_ok():
            let _destroy_depth_pop: Int = core.surface_v2_vulkan_device_destroy(device)
            return 12
        opacity_depth = opacity_depth + 1
    if scene.display_list_commit(list) != scene.error_ok():
        let _destroy_depth_commit: Int = core.surface_v2_vulkan_device_destroy(device)
        return 13
    glyph_entries[10] = 101
    image_entries[8] = 101
    packet[0] = 12345
    gpu_pixels[0] = 777
    if gpu.render_resource_display_list_vulkan(device, list, resources, gpu_pixels, command_scratch, packet, 2, 2) != gpu.status_budget() || packet[0] != 12345 || gpu_pixels[0] != 777:
        let _destroy_depth_boundary: Int = core.surface_v2_vulkan_device_destroy(device)
        return 14
    shadow_payload[7] = 4161
    if scene.display_list_begin(list, 102) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_image(), scene.ref_none(), image_payload) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_shadow_rrect(), scene.ref_none(), shadow_payload) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_glyph_run(), scene.ref_none(), glyph_payload) != scene.error_ok() || scene.display_list_commit(list) != scene.error_ok():
        let _destroy_blur_authoring: Int = core.surface_v2_vulkan_device_destroy(device)
        return 15
    glyph_entries[10] = 102
    image_entries[8] = 102
    packet[0] = 23456
    gpu_pixels[0] = 888
    if gpu.render_resource_display_list_vulkan(device, list, resources, gpu_pixels, command_scratch, packet, 2, 2) != gpu.status_unsupported() || packet[0] != 23456 || gpu_pixels[0] != 888:
        let _destroy_blur_boundary: Int = core.surface_v2_vulkan_device_destroy(device)
        return 16
    shadow_payload[7] = 65
    shadow_payload[11] = 0
    shadow_payload[12] = 64
    shadow_payload[13] = 0
    shadow_payload[14] = 64
    if scene.display_list_begin(list, 103) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_image(), scene.ref_none(), image_payload) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_shadow_rrect(), scene.ref_none(), shadow_payload) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_glyph_run(), scene.ref_none(), glyph_payload) != scene.error_ok() || scene.display_list_commit(list) != scene.error_ok():
        let _destroy_fractional_authoring: Int = core.surface_v2_vulkan_device_destroy(device)
        return 19
    glyph_entries[10] = 103
    image_entries[8] = 103
    pixel = 0
    while pixel < 4:
        cpu_pixels[pixel * 4] = 0
        cpu_pixels[pixel * 4 + 1] = 0
        cpu_pixels[pixel * 4 + 2] = 0
        cpu_pixels[pixel * 4 + 3] = 0
        gpu_pixels[pixel] = 0
        pixel = pixel + 1
    if cpu.render(cpu_target, list, resources) != scene.error_ok() || gpu.render_resource_display_list_vulkan(device, list, resources, gpu_pixels, command_scratch, packet, 2, 2) != gpu.status_ok():
        let _destroy_fractional_render: Int = core.surface_v2_vulkan_device_destroy(device)
        return 20
    pixel = 0
    while pixel < 4:
        if gpu_pixels[pixel] != cpu.resource_byte_word(cpu_pixels, 0, pixel):
            let _destroy_fractional_mismatch: Int = core.surface_v2_vulkan_device_destroy(device)
            return 21
        pixel = pixel + 1
    transform_payload[0] = 131072
    transform_payload[3] = 131072
    transform_payload[4] = 0
    if scene.display_list_begin(list, 104) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_save(), scene.ref_none(), empty_payload) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_transform(), scene.ref_none(), transform_payload) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_image(), scene.ref_none(), image_payload) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_clip_path(), scene.ref_none(), path_payload) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_fill_path(), scene.ref_none(), path_payload) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_glyph_run(), scene.ref_none(), glyph_payload) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_restore(), scene.ref_none(), empty_payload) != scene.error_ok() || scene.display_list_commit(list) != scene.error_ok():
        let _destroy_scale_authoring: Int = core.surface_v2_vulkan_device_destroy(device)
        return 23
    glyph_entries[10] = 104
    image_entries[8] = 104
    image_entries[23] = 104
    pixel = 0
    while pixel < 4:
        cpu_pixels[pixel * 4] = 0
        cpu_pixels[pixel * 4 + 1] = 0
        cpu_pixels[pixel * 4 + 2] = 0
        cpu_pixels[pixel * 4 + 3] = 0
        gpu_pixels[pixel] = 0
        pixel = pixel + 1
    if cpu.render(cpu_target, list, resources) != scene.error_ok() || gpu.render_resource_display_list_vulkan(device, list, resources, gpu_pixels, command_scratch, packet, 2, 2) != gpu.status_ok():
        let _destroy_scale_render: Int = core.surface_v2_vulkan_device_destroy(device)
        return 24
    pixel = 0
    while pixel < 4:
        if gpu_pixels[pixel] != cpu.resource_byte_word(cpu_pixels, 0, pixel):
            let _destroy_scale_mismatch: Int = core.surface_v2_vulkan_device_destroy(device)
            return 25
        pixel = pixel + 1
    transform_payload[0] = 0
    transform_payload[1] = 65536
    transform_payload[2] = -65536
    transform_payload[3] = 0
    transform_payload[4] = 128
    if scene.display_list_begin(list, 105) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_save(), scene.ref_none(), empty_payload) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_transform(), scene.ref_none(), transform_payload) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_image(), scene.ref_none(), image_payload) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_restore(), scene.ref_none(), empty_payload) != scene.error_ok() || scene.display_list_commit(list) != scene.error_ok():
        let _destroy_affine_authoring: Int = core.surface_v2_vulkan_device_destroy(device)
        return 27
    image_entries[8] = 105
    pixel = 0
    while pixel < 4:
        cpu_pixels[pixel * 4] = 0
        cpu_pixels[pixel * 4 + 1] = 0
        cpu_pixels[pixel * 4 + 2] = 0
        cpu_pixels[pixel * 4 + 3] = 0
        gpu_pixels[pixel] = 0
        pixel = pixel + 1
    if cpu.render(cpu_target, list, resources) != scene.error_ok():
        let _destroy_affine_render: Int = core.surface_v2_vulkan_device_destroy(device)
        return 28
    if gpu.render_resource_display_list_vulkan(device, list, resources, gpu_pixels, command_scratch, packet, 2, 2) != gpu.status_ok():
        let _destroy_affine_gpu: Int = core.surface_v2_vulkan_device_destroy(device)
        return 30
    pixel = 0
    while pixel < 4:
        if gpu_pixels[pixel] != cpu.resource_byte_word(cpu_pixels, 0, pixel):
            let _destroy_affine_mismatch: Int = core.surface_v2_vulkan_device_destroy(device)
            return 29
        pixel = pixel + 1
    transform_payload[0] = 65536
    transform_payload[1] = 0
    transform_payload[2] = 32768
    transform_payload[3] = 65536
    transform_payload[4] = 0
    if scene.display_list_begin(list, 106) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_save(), scene.ref_none(), empty_payload) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_transform(), scene.ref_none(), transform_payload) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_image(), scene.ref_none(), image_payload) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_restore(), scene.ref_none(), empty_payload) != scene.error_ok() || scene.display_list_commit(list) != scene.error_ok():
        let _destroy_shear_authoring: Int = core.surface_v2_vulkan_device_destroy(device)
        return 33
    image_entries[8] = 106
    pixel = 0
    while pixel < 4:
        cpu_pixels[pixel * 4] = 0
        cpu_pixels[pixel * 4 + 1] = 0
        cpu_pixels[pixel * 4 + 2] = 0
        cpu_pixels[pixel * 4 + 3] = 0
        gpu_pixels[pixel] = 0
        pixel = pixel + 1
    if cpu.render(cpu_target, list, resources) != scene.error_ok() || gpu.render_resource_display_list_vulkan(device, list, resources, gpu_pixels, command_scratch, packet, 2, 2) != gpu.status_ok():
        let _destroy_shear_render: Int = core.surface_v2_vulkan_device_destroy(device)
        return 34
    pixel = 0
    while pixel < 4:
        if gpu_pixels[pixel] != cpu.resource_byte_word(cpu_pixels, 0, pixel):
            let _destroy_shear_mismatch: Int = core.surface_v2_vulkan_device_destroy(device)
            return 35
        pixel = pixel + 1
    if scene.display_list_begin(list, 107) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_save(), scene.ref_none(), empty_payload) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_transform(), scene.ref_none(), transform_payload) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_image(), scene.ref_none(), image_payload) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_glyph_run(), scene.ref_none(), glyph_payload) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_restore(), scene.ref_none(), empty_payload) != scene.error_ok() || scene.display_list_commit(list) != scene.error_ok():
        let _destroy_affine_mixed_authoring: Int = core.surface_v2_vulkan_device_destroy(device)
        return 36
    image_entries[8] = 107
    glyph_entries[10] = 107
    pixel = 0
    while pixel < 4:
        cpu_pixels[pixel * 4] = 0
        cpu_pixels[pixel * 4 + 1] = 0
        cpu_pixels[pixel * 4 + 2] = 0
        cpu_pixels[pixel * 4 + 3] = 0
        gpu_pixels[pixel] = 0
        pixel = pixel + 1
    if cpu.render(cpu_target, list, resources) != scene.error_ok():
        let _destroy_affine_mixed_cpu: Int = core.surface_v2_vulkan_device_destroy(device)
        return 37
    if gpu.render_resource_display_list_vulkan(device, list, resources, gpu_pixels, command_scratch, packet, 2, 2) != gpu.status_ok():
        let _destroy_affine_mixed_gpu: Int = core.surface_v2_vulkan_device_destroy(device)
        return 38
    pixel = 0
    while pixel < 4:
        if gpu_pixels[pixel] != cpu.resource_byte_word(cpu_pixels, 0, pixel):
            let _destroy_affine_mixed_mismatch: Int = core.surface_v2_vulkan_device_destroy(device)
            return 39
        pixel = pixel + 1
    if scene.display_list_begin(list, 108) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_save(), scene.ref_none(), empty_payload) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_transform(), scene.ref_none(), transform_payload) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_image(), scene.ref_none(), image_payload) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_fill_path(), scene.ref_none(), path_payload) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_glyph_run(), scene.ref_none(), glyph_payload) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_restore(), scene.ref_none(), empty_payload) != scene.error_ok() || scene.display_list_commit(list) != scene.error_ok():
        let _destroy_affine_path_authoring: Int = core.surface_v2_vulkan_device_destroy(device)
        return 41
    image_entries[8] = 108
    image_entries[23] = 108
    glyph_entries[10] = 108
    pixel = 0
    while pixel < 4:
        cpu_pixels[pixel * 4] = 0
        cpu_pixels[pixel * 4 + 1] = 0
        cpu_pixels[pixel * 4 + 2] = 0
        cpu_pixels[pixel * 4 + 3] = 0
        gpu_pixels[pixel] = 0
        pixel = pixel + 1
    if cpu.render(cpu_target, list, resources) != scene.error_ok():
        let _destroy_affine_path_cpu: Int = core.surface_v2_vulkan_device_destroy(device)
        return 42
    if gpu.render_resource_display_list_vulkan(device, list, resources, gpu_pixels, command_scratch, packet, 2, 2) != gpu.status_ok():
        let _destroy_affine_path_gpu: Int = core.surface_v2_vulkan_device_destroy(device)
        return 43
    pixel = 0
    while pixel < 4:
        if gpu_pixels[pixel] != cpu.resource_byte_word(cpu_pixels, 0, pixel):
            let _destroy_affine_path_mismatch: Int = core.surface_v2_vulkan_device_destroy(device)
            return 44
        pixel = pixel + 1
    if scene.display_list_begin(list, 109) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_save(), scene.ref_none(), empty_payload) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_transform(), scene.ref_none(), transform_payload) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_clip_path(), scene.ref_none(), path_payload) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_image(), scene.ref_none(), image_payload) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_fill_path(), scene.ref_none(), path_payload) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_glyph_run(), scene.ref_none(), glyph_payload) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_restore(), scene.ref_none(), empty_payload) != scene.error_ok() || scene.display_list_commit(list) != scene.error_ok():
        let _destroy_affine_clip_authoring: Int = core.surface_v2_vulkan_device_destroy(device)
        return 45
    image_entries[8] = 109
    image_entries[23] = 109
    glyph_entries[10] = 109
    pixel = 0
    while pixel < 4:
        cpu_pixels[pixel * 4] = 0
        cpu_pixels[pixel * 4 + 1] = 0
        cpu_pixels[pixel * 4 + 2] = 0
        cpu_pixels[pixel * 4 + 3] = 0
        gpu_pixels[pixel] = 0
        pixel = pixel + 1
    if cpu.render(cpu_target, list, resources) != scene.error_ok():
        let _destroy_affine_clip_cpu: Int = core.surface_v2_vulkan_device_destroy(device)
        return 46
    if gpu.render_resource_display_list_vulkan(device, list, resources, gpu_pixels, command_scratch, packet, 2, 2) != gpu.status_ok():
        let _destroy_affine_clip_gpu: Int = core.surface_v2_vulkan_device_destroy(device)
        return 47
    pixel = 0
    while pixel < 4:
        if gpu_pixels[pixel] != cpu.resource_byte_word(cpu_pixels, 0, pixel):
            let _destroy_affine_clip_mismatch: Int = core.surface_v2_vulkan_device_destroy(device)
            return 48
        pixel = pixel + 1
    if scene.display_list_begin(list, 110) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_save(), scene.ref_none(), empty_payload) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_transform(), scene.ref_none(), transform_payload) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_clip_path(), scene.ref_none(), path_payload) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_image(), scene.ref_none(), image_payload) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_fill_path(), scene.ref_none(), path_payload) != scene.error_ok():
        let _destroy_affine_stroke_authoring: Int = core.surface_v2_vulkan_device_destroy(device)
        return 49
    path_payload[13] = 64
    if scene.display_list_append_words(list, scene.display_op_stroke_path(), scene.ref_none(), path_payload) != scene.error_ok():
        let _destroy_affine_stroke_command: Int = core.surface_v2_vulkan_device_destroy(device)
        return 49
    path_payload[13] = 2
    if scene.display_list_append_words(list, scene.display_op_glyph_run(), scene.ref_none(), glyph_payload) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_restore(), scene.ref_none(), empty_payload) != scene.error_ok() || scene.display_list_commit(list) != scene.error_ok():
        let _destroy_affine_stroke_commit: Int = core.surface_v2_vulkan_device_destroy(device)
        return 49
    image_entries[8] = 110
    image_entries[23] = 110
    glyph_entries[10] = 110
    pixel = 0
    while pixel < 4:
        cpu_pixels[pixel * 4] = 0
        cpu_pixels[pixel * 4 + 1] = 0
        cpu_pixels[pixel * 4 + 2] = 0
        cpu_pixels[pixel * 4 + 3] = 0
        gpu_pixels[pixel] = 0
        pixel = pixel + 1
    if cpu.render(cpu_target, list, resources) != scene.error_ok():
        let _destroy_affine_stroke_cpu: Int = core.surface_v2_vulkan_device_destroy(device)
        return 50
    if gpu.render_resource_display_list_vulkan(device, list, resources, gpu_pixels, command_scratch, packet, 2, 2) != gpu.status_ok():
        let _destroy_affine_stroke_gpu: Int = core.surface_v2_vulkan_device_destroy(device)
        return 51
    pixel = 0
    while pixel < 4:
        if gpu_pixels[pixel] != cpu.resource_byte_word(cpu_pixels, 0, pixel):
            let _destroy_affine_stroke_mismatch: Int = core.surface_v2_vulkan_device_destroy(device)
            return 52
        pixel = pixel + 1
    path_payload[0] = 0
    path_payload[1] = 0
    path_payload[2] = 128
    path_payload[3] = 128
    path_payload[13] = 2
    if scene.display_list_begin(list, 117) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_save(), scene.ref_none(), empty_payload) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_transform(), scene.ref_none(), transform_payload) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_clip_path(), scene.ref_none(), path_payload) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_save(), scene.ref_none(), empty_payload) != scene.error_ok():
        let _destroy_nested_clip_authoring: Int = core.surface_v2_vulkan_device_destroy(device)
        return 53
    path_payload[0] = 64
    path_payload[2] = 64
    if scene.display_list_append_words(list, scene.display_op_clip_path(), scene.ref_none(), path_payload) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_restore(), scene.ref_none(), empty_payload) != scene.error_ok():
        let _destroy_nested_clip_scope: Int = core.surface_v2_vulkan_device_destroy(device)
        return 53
    path_payload[0] = 0
    path_payload[2] = 128
    if scene.display_list_append_words(list, scene.display_op_fill_path(), scene.ref_none(), path_payload) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_restore(), scene.ref_none(), empty_payload) != scene.error_ok() || scene.display_list_commit(list) != scene.error_ok():
        let _destroy_nested_clip_commit: Int = core.surface_v2_vulkan_device_destroy(device)
        return 53
    image_entries[23] = 117
    pixel = 0
    while pixel < 4:
        cpu_pixels[pixel * 4] = 0
        cpu_pixels[pixel * 4 + 1] = 0
        cpu_pixels[pixel * 4 + 2] = 0
        cpu_pixels[pixel * 4 + 3] = 0
        gpu_pixels[pixel] = 0
        pixel = pixel + 1
    if cpu.render(cpu_target, list, resources) != scene.error_ok():
        let _destroy_nested_clip_cpu: Int = core.surface_v2_vulkan_device_destroy(device)
        return 54
    if gpu.render_resource_display_list_vulkan(device, list, resources, gpu_pixels, command_scratch, packet, 2, 2) != gpu.status_ok():
        let _destroy_nested_clip_gpu: Int = core.surface_v2_vulkan_device_destroy(device)
        return 55
    pixel = 0
    while pixel < 4:
        if gpu_pixels[pixel] != cpu.resource_byte_word(cpu_pixels, 0, pixel):
            let _destroy_nested_clip_mismatch: Int = core.surface_v2_vulkan_device_destroy(device)
            return 56
        pixel = pixel + 1
    var nested_clip_rect_payload: []i32 = core.make_i32(4)
    nested_clip_rect_payload[2] = 64
    nested_clip_rect_payload[3] = 64
    var nested_clip_rrect_payload: []i32 = core.make_i32(8)
    nested_clip_rrect_payload[2] = 128
    nested_clip_rrect_payload[3] = 128
    nested_clip_rrect_payload[4] = 64
    nested_clip_rrect_payload[5] = 64
    nested_clip_rrect_payload[6] = 64
    nested_clip_rrect_payload[7] = 64
    var nested_fill_payload: []i32 = core.make_i32(13)
    nested_fill_payload[2] = 128
    nested_fill_payload[3] = 128
    nested_fill_payload[4] = 1
    nested_fill_payload[5] = 45
    nested_fill_payload[6] = 95
    nested_fill_payload[7] = 145
    nested_fill_payload[8] = 255
    nested_fill_payload[9] = 64
    nested_fill_payload[10] = 64
    nested_fill_payload[11] = 64
    nested_fill_payload[12] = 64
    path_payload[0] = 64
    path_payload[1] = 0
    path_payload[2] = 64
    path_payload[3] = 128
    path_payload[12] = scene.display_pack_rgba(180, 70, 30, 255)
    if scene.display_list_begin(list, 118) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_save(), scene.ref_none(), empty_payload) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_transform(), scene.ref_none(), transform_payload) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_save(), scene.ref_none(), empty_payload) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_clip_rect(), scene.ref_none(), nested_clip_rect_payload) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_fill_rrect(), scene.ref_none(), nested_fill_payload) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_restore(), scene.ref_none(), empty_payload) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_fill_path(), scene.ref_none(), path_payload) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_restore(), scene.ref_none(), empty_payload) != scene.error_ok() || scene.display_list_commit(list) != scene.error_ok():
        let _destroy_nested_rect_authoring: Int = core.surface_v2_vulkan_device_destroy(device)
        return 59
    image_entries[23] = 118
    pixel = 0
    while pixel < 4:
        cpu_pixels[pixel * 4] = 0
        cpu_pixels[pixel * 4 + 1] = 0
        cpu_pixels[pixel * 4 + 2] = 0
        cpu_pixels[pixel * 4 + 3] = 0
        gpu_pixels[pixel] = 0
        pixel = pixel + 1
    if cpu.render(cpu_target, list, resources) != scene.error_ok():
        let _destroy_nested_rect_cpu: Int = core.surface_v2_vulkan_device_destroy(device)
        return 60
    if gpu.render_resource_display_list_vulkan(device, list, resources, gpu_pixels, command_scratch, packet, 2, 2) != gpu.status_ok():
        let _destroy_nested_rect_gpu: Int = core.surface_v2_vulkan_device_destroy(device)
        return 61
    pixel = 0
    while pixel < 4:
        if gpu_pixels[pixel] != cpu.resource_byte_word(cpu_pixels, 0, pixel):
            let _destroy_nested_rect_mismatch: Int = core.surface_v2_vulkan_device_destroy(device)
            return 62
        pixel = pixel + 1
    if scene.display_list_begin(list, 119) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_save(), scene.ref_none(), empty_payload) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_transform(), scene.ref_none(), transform_payload) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_save(), scene.ref_none(), empty_payload) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_clip_rrect(), scene.ref_none(), nested_clip_rrect_payload) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_fill_rrect(), scene.ref_none(), nested_fill_payload) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_restore(), scene.ref_none(), empty_payload) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_fill_path(), scene.ref_none(), path_payload) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_restore(), scene.ref_none(), empty_payload) != scene.error_ok() || scene.display_list_commit(list) != scene.error_ok():
        let _destroy_nested_rrect_authoring: Int = core.surface_v2_vulkan_device_destroy(device)
        return 63
    image_entries[23] = 119
    pixel = 0
    while pixel < 4:
        cpu_pixels[pixel * 4] = 0
        cpu_pixels[pixel * 4 + 1] = 0
        cpu_pixels[pixel * 4 + 2] = 0
        cpu_pixels[pixel * 4 + 3] = 0
        gpu_pixels[pixel] = 0
        pixel = pixel + 1
    if cpu.render(cpu_target, list, resources) != scene.error_ok():
        let _destroy_nested_rrect_cpu: Int = core.surface_v2_vulkan_device_destroy(device)
        return 64
    if gpu.render_resource_display_list_vulkan(device, list, resources, gpu_pixels, command_scratch, packet, 2, 2) != gpu.status_ok():
        let _destroy_nested_rrect_gpu: Int = core.surface_v2_vulkan_device_destroy(device)
        return 65
    pixel = 0
    while pixel < 4:
        if gpu_pixels[pixel] != cpu.resource_byte_word(cpu_pixels, 0, pixel):
            let _destroy_nested_rrect_mismatch: Int = core.surface_v2_vulkan_device_destroy(device)
            return 66
        pixel = pixel + 1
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
    if scene.display_list_begin(list, 120) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_shadow_rrect(), scene.ref_none(), shadow_payload) != scene.error_ok() || scene.display_list_commit(list) != scene.error_ok():
        let _destroy_radius_sixty_four_authoring: Int = core.surface_v2_vulkan_device_destroy(device)
        return 67
    var large_cpu_pixels: []u8 = core.make_u8(256)
    var large_cpu_scratch: []u8 = core.make_u8(1024)
    var large_cpu_clips: []i32 = core.make_i32(97)
    var large_cpu_target: cpu.CpuSurface = cpu.init(large_cpu_pixels, large_cpu_scratch, large_cpu_clips, 8, 8, 32)
    var large_gpu_pixels: []i32 = core.make_i32(64)
    if cpu.render(large_cpu_target, list, resources) != scene.error_ok():
        let _destroy_radius_sixty_four_cpu: Int = core.surface_v2_vulkan_device_destroy(device)
        return 68
    if gpu.render_resource_display_list_vulkan(device, list, resources, large_gpu_pixels, command_scratch, packet, 8, 8) != gpu.status_ok():
        let _destroy_radius_sixty_four_gpu: Int = core.surface_v2_vulkan_device_destroy(device)
        return 69
    pixel = 0
    while pixel < 64:
        if large_gpu_pixels[pixel] != cpu.resource_byte_word(large_cpu_pixels, 0, pixel):
            let _destroy_radius_sixty_four_mismatch: Int = core.surface_v2_vulkan_device_destroy(device)
            return 70
        pixel = pixel + 1
    if scene.display_list_begin(list, 121) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_shadow_rrect(), scene.ref_none(), shadow_payload) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_shadow_rrect(), scene.ref_none(), shadow_payload) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_shadow_rrect(), scene.ref_none(), shadow_payload) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_shadow_rrect(), scene.ref_none(), shadow_payload) != scene.error_ok() || scene.display_list_commit(list) != scene.error_ok():
        let _destroy_four_large_authoring: Int = core.surface_v2_vulkan_device_destroy(device)
        return 71
    pixel = 0
    while pixel < 64:
        large_cpu_pixels[pixel * 4] = 0
        large_cpu_pixels[pixel * 4 + 1] = 0
        large_cpu_pixels[pixel * 4 + 2] = 0
        large_cpu_pixels[pixel * 4 + 3] = 0
        large_gpu_pixels[pixel] = 0
        pixel = pixel + 1
    if cpu.render(large_cpu_target, list, resources) != scene.error_ok() || gpu.render_resource_display_list_vulkan(device, list, resources, large_gpu_pixels, command_scratch, packet, 8, 8) != gpu.status_ok():
        let _destroy_four_large_render: Int = core.surface_v2_vulkan_device_destroy(device)
        return 72
    pixel = 0
    while pixel < 64:
        if large_gpu_pixels[pixel] != cpu.resource_byte_word(large_cpu_pixels, 0, pixel):
            let _destroy_four_large_mismatch: Int = core.surface_v2_vulkan_device_destroy(device)
            return 75
        pixel = pixel + 1
    if scene.display_list_begin(list, 122) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_shadow_rrect(), scene.ref_none(), shadow_payload) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_shadow_rrect(), scene.ref_none(), shadow_payload) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_shadow_rrect(), scene.ref_none(), shadow_payload) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_shadow_rrect(), scene.ref_none(), shadow_payload) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_shadow_rrect(), scene.ref_none(), shadow_payload) != scene.error_ok() || scene.display_list_commit(list) != scene.error_ok():
        let _destroy_five_large_authoring: Int = core.surface_v2_vulkan_device_destroy(device)
        return 76
    packet[0] = 19088743
    large_gpu_pixels[0] = 1985229328
    if gpu.render_resource_display_list_vulkan(device, list, resources, large_gpu_pixels, command_scratch, packet, 8, 8) != gpu.status_unsupported() || packet[0] != 19088743 || large_gpu_pixels[0] != 1985229328:
        let _destroy_five_large_boundary: Int = core.surface_v2_vulkan_device_destroy(device)
        return 77
    if core.surface_v2_vulkan_device_destroy(device) != gpu.status_ok():
        return 17
    return 42
`)

func TestSurfaceVulkanRendersMixedImageAndGlyphResourcesInPaintOrder(t *testing.T) {
	t.Parallel()
	stdout, exitCode := fixtureVulkanRendersMixedImageAndGlyphResourcesInPaintOrder.run(t)
	if stdout != "" || exitCode != 42 {
		t.Fatalf("Vulkan mixed image/glyph resource order mismatch: stdout=%q exit=%d", stdout, exitCode)
	}
}

var fixtureVulkanRendersStudioOpacityRoundedFillExactlyLikeCPU = vulkanFixtures.register(
	`module app.main
import lib.core.scene as scene
import lib.core.surface_renderer as cpu
import lib.core.surface_gpu as gpu

func main() -> Int
uses alloc, mem, surface:
    var words: []i32 = core.make_i32(512)
    var spans: []i32 = core.make_i32(16)
    var list: scene.DisplayList = scene.display_list_init(words, spans)
    var empty_payload: []i32 = core.make_i32(0)
    var opacity_payload: []i32 = core.make_i32(1)
    opacity_payload[0] = 160
    var clip_payload: []i32 = core.make_i32(8)
    clip_payload[2] = 128
    clip_payload[3] = 128
    clip_payload[4] = 64
    clip_payload[5] = 64
    clip_payload[6] = 64
    clip_payload[7] = 64
    var rounded_payload: []i32 = core.make_i32(13)
    rounded_payload[2] = 128
    rounded_payload[3] = 128
    rounded_payload[4] = 1
    rounded_payload[5] = 70
    rounded_payload[6] = 110
    rounded_payload[7] = 150
    rounded_payload[8] = 255
    rounded_payload[9] = 64
    rounded_payload[10] = 64
    rounded_payload[11] = 64
    rounded_payload[12] = 64
    var gradient_payload: []i32 = core.make_i32(18)
    gradient_payload[0] = 2
    gradient_payload[3] = 128
    gradient_payload[4] = 128
    gradient_payload[7] = 128
    gradient_payload[9] = scene.display_pack_rgba(10, 30, 50, 255)
    gradient_payload[11] = scene.display_pack_rgba(210, 160, 110, 255)
    gradient_payload[12] = 65536
    gradient_payload[13] = 1
    var border_payload: []i32 = core.make_i32(13)
    border_payload[2] = 128
    border_payload[3] = 128
    border_payload[4] = 64
    border_payload[5] = 55
    border_payload[6] = 95
    border_payload[7] = 135
    border_payload[8] = 255
    border_payload[9] = 64
    border_payload[10] = 64
    border_payload[11] = 64
    border_payload[12] = 64
    var shadow_payload: []i32 = core.make_i32(15)
    shadow_payload[2] = 128
    shadow_payload[3] = 128
    shadow_payload[4] = scene.display_pack_rgba(20, 30, 40, 180)
    shadow_payload[9] = 2
    shadow_payload[10] = 255
    shadow_payload[11] = 64
    shadow_payload[12] = 64
    shadow_payload[13] = 64
    shadow_payload[14] = 64
    if scene.display_list_begin(list, 123) != scene.error_ok():
        return 1
    if scene.display_list_append_words(list, scene.display_op_save(), scene.ref_none(), empty_payload) != scene.error_ok():
        return 11
    if scene.display_list_append_words(list, scene.display_op_push_opacity(), scene.ref_none(), opacity_payload) != scene.error_ok():
        return 12
    if scene.display_list_append_words(list, scene.display_op_clip_rrect(), scene.ref_none(), clip_payload) != scene.error_ok():
        return 13
    if scene.display_list_append_words(list, scene.display_op_fill_rrect(), scene.ref_none(), rounded_payload) != scene.error_ok():
        return 14
    if scene.display_list_append_words(list, scene.display_op_gradient_rrect(), scene.ref_none(), gradient_payload) != scene.error_ok():
        return 19
    if scene.display_list_append_words(list, scene.display_op_border_rrect(), scene.ref_none(), border_payload) != scene.error_ok():
        return 20
    if scene.display_list_append_words(list, scene.display_op_shadow_rrect(), scene.ref_none(), shadow_payload) != scene.error_ok():
        return 15
    if scene.display_list_append_words(list, scene.display_op_pop_layer(), scene.ref_none(), empty_payload) != scene.error_ok():
        return 16
    if scene.display_list_append_words(list, scene.display_op_restore(), scene.ref_none(), empty_payload) != scene.error_ok():
        return 17
    if scene.display_list_commit(list) != scene.error_ok():
        return 18

    var empty_words: []i32 = core.make_i32(0)
    var empty_bytes: []u8 = core.make_u8(0)
    let resources: cpu.FrameResources = cpu.frame_resources(empty_words, empty_bytes, 0, empty_words, empty_bytes, 0)
    var cpu_pixels: []u8 = core.make_u8(16)
    var cpu_scratch: []u8 = core.make_u8(128)
    var cpu_clips: []i32 = core.make_i32(128)
    var cpu_target: cpu.CpuSurface = cpu.init(cpu_pixels, cpu_scratch, cpu_clips, 2, 2, 8)
    if cpu.render(cpu_target, list, resources) != scene.error_ok():
        return 2
    var device: []i32 = core.make_i32(4)
    if core.surface_v2_vulkan_device_create(device) != gpu.status_ok():
        return 3
    var gpu_pixels: []i32 = core.make_i32(4)
    var command_scratch: []i32 = core.make_i32(256)
    var packet: []i32 = core.make_i32(64)
    let render_status: Int = gpu.render_resource_display_list_vulkan(device, list, resources, gpu_pixels, command_scratch, packet, 2, 2)
    if render_status != gpu.status_ok():
        let _destroy_render_failure: Int = core.surface_v2_vulkan_device_destroy(device)
        return 70 + render_status
    var pixel: Int = 0
    while pixel < 4:
        if gpu_pixels[pixel] != cpu.resource_byte_word(cpu_pixels, 0, pixel):
            let _destroy_pixel_mismatch: Int = core.surface_v2_vulkan_device_destroy(device)
            return 5
        pixel = pixel + 1
    if core.surface_v2_vulkan_device_destroy(device) != gpu.status_ok():
        return 6
    return 42
`)

func TestSurfaceVulkanRendersStudioOpacityRoundedFillExactlyLikeCPU(t *testing.T) {
	t.Parallel()
	stdout, exitCode := fixtureVulkanRendersStudioOpacityRoundedFillExactlyLikeCPU.run(t)
	if stdout != "" || exitCode != 42 {
		t.Fatalf("Vulkan Studio opacity rounded fill mismatch: stdout=%q exit=%d", stdout, exitCode)
	}
}

var fixtureVulkanRendersAffineRoundedFillExactlyLikeCPU = vulkanFixtures.register(`module app.main
import lib.core.scene as scene
import lib.core.surface_renderer as cpu
import lib.core.surface_gpu as gpu

func main() -> Int
uses alloc, mem, surface:
    var words: []i32 = core.make_i32(256)
    var spans: []i32 = core.make_i32(16)
    var list: scene.DisplayList = scene.display_list_init(words, spans)
    var image_payload: []i32 = core.make_i32(18)
    image_payload[2] = 128
    image_payload[3] = 128
    image_payload[4] = 3
    var hash_index: Int = 0
    while hash_index < 8:
        image_payload[5 + hash_index] = 7101 + hash_index * 67
        hash_index = hash_index + 1
    image_payload[13] = 2
    image_payload[14] = 2
    image_payload[17] = 1
    var rounded_payload: []i32 = core.make_i32(13)
    rounded_payload[2] = 128
    rounded_payload[3] = 128
    rounded_payload[4] = 1
    rounded_payload[5] = 70
    rounded_payload[6] = 110
    rounded_payload[7] = 150
    rounded_payload[8] = 255
    rounded_payload[9] = 64
    rounded_payload[10] = 64
    rounded_payload[11] = 64
    rounded_payload[12] = 64
    var transform_payload: []i32 = core.make_i32(6)
    transform_payload[0] = 65536
    transform_payload[2] = 32768
    transform_payload[3] = 65536
    transform_payload[4] = 64
    var empty_payload: []i32 = core.make_i32(0)
    if scene.display_list_begin(list, 111) != scene.error_ok():
        return 11
    if scene.display_list_append_words(list, scene.display_op_save(), scene.ref_none(), empty_payload) != scene.error_ok():
        return 12
    if scene.display_list_append_words(list, scene.display_op_transform(), scene.ref_none(), transform_payload) != scene.error_ok():
        return 13
    if scene.display_list_append_words(list, scene.display_op_image(), scene.ref_none(), image_payload) != scene.error_ok():
        return 14
    if scene.display_list_append_words(list, scene.display_op_fill_rrect(), scene.ref_none(), rounded_payload) != scene.error_ok():
        return 15
    if scene.display_list_append_words(list, scene.display_op_restore(), scene.ref_none(), empty_payload) != scene.error_ok():
        return 16
    if scene.display_list_commit(list) != scene.error_ok():
        return 17
    var glyph_entries: []i32 = core.make_i32(0)
    var glyph_pixels: []u8 = core.make_u8(0)
    var image_entries: []i32 = core.make_i32(15)
    hash_index = 0
    while hash_index < 8:
        image_entries[hash_index] = 7101 + hash_index * 67
        hash_index = hash_index + 1
    image_entries[8] = 111
    image_entries[9] = 2
    image_entries[10] = 2
    image_entries[11] = 8
    image_entries[13] = 16
    image_entries[14] = cpu.image_format_bgra8_premultiplied()
    var image_pixels: []u8 = core.make_u8(16)
    image_pixels[0] = 20
    image_pixels[1] = 30
    image_pixels[2] = 40
    image_pixels[3] = 255
    image_pixels[4] = 50
    image_pixels[5] = 60
    image_pixels[6] = 70
    image_pixels[7] = 255
    image_pixels[8] = 80
    image_pixels[9] = 90
    image_pixels[10] = 100
    image_pixels[11] = 255
    image_pixels[12] = 110
    image_pixels[13] = 120
    image_pixels[14] = 130
    image_pixels[15] = 255
    let resources: cpu.FrameResources = cpu.frame_resources(glyph_entries, glyph_pixels, 0, image_entries, image_pixels, 1)

    var cpu_pixels: []u8 = core.make_u8(16)
    var cpu_scratch: []u8 = core.make_u8(64)
    var cpu_clips: []i32 = core.make_i32(64)
    var cpu_target: cpu.CpuSurface = cpu.init(cpu_pixels, cpu_scratch, cpu_clips, 2, 2, 8)
    if cpu.render(cpu_target, list, resources) != scene.error_ok():
        return 2
    var device: []i32 = core.make_i32(4)
    if core.surface_v2_vulkan_device_create(device) != gpu.status_ok():
        return 3
    var gpu_pixels: []i32 = core.make_i32(4)
    var packet: []i32 = core.make_i32(64)
    var command_scratch: []i32 = core.make_i32(256)
    if gpu.render_resource_display_list_vulkan(device, list, resources, gpu_pixels, command_scratch, packet, 2, 2) != gpu.status_ok():
        let _destroy_render_failure: Int = core.surface_v2_vulkan_device_destroy(device)
        return 4
    var pixel: Int = 0
    while pixel < 4:
        if gpu_pixels[pixel] != cpu.resource_byte_word(cpu_pixels, 0, pixel):
            let _destroy_pixel_mismatch: Int = core.surface_v2_vulkan_device_destroy(device)
            return 5
        pixel = pixel + 1
    var malformed_rounded_packet: []i32 = core.make_i32(14)
    malformed_rounded_packet[0] = 2
    malformed_rounded_packet[1] = 2
    malformed_rounded_packet[2] = 1
    malformed_rounded_packet[3] = 10
    malformed_rounded_packet[6] = 2
    malformed_rounded_packet[7] = 2
    malformed_rounded_packet[8] = 150 + 110 * 256 + 70 * 65536 - 16777216
    malformed_rounded_packet[9] = 1
    malformed_rounded_packet[10] = 1
    malformed_rounded_packet[12] = 1
    malformed_rounded_packet[13] = 1
    gpu_pixels[0] = 778
    if core.surface_v2_vulkan_fill_bgra_batch(device, malformed_rounded_packet, gpu_pixels) != gpu.status_invalid() || gpu_pixels[0] != 778:
        let _destroy_native_boundary: Int = core.surface_v2_vulkan_device_destroy(device)
        return 7
    if scene.display_list_begin(list, 112) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_image(), scene.ref_none(), image_payload) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_fill_rrect(), scene.ref_none(), rounded_payload) != scene.error_ok() || scene.display_list_commit(list) != scene.error_ok():
        let _destroy_public_boundary_authoring: Int = core.surface_v2_vulkan_device_destroy(device)
        return 8
    image_entries[8] = 112
    pixel = 0
    while pixel < 4:
        cpu_pixels[pixel * 4] = 0
        cpu_pixels[pixel * 4 + 1] = 0
        cpu_pixels[pixel * 4 + 2] = 0
        cpu_pixels[pixel * 4 + 3] = 0
        gpu_pixels[pixel] = 0
        pixel = pixel + 1
    if cpu.render(cpu_target, list, resources) != scene.error_ok() || gpu.render_resource_display_list_vulkan(device, list, resources, gpu_pixels, command_scratch, packet, 2, 2) != gpu.status_ok():
        let _destroy_public_boundary: Int = core.surface_v2_vulkan_device_destroy(device)
        return 9
    pixel = 0
    while pixel < 4:
        if gpu_pixels[pixel] != cpu.resource_byte_word(cpu_pixels, 0, pixel):
            let _destroy_public_pixel_mismatch: Int = core.surface_v2_vulkan_device_destroy(device)
            return 10
        pixel = pixel + 1
    rounded_payload[4] = 0
    if scene.display_list_begin(list, 113) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_image(), scene.ref_none(), image_payload) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_fill_rrect(), scene.ref_none(), rounded_payload) != scene.error_ok() || scene.display_list_commit(list) != scene.error_ok():
        let _destroy_noncanonical_authoring: Int = core.surface_v2_vulkan_device_destroy(device)
        return 18
    image_entries[8] = 113
    packet[0] = 12345
    gpu_pixels[0] = 779
    if gpu.render_resource_display_list_vulkan(device, list, resources, gpu_pixels, command_scratch, packet, 2, 2) != gpu.status_unsupported() || packet[0] != 12345 || gpu_pixels[0] != 779:
        let _destroy_noncanonical_boundary: Int = core.surface_v2_vulkan_device_destroy(device)
        return 19
    if core.surface_v2_vulkan_device_destroy(device) != gpu.status_ok():
        return 6
    return 42
`)

func TestSurfaceVulkanRendersAffineRoundedFillExactlyLikeCPU(t *testing.T) {
	t.Parallel()
	stdout, exitCode := fixtureVulkanRendersAffineRoundedFillExactlyLikeCPU.run(t)
	if stdout != "" || exitCode != 42 {
		t.Fatalf("Vulkan affine rounded fill mismatch: stdout=%q exit=%d", stdout, exitCode)
	}
}

var fixtureVulkanRendersAffineLinearGradientExactlyLikeCPU = vulkanFixtures.register(
	`module app.main
import lib.core.scene as scene
import lib.core.surface_renderer as cpu
import lib.core.surface_gpu as gpu

func main() -> Int
uses alloc, mem, surface:
    var words: []i32 = core.make_i32(256)
    var spans: []i32 = core.make_i32(16)
    var list: scene.DisplayList = scene.display_list_init(words, spans)
    var transform_payload: []i32 = core.make_i32(6)
    transform_payload[0] = 65536
    transform_payload[2] = 32768
    transform_payload[3] = 65536
    transform_payload[4] = 64
    var gradient_payload: []i32 = core.make_i32(18)
    gradient_payload[0] = 2
    gradient_payload[3] = 128
    gradient_payload[4] = 128
    gradient_payload[7] = 128
    gradient_payload[9] = scene.display_pack_rgba(10, 30, 50, 255)
    gradient_payload[11] = scene.display_pack_rgba(210, 160, 110, 255)
    gradient_payload[12] = 65536
    gradient_payload[13] = 1
    var empty_payload: []i32 = core.make_i32(0)
    if scene.display_list_begin(list, 113) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_save(), scene.ref_none(), empty_payload) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_transform(), scene.ref_none(), transform_payload) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_gradient_rrect(), scene.ref_none(), gradient_payload) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_restore(), scene.ref_none(), empty_payload) != scene.error_ok() || scene.display_list_commit(list) != scene.error_ok():
        return 1

    var empty_words: []i32 = core.make_i32(0)
    var empty_bytes: []u8 = core.make_u8(0)
    let resources: cpu.FrameResources = cpu.frame_resources(empty_words, empty_bytes, 0, empty_words, empty_bytes, 0)
    var cpu_pixels: []u8 = core.make_u8(16)
    var cpu_scratch: []u8 = core.make_u8(64)
    var cpu_clips: []i32 = core.make_i32(64)
    var cpu_target: cpu.CpuSurface = cpu.init(cpu_pixels, cpu_scratch, cpu_clips, 2, 2, 8)
    if cpu.render(cpu_target, list, resources) != scene.error_ok():
        return 2
    var device: []i32 = core.make_i32(4)
    if core.surface_v2_vulkan_device_create(device) != gpu.status_ok():
        return 3
    var gpu_pixels: []i32 = core.make_i32(4)
    var command_scratch: []i32 = core.make_i32(64)
    if gpu.render_opaque_fill_display_list_vulkan(device, list, gpu_pixels, command_scratch, 2, 2) != gpu.status_ok():
        let _destroy_render_failure: Int = core.surface_v2_vulkan_device_destroy(device)
        return 4
    var pixel: Int = 0
    while pixel < 4:
        if gpu_pixels[pixel] != cpu.resource_byte_word(cpu_pixels, 0, pixel):
            let _destroy_pixel_mismatch: Int = core.surface_v2_vulkan_device_destroy(device)
            return 5
        pixel = pixel + 1
    if core.surface_v2_vulkan_device_destroy(device) != gpu.status_ok():
        return 6
    return 42
`)

func TestSurfaceVulkanRendersAffineLinearGradientExactlyLikeCPU(t *testing.T) {
	t.Parallel()
	stdout, exitCode := fixtureVulkanRendersAffineLinearGradientExactlyLikeCPU.run(t)
	if stdout != "" || exitCode != 42 {
		t.Fatalf("Vulkan affine linear gradient mismatch: stdout=%q exit=%d", stdout, exitCode)
	}
}

var fixtureVulkanRendersAffineRoundedBorderExactlyLikeCPU = vulkanFixtures.register(`module app.main
import lib.core.scene as scene
import lib.core.surface_renderer as cpu
import lib.core.surface_gpu as gpu

func main() -> Int
uses alloc, mem, surface:
    var words: []i32 = core.make_i32(256)
    var spans: []i32 = core.make_i32(16)
    var list: scene.DisplayList = scene.display_list_init(words, spans)
    var transform_payload: []i32 = core.make_i32(6)
    transform_payload[0] = 65536
    transform_payload[2] = 32768
    transform_payload[3] = 65536
    transform_payload[4] = 64
    var border_payload: []i32 = core.make_i32(13)
    border_payload[2] = 128
    border_payload[3] = 128
    border_payload[4] = 64
    border_payload[5] = 55
    border_payload[6] = 95
    border_payload[7] = 135
    border_payload[8] = 255
    border_payload[9] = 64
    border_payload[10] = 64
    border_payload[11] = 64
    border_payload[12] = 64
    var empty_payload: []i32 = core.make_i32(0)
    if scene.display_list_begin(list, 114) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_save(), scene.ref_none(), empty_payload) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_transform(), scene.ref_none(), transform_payload) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_border_rrect(), scene.ref_none(), border_payload) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_restore(), scene.ref_none(), empty_payload) != scene.error_ok() || scene.display_list_commit(list) != scene.error_ok():
        return 1

    var empty_words: []i32 = core.make_i32(0)
    var empty_bytes: []u8 = core.make_u8(0)
    let resources: cpu.FrameResources = cpu.frame_resources(empty_words, empty_bytes, 0, empty_words, empty_bytes, 0)
    var cpu_pixels: []u8 = core.make_u8(16)
    var cpu_scratch: []u8 = core.make_u8(64)
    var cpu_clips: []i32 = core.make_i32(64)
    var cpu_target: cpu.CpuSurface = cpu.init(cpu_pixels, cpu_scratch, cpu_clips, 2, 2, 8)
    if cpu.render(cpu_target, list, resources) != scene.error_ok():
        return 2
    var device: []i32 = core.make_i32(4)
    if core.surface_v2_vulkan_device_create(device) != gpu.status_ok():
        return 3
    var gpu_pixels: []i32 = core.make_i32(4)
    var command_scratch: []i32 = core.make_i32(64)
    if gpu.render_opaque_fill_display_list_vulkan(device, list, gpu_pixels, command_scratch, 2, 2) != gpu.status_ok():
        let _destroy_render_failure: Int = core.surface_v2_vulkan_device_destroy(device)
        return 4
    var pixel: Int = 0
    while pixel < 4:
        if gpu_pixels[pixel] != cpu.resource_byte_word(cpu_pixels, 0, pixel):
            let _destroy_pixel_mismatch: Int = core.surface_v2_vulkan_device_destroy(device)
            return 5
        pixel = pixel + 1
    if core.surface_v2_vulkan_device_destroy(device) != gpu.status_ok():
        return 6
    return 42
`)

func TestSurfaceVulkanRendersAffineRoundedBorderExactlyLikeCPU(t *testing.T) {
	t.Parallel()
	stdout, exitCode := fixtureVulkanRendersAffineRoundedBorderExactlyLikeCPU.run(t)
	if stdout != "" || exitCode != 42 {
		t.Fatalf("Vulkan affine rounded border mismatch: stdout=%q exit=%d", stdout, exitCode)
	}
}

var fixtureVulkanRendersAffineRoundedShadowExactlyLikeCPU = vulkanFixtures.register(`module app.main
import lib.core.scene as scene
import lib.core.surface_renderer as cpu
import lib.core.surface_gpu as gpu

func main() -> Int
uses alloc, mem, surface:
    var words: []i32 = core.make_i32(256)
    var spans: []i32 = core.make_i32(16)
    var list: scene.DisplayList = scene.display_list_init(words, spans)
    var transform_payload: []i32 = core.make_i32(6)
    transform_payload[0] = 65536
    transform_payload[2] = 32768
    transform_payload[3] = 65536
    transform_payload[4] = 64
    var shadow_payload: []i32 = core.make_i32(15)
    shadow_payload[2] = 128
    shadow_payload[3] = 128
    shadow_payload[4] = scene.display_pack_rgba(35, 75, 115, 200)
    shadow_payload[9] = 2
    shadow_payload[10] = 255
    shadow_payload[11] = 64
    shadow_payload[12] = 64
    shadow_payload[13] = 64
    shadow_payload[14] = 64
    var empty_payload: []i32 = core.make_i32(0)
    if scene.display_list_begin(list, 115) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_save(), scene.ref_none(), empty_payload) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_transform(), scene.ref_none(), transform_payload) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_shadow_rrect(), scene.ref_none(), shadow_payload) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_restore(), scene.ref_none(), empty_payload) != scene.error_ok() || scene.display_list_commit(list) != scene.error_ok():
        return 1

    var empty_words: []i32 = core.make_i32(0)
    var empty_bytes: []u8 = core.make_u8(0)
    let resources: cpu.FrameResources = cpu.frame_resources(empty_words, empty_bytes, 0, empty_words, empty_bytes, 0)
    var cpu_pixels: []u8 = core.make_u8(16)
    var cpu_scratch: []u8 = core.make_u8(64)
    var cpu_clips: []i32 = core.make_i32(64)
    var cpu_target: cpu.CpuSurface = cpu.init(cpu_pixels, cpu_scratch, cpu_clips, 2, 2, 8)
    if cpu.render(cpu_target, list, resources) != scene.error_ok():
        return 2
    var device: []i32 = core.make_i32(4)
    if core.surface_v2_vulkan_device_create(device) != gpu.status_ok():
        return 3
    var gpu_pixels: []i32 = core.make_i32(4)
    var command_scratch: []i32 = core.make_i32(128)
    var packet: []i32 = core.make_i32(4096)
    if gpu.render_resource_display_list_vulkan(device, list, resources, gpu_pixels, command_scratch, packet, 2, 2) != gpu.status_ok():
        let _destroy_render_failure: Int = core.surface_v2_vulkan_device_destroy(device)
        return 4
    var pixel: Int = 0
    while pixel < 4:
        if gpu_pixels[pixel] != cpu.resource_byte_word(cpu_pixels, 0, pixel):
            let _destroy_pixel_mismatch: Int = core.surface_v2_vulkan_device_destroy(device)
            return 5
        pixel = pixel + 1
    if core.surface_v2_vulkan_device_destroy(device) != gpu.status_ok():
        return 6
    return 42
`)

func TestSurfaceVulkanRendersAffineRoundedShadowExactlyLikeCPU(t *testing.T) {
	t.Parallel()
	stdout, exitCode := fixtureVulkanRendersAffineRoundedShadowExactlyLikeCPU.run(t)
	if stdout != "" || exitCode != 42 {
		t.Fatalf("Vulkan affine rounded shadow mismatch: stdout=%q exit=%d", stdout, exitCode)
	}
}

var fixtureVulkanRejectsAffineBlurredRoundedShadowWithoutMutationUntilParity = vulkanFixtures.
	register(`module app.main
import lib.core.scene as scene
import lib.core.surface_renderer as cpu
import lib.core.surface_gpu as gpu

func main() -> Int
uses alloc, mem, surface:
    var words: []i32 = core.make_i32(256)
    var spans: []i32 = core.make_i32(16)
    var list: scene.DisplayList = scene.display_list_init(words, spans)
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
    if scene.display_list_begin(list, 116) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_save(), scene.ref_none(), empty_payload) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_transform(), scene.ref_none(), transform_payload) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_shadow_rrect(), scene.ref_none(), shadow_payload) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_restore(), scene.ref_none(), empty_payload) != scene.error_ok() || scene.display_list_commit(list) != scene.error_ok():
        return 1

    var empty_words: []i32 = core.make_i32(0)
    var empty_bytes: []u8 = core.make_u8(0)
    let resources: cpu.FrameResources = cpu.frame_resources(empty_words, empty_bytes, 0, empty_words, empty_bytes, 0)
    var cpu_pixels: []u8 = core.make_u8(64)
    var cpu_scratch: []u8 = core.make_u8(256)
    var cpu_clips: []i32 = core.make_i32(128)
    var cpu_target: cpu.CpuSurface = cpu.init(cpu_pixels, cpu_scratch, cpu_clips, 4, 4, 16)
    if cpu.render(cpu_target, list, resources) != scene.error_ok():
        return 2
    var device: []i32 = core.make_i32(4)
    if core.surface_v2_vulkan_device_create(device) != gpu.status_ok():
        return 3
    var gpu_pixels: []i32 = core.make_i32(16)
    var command_scratch: []i32 = core.make_i32(128)
    var packet: []i32 = core.make_i32(4096)
    gpu_pixels[0] = 324508639
    packet[0] = 610839776
    if gpu.render_resource_display_list_vulkan(device, list, resources, gpu_pixels, command_scratch, packet, 4, 4) != gpu.status_unsupported() || gpu_pixels[0] != 324508639 || packet[0] != 610839776:
        let _destroy_boundary_failure: Int = core.surface_v2_vulkan_device_destroy(device)
        return 4
    var native_packet: []i32 = core.make_i32(47)
    native_packet[0] = 4
    native_packet[1] = 4
    native_packet[2] = 4
    native_packet[3] = 3
    native_packet[14] = 18
    native_packet[15] = 65536
    native_packet[17] = 32768
    native_packet[18] = 65536
    native_packet[25] = 17
    native_packet[26] = 1
    native_packet[27] = 1
    native_packet[28] = 2
    native_packet[29] = 2
    native_packet[30] = scene.display_pack_rgba(25, 65, 105, 210)
    native_packet[31] = 1
    native_packet[32] = -1
    native_packet[33] = 64
    native_packet[34] = 16641
    native_packet[35] = 692
    native_packet[36] = 4
    gpu_pixels[0] = 287454020
    if core.surface_v2_vulkan_fill_bgra_batch(device, native_packet, gpu_pixels) != gpu.status_invalid() || gpu_pixels[0] != 287454020:
        let _destroy_native_boundary_failure: Int = core.surface_v2_vulkan_device_destroy(device)
        return 5
    if core.surface_v2_vulkan_device_destroy(device) != gpu.status_ok():
        return 6
    return 42
`)

func TestSurfaceVulkanRejectsAffineBlurredRoundedShadowWithoutMutationUntilParity(t *testing.T) {
	t.Parallel()
	stdout, exitCode := fixtureVulkanRejectsAffineBlurredRoundedShadowWithoutMutationUntilParity.run(t)
	if stdout != "" || exitCode != 42 {
		t.Fatalf("Vulkan affine blurred rounded shadow fail-closed mismatch: stdout=%q exit=%d", stdout, exitCode)
	}
}
