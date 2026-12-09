package compiler_test

import (
	"testing"
)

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
