package compiler_test

import (
	"testing"
)

func TestSurfaceCPURendererAppliesNonUniformScaleTransform(t *testing.T) {
	t.Parallel()
	stdout, exitCode := rendererAppliesNonUniformScaleTransform.run(t)
	if stdout != "" || exitCode != 42 {
		t.Fatalf("CPU renderer non-uniform scale mismatch: stdout=%q exit=%d", stdout, exitCode)
	}
}

var rendererScalesRoundedPrimitivesAndClips = registerRendererFixture(`module app.main
import lib.core.scene as scene
import lib.core.surface_renderer as cpu

func main() -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(256)
    var spans: []i32 = core.make_i32(8)
    var list: scene.DisplayList = scene.display_list_init(words, spans)
    var transform: []i32 = core.make_i32(6)
    transform[0] = 131072
    transform[3] = 131072
    var clip: []i32 = core.make_i32(4)
    clip[2] = 64
    clip[3] = 64
    var fill: []i32 = core.make_i32(13)
    fill[2] = 128
    fill[3] = 128
    fill[4] = 1
    fill[5] = 255
    fill[6] = 255
    fill[7] = 255
    fill[8] = 255
    fill[9] = 64
    fill[10] = 64
    fill[11] = 64
    fill[12] = 64
    if scene.display_list_begin(list, 48) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_transform(), scene.ref_none(), transform) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_clip_rect(), scene.ref_none(), clip) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_fill_rrect(), scene.ref_none(), fill) != scene.error_ok() || scene.display_list_commit(list) != scene.error_ok():
        return 1
    var pixels: []u8 = core.make_u8(64)
    var scratch: []u8 = core.make_u8(0)
    var clips: []i32 = core.make_i32(25)
    var empty_words: []i32 = core.make_i32(0)
    var empty_bytes: []u8 = core.make_u8(0)
    let resources: cpu.FrameResources = cpu.frame_resources(empty_words, empty_bytes, 0, empty_words, empty_bytes, 0)
    var target: cpu.CpuSurface = cpu.init(pixels, scratch, clips, 4, 4, 16)
    if cpu.render(target, list, resources) != scene.error_ok():
        return 2
    // The 1x1 logical clip becomes 2x2 physical pixels. The scaled 1px radius
    // keeps the corner antialiased while pixels outside the transformed clip stay clear.
    if pixels[3] <= 0 || pixels[3] >= 255:
        return 3
    if pixels[7] <= 0 || pixels[7] >= 255:
        return 4
    if pixels[19] <= 0 || pixels[19] >= 255 || pixels[23] != 255:
        return 5
    if pixels[11] != 0 || pixels[27] != 0 || pixels[35] != 0:
        return 6
    return 42
`)

func TestSurfaceCPURendererScalesRoundedPrimitivesAndClips(t *testing.T) {
	t.Parallel()
	stdout, exitCode := rendererScalesRoundedPrimitivesAndClips.run(t)
	if stdout != "" || exitCode != 42 {
		t.Fatalf("CPU renderer scaled rounded primitive/clip mismatch: stdout=%q exit=%d", stdout, exitCode)
	}
}

var rendererScalesRoundedBorders = registerRendererFixture(`module app.main
import lib.core.scene as scene
import lib.core.surface_renderer as cpu

func main() -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(192)
    var spans: []i32 = core.make_i32(8)
    var list: scene.DisplayList = scene.display_list_init(words, spans)
    var transform: []i32 = core.make_i32(6)
    transform[0] = 131072
    transform[3] = 131072
    var border: []i32 = core.make_i32(13)
    border[2] = 128
    border[3] = 128
    border[4] = 32
    border[5] = 255
    border[8] = 255
    border[9] = 32
    border[10] = 32
    border[11] = 32
    border[12] = 32
    if scene.display_list_begin(list, 49) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_transform(), scene.ref_none(), transform) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_border_rrect(), scene.ref_none(), border) != scene.error_ok() || scene.display_list_commit(list) != scene.error_ok():
        return 1
    var pixels: []u8 = core.make_u8(100)
    var scratch: []u8 = core.make_u8(0)
    var clips: []i32 = core.make_i32(17)
    var empty_words: []i32 = core.make_i32(0)
    var empty_bytes: []u8 = core.make_u8(0)
    let resources: cpu.FrameResources = cpu.frame_resources(empty_words, empty_bytes, 0, empty_words, empty_bytes, 0)
    var target: cpu.CpuSurface = cpu.init(pixels, scratch, clips, 5, 5, 20)
    if cpu.render(target, list, resources) != scene.error_ok():
        return 2
    if pixels[3] <= 0 || pixels[3] >= 255 || pixels[11] != 255 || pixels[51] != 0 || pixels[99] != 0:
        return 3
    return 42
`)

func TestSurfaceCPURendererScalesRoundedBorders(t *testing.T) {
	t.Parallel()
	stdout, exitCode := rendererScalesRoundedBorders.run(t)
	if stdout != "" || exitCode != 42 {
		t.Fatalf("CPU renderer scaled rounded border mismatch: stdout=%q exit=%d", stdout, exitCode)
	}
}

var rendererScalesLinearLightGradients = registerRendererFixture(`module app.main
import lib.core.scene as scene
import lib.core.surface_renderer as cpu

func main() -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(256)
    var spans: []i32 = core.make_i32(8)
    var list: scene.DisplayList = scene.display_list_init(words, spans)
    var transform: []i32 = core.make_i32(6)
    transform[0] = 131072
    transform[3] = 131072
    var payload: []i32 = core.make_i32(18)
    payload[0] = 2
    payload[3] = 128
    payload[4] = 64
    payload[7] = 128
    payload[9] = 1677721855
    payload[11] = 25855
    payload[12] = 65536
    payload[13] = 1
    if scene.display_list_begin(list, 50) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_transform(), scene.ref_none(), transform) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_gradient_rrect(), scene.ref_none(), payload) != scene.error_ok() || scene.display_list_commit(list) != scene.error_ok():
        return 1
    var pixels: []u8 = core.make_u8(40)
    var scratch: []u8 = core.make_u8(0)
    var clips: []i32 = core.make_i32(17)
    var empty_words: []i32 = core.make_i32(0)
    var empty_bytes: []u8 = core.make_u8(0)
    let resources: cpu.FrameResources = cpu.frame_resources(empty_words, empty_bytes, 0, empty_words, empty_bytes, 0)
    var target: cpu.CpuSurface = cpu.init(pixels, scratch, clips, 5, 2, 20)
    if cpu.render(target, list, resources) != scene.error_ok():
        return 2
    if pixels[3] != 255 || pixels[15] != 255 || pixels[19] != 0 || pixels[23] != 255 || pixels[39] != 0:
        return 3
    if pixels[2] <= pixels[14] || pixels[0] >= pixels[12]:
        return 4
    return 42
`)

func TestSurfaceCPURendererScalesLinearLightGradients(t *testing.T) {
	t.Parallel()
	stdout, exitCode := rendererScalesLinearLightGradients.run(t)
	if stdout != "" || exitCode != 42 {
		t.Fatalf("CPU renderer scaled linear-light gradient mismatch: stdout=%q exit=%d", stdout, exitCode)
	}
}

var rendererScalesLeasedImages = registerRendererFixture(`module app.main
import lib.core.scene as scene
import lib.core.surface_renderer as cpu

func main() -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(256)
    var spans: []i32 = core.make_i32(8)
    var list: scene.DisplayList = scene.display_list_init(words, spans)
    var transform: []i32 = core.make_i32(6)
    transform[0] = 131072
    transform[3] = 131072
    var payload: []i32 = core.make_i32(18)
    payload[2] = 64
    payload[3] = 64
    payload[4] = 3
    var hash_index: Int = 0
    while hash_index < 8:
        payload[5 + hash_index] = 501 + hash_index
        hash_index = hash_index + 1
    payload[13] = 1
    payload[14] = 1
    payload[17] = 1
    if scene.display_list_begin(list, 51) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_transform(), scene.ref_none(), transform) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_image(), scene.ref_none(), payload) != scene.error_ok() || scene.display_list_commit(list) != scene.error_ok():
        return 1
    var entries: []i32 = core.make_i32(15)
    hash_index = 0
    while hash_index < 8:
        entries[hash_index] = 501 + hash_index
        hash_index = hash_index + 1
    entries[8] = 51
    entries[9] = 1
    entries[10] = 1
    entries[11] = 4
    entries[13] = 4
    entries[14] = cpu.image_format_bgra8_premultiplied()
    var source: []u8 = core.make_u8(4)
    source[0] = 40
    source[1] = 80
    source[2] = 120
    source[3] = 255
    var empty_words: []i32 = core.make_i32(0)
    var empty_bytes: []u8 = core.make_u8(0)
    let resources: cpu.FrameResources = cpu.frame_resources(empty_words, empty_bytes, 0, entries, source, 1)
    var pixels: []u8 = core.make_u8(36)
    var scratch: []u8 = core.make_u8(54)
    var clips: []i32 = core.make_i32(17)
    var target: cpu.CpuSurface = cpu.init(pixels, scratch, clips, 3, 3, 12)
    if cpu.render(target, list, resources) != scene.error_ok():
        return 2
    if pixels[0] != 40 || pixels[1] != 80 || pixels[2] != 120 || pixels[3] != 255 || pixels[4] != 40 || pixels[7] != 255 || pixels[12] != 40 || pixels[19] != 255 || pixels[23] != 0:
        return 3
    transform[0] = 0
    transform[1] = 65536
    transform[2] = -65536
    transform[3] = 0
    transform[4] = 128
    payload[2] = 64
    payload[3] = 128
    if scene.display_list_begin(list, 53) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_transform(), scene.ref_none(), transform) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_image(), scene.ref_none(), payload) != scene.error_ok() || scene.display_list_commit(list) != scene.error_ok():
        return 4
    entries[8] = 53
    var clear_index: Int = 0
    while clear_index < pixels.len:
        pixels[clear_index] = 0
        clear_index = clear_index + 1
    if cpu.render(target, list, resources) != scene.error_ok():
        return 5
    if pixels[0] != 40 || pixels[1] != 80 || pixels[2] != 120 || pixels[3] != 255 || pixels[4] != 40 || pixels[7] != 255 || pixels[11] != 0 || pixels[15] != 0:
        return 6
    return 42
`)

func TestSurfaceCPURendererScalesLeasedImages(t *testing.T) {
	t.Parallel()
	stdout, exitCode := rendererScalesLeasedImages.run(t)
	if stdout != "" || exitCode != 42 {
		t.Fatalf("CPU renderer scaled leased image mismatch: stdout=%q exit=%d", stdout, exitCode)
	}
}

var rendererScalesRoundedShadows = registerRendererFixture(`module app.main
import lib.core.scene as scene
import lib.core.surface_renderer as cpu

func main() -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(224)
    var spans: []i32 = core.make_i32(8)
    var list: scene.DisplayList = scene.display_list_init(words, spans)
    var transform: []i32 = core.make_i32(6)
    transform[0] = 131072
    transform[3] = 131072
    var shadow: []i32 = core.make_i32(15)
    shadow[2] = 64
    shadow[3] = 64
    shadow[4] = 255
    shadow[9] = 2
    shadow[10] = 255
    if scene.display_list_begin(list, 52) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_transform(), scene.ref_none(), transform) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_shadow_rrect(), scene.ref_none(), shadow) != scene.error_ok() || scene.display_list_commit(list) != scene.error_ok():
        return 1
    var pixels: []u8 = core.make_u8(36)
    var scratch: []u8 = core.make_u8(18)
    var clips: []i32 = core.make_i32(17)
    var empty_words: []i32 = core.make_i32(0)
    var empty_bytes: []u8 = core.make_u8(0)
    let resources: cpu.FrameResources = cpu.frame_resources(empty_words, empty_bytes, 0, empty_words, empty_bytes, 0)
    var target: cpu.CpuSurface = cpu.init(pixels, scratch, clips, 3, 3, 12)
    let shadow_rendered: Int = cpu.render(target, list, resources)
    if shadow_rendered != scene.error_ok():
        return 20 + shadow_rendered
    if pixels[3] != 255 || pixels[7] != 255 || pixels[15] != 255 || pixels[19] != 255 || pixels[23] != 0 || pixels[35] != 0:
        return 3
    return 42
`)

func TestSurfaceCPURendererScalesRoundedShadows(t *testing.T) {
	t.Parallel()
	stdout, exitCode := rendererScalesRoundedShadows.run(t)
	if stdout != "" || exitCode != 42 {
		t.Fatalf("CPU renderer scaled rounded shadow mismatch: stdout=%q exit=%d", stdout, exitCode)
	}
}

var rendererCompositesOpacityAsGroup = registerRendererFixture(`module app.main
import lib.core.scene as scene
import lib.core.surface_renderer as cpu

func main() -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(256)
    var spans: []i32 = core.make_i32(8)
    var list: scene.DisplayList = scene.display_list_init(words, spans)
    var opacity: []i32 = core.make_i32(1)
    opacity[0] = 128
    var first: []i32 = core.make_i32(8)
    first[2] = 128
    first[3] = 128
    first[4] = 255
    first[7] = 255
    var second: []i32 = core.make_i32(8)
    second[0] = 64
    second[2] = 128
    second[3] = 128
    second[4] = 255
    second[7] = 255
    var empty: []i32 = core.make_i32(0)
    if scene.display_list_begin(list, 44) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_push_opacity(), scene.ref_none(), opacity) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_fill_rect(), scene.ref_none(), first) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_fill_rect(), scene.ref_none(), second) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_pop_layer(), scene.ref_none(), empty) != scene.error_ok() || scene.display_list_commit(list) != scene.error_ok():
        return 1
    var pixels: []u8 = core.make_u8(32)
    // 2 alpha planes for shadows plus one BGRA layer surface.
    var scratch: []u8 = core.make_u8(80)
    var clips: []i32 = core.make_i32(17)
    var empty_resources: []i32 = core.make_i32(0)
    var empty_bytes: []u8 = core.make_u8(0)
    let resources: cpu.FrameResources = cpu.frame_resources(empty_resources, empty_bytes, 0, empty_resources, empty_bytes, 0)
    var target: cpu.CpuSurface = cpu.init(pixels, scratch, clips, 4, 2, 16)
    if cpu.render(target, list, resources) != scene.error_ok():
        return 2
    if pixels[3] < 127 || pixels[3] > 128 || pixels[7] < 127 || pixels[7] > 128 || pixels[11] < 127 || pixels[11] > 128 || pixels[15] != 0:
        return 3
    var clear_index: Int = 0
    while clear_index < pixels.len:
        pixels[clear_index] = 0
        clear_index = clear_index + 1
    clear_index = 0
    while clear_index < scratch.len:
        scratch[clear_index] = 99
        clear_index = clear_index + 1
    if cpu.render_clipped(target, list, resources, 1, 0, 1, 1) != scene.error_ok():
        return 7
    // Opacity scratch outside the active raster clip must remain untouched.
    // shadow planes occupy 16 bytes; the layer starts at byte 16.
    if scratch[16] != 99 || scratch[20] == 99 || pixels[3] != 0 || pixels[7] < 127 || pixels[7] > 128:
        return 8
    clear_index = 0
    while clear_index < pixels.len:
        pixels[clear_index] = 0
        clear_index = clear_index + 1
    if scene.display_list_begin(list, 45) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_push_opacity(), scene.ref_none(), opacity) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_push_opacity(), scene.ref_none(), opacity) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_fill_rect(), scene.ref_none(), first) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_pop_layer(), scene.ref_none(), empty) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_pop_layer(), scene.ref_none(), empty) != scene.error_ok() || scene.display_list_commit(list) != scene.error_ok():
        return 4
    if cpu.render(target, list, resources) != scene.error_ok():
        return 5
    if pixels[3] < 63 || pixels[3] > 65 || pixels[7] < 63 || pixels[7] > 65 || pixels[11] != 0:
        return 6
    return 42
`)

func TestSurfaceCPURendererCompositesOpacityAsGroup(t *testing.T) {
	t.Parallel()
	stdout, exitCode := rendererCompositesOpacityAsGroup.run(t)
	if stdout != "" || exitCode != 42 {
		t.Fatalf("CPU renderer group opacity mismatch: stdout=%q exit=%d", stdout, exitCode)
	}
}

var rendererRendersOnlyCommittedDamageTiles = registerRendererFixture(`module app.main
import lib.core.scene as scene
import lib.core.surface_frame as frame
import lib.core.surface_renderer as cpu

func main() -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(96)
    var spans: []i32 = core.make_i32(8)
    var list: scene.DisplayList = scene.display_list_init(words, spans)
    if scene.display_list_begin(list, 60) != scene.error_ok() || scene.display_list_append(list, scene.display_op_fill_rect(), scene.ref_none(), 0, 0, 8320, 128, 0, 0, 255, 255) != scene.error_ok() || scene.display_list_commit(list) != scene.error_ok():
        return 1

    var tile_words: []i32 = core.make_i32(16)
    var plan: frame.FramePlan = frame.init(tile_words)
    if frame.begin(plan, 60, 130, 2, 64) != scene.error_ok() || frame.mark_tile(plan, 1, 0) != scene.error_ok() || frame.commit(plan, 60, 130, 2, 64) != scene.error_ok():
        return 2

    var pixels: []u8 = core.make_u8(1040)
    var scratch: []u8 = core.make_u8(0)
    var clips: []i32 = core.make_i32(17)
    var empty_words: []i32 = core.make_i32(0)
    var empty_bytes: []u8 = core.make_u8(0)
    let resources: cpu.FrameResources = cpu.frame_resources(empty_words, empty_bytes, 0, empty_words, empty_bytes, 0)
    var index: Int = 0
    while index < pixels.len:
        pixels[index] = 77
        index = index + 1
    var target: cpu.CpuSurface = cpu.init(pixels, scratch, clips, 130, 2, 520)
    if cpu.render_damage(target, list, resources, plan) != scene.error_ok():
        return 3
    // Tile (1, 0) covers x=64..127. Both rows must render; neighbours stay untouched.
    if pixels[3] != 77 || pixels[259] != 255 || pixels[779] != 255 || pixels[515] != 77 || pixels[519] != 77:
        return 4
    return 42
`)

func TestSurfaceCPURendererRendersOnlyCommittedDamageTiles(t *testing.T) {
	t.Parallel()
	stdout, exitCode := rendererRendersOnlyCommittedDamageTiles.run(t)
	if stdout != "" || exitCode != 42 {
		t.Fatalf("CPU renderer committed damage-tile contract mismatch: stdout=%q exit=%d", stdout, exitCode)
	}
}

var rendererPartitionsDamageAcrossAtMostFourWorkerLanes = registerRendererFixture(`module app.main
import lib.core.scene as scene
import lib.core.surface_frame as frame
import lib.core.surface_renderer as cpu

func main() -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(96)
    var spans: []i32 = core.make_i32(8)
    var list: scene.DisplayList = scene.display_list_init(words, spans)
    if scene.display_list_begin(list, 62) != scene.error_ok() || scene.display_list_append(list, scene.display_op_fill_rect(), scene.ref_none(), 0, 0, 8320, 64, 255, 255, 255, 255) != scene.error_ok() || scene.display_list_commit(list) != scene.error_ok():
        return 1
    var tile_words: []i32 = core.make_i32(16)
    var plan: frame.FramePlan = frame.init(tile_words)
    if frame.begin(plan, 62, 130, 1, 64) != scene.error_ok() || frame.mark_tile(plan, 0, 0) != scene.error_ok() || frame.mark_tile(plan, 1, 0) != scene.error_ok() || frame.commit(plan, 62, 130, 1, 64) != scene.error_ok():
        return 2
    if cpu.worker_count_for_damage(0) != 0 || cpu.worker_count_for_damage(1) != 1 || cpu.worker_count_for_damage(3) != 3 || cpu.worker_count_for_damage(99) != 4:
        return 3
    if cpu.damage_batch_count(0) != 0 || cpu.damage_batch_count(1) != 1 || cpu.damage_batch_count(4) != 1 || cpu.damage_batch_count(99) != 1:
        return 7
    if cpu.damage_covers_surface(plan):
        return 9
    var coalesced_words: []i32 = core.make_i32(32)
    var coalesced_plan: frame.FramePlan = frame.init(coalesced_words)
    if frame.begin(coalesced_plan, 62, 256, 192, 64) != scene.error_ok() || frame.mark_tile(coalesced_plan, 1, 0) != scene.error_ok() || frame.mark_tile(coalesced_plan, 2, 0) != scene.error_ok() || frame.mark_tile(coalesced_plan, 1, 1) != scene.error_ok() || frame.mark_tile(coalesced_plan, 2, 1) != scene.error_ok() || frame.mark_tile(coalesced_plan, 0, 2) != scene.error_ok() || frame.commit(coalesced_plan, 62, 256, 192, 64) != scene.error_ok():
        return 11
    if cpu.damage_coalesced_rect_count(coalesced_plan) != 2:
        return 12
    var full_tile_words: []i32 = core.make_i32(16)
    var full_plan: frame.FramePlan = frame.init(full_tile_words)
    if frame.begin(full_plan, 62, 130, 1, 64) != scene.error_ok() || frame.mark_tile(full_plan, 0, 0) != scene.error_ok() || frame.mark_tile(full_plan, 1, 0) != scene.error_ok() || frame.mark_tile(full_plan, 2, 0) != scene.error_ok() || frame.commit(full_plan, 62, 130, 1, 64) != scene.error_ok() || !cpu.damage_covers_surface(full_plan):
        return 10
    if cpu.damage_visual_intersects(0, 0, 64 * 64, 64, 64, 0, 64, 1, 64) || !cpu.damage_visual_intersects(0, 0, 65 * 64, 64, 64, 0, 64, 1, 64) || !cpu.damage_visual_intersects(32 * 64, 0, 32 * 64, 64, 64, 0, 64, 1, 128):
        return 8
    var pixels: []u8 = core.make_u8(520)
    var scratch: []u8 = core.make_u8(0)
    var clips: []i32 = core.make_i32(17)
    var empty_words: []i32 = core.make_i32(0)
    var empty_bytes: []u8 = core.make_u8(0)
    let resources: cpu.FrameResources = cpu.frame_resources(empty_words, empty_bytes, 0, empty_words, empty_bytes, 0)
    var target: cpu.CpuSurface = cpu.init(pixels, scratch, clips, 130, 1, 520)
    if cpu.render_damage_lane(target, list, resources, plan, 0, 2) != scene.error_ok() || pixels[3] != 255 || pixels[259] != 0:
        return 4
    if cpu.render_damage_lane(target, list, resources, plan, 1, 2) != scene.error_ok() || pixels[259] != 255 || pixels[515] != 0:
        return 5
    if cpu.render_damage_lane(target, list, resources, plan, 0, 5) != scene.error_invalid():
        return 6
    return 42
`)

func TestSurfaceCPURendererPartitionsDamageAcrossAtMostFourWorkerLanes(t *testing.T) {
	t.Parallel()
	stdout, exitCode := rendererPartitionsDamageAcrossAtMostFourWorkerLanes.run(t)
	if stdout != "" || exitCode != 42 {
		t.Fatalf("CPU renderer worker-lane partition mismatch: stdout=%q exit=%d", stdout, exitCode)
	}
}

var rendererDoesNotRasterCleanGapBetweenDamageTiles = registerRendererFixture(`module app.main
import lib.core.scene as scene
import lib.core.surface_frame as frame
import lib.core.surface_renderer as cpu

func main() -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(96)
    var spans: []i32 = core.make_i32(8)
    var list: scene.DisplayList = scene.display_list_init(words, spans)
    if scene.display_list_begin(list, 63) != scene.error_ok() || scene.display_list_append(list, scene.display_op_fill_rect(), scene.ref_none(), 0, 0, 192 * 64, 64, 255, 255, 255, 255) != scene.error_ok() || scene.display_list_commit(list) != scene.error_ok():
        return 1
    var tile_words: []i32 = core.make_i32(16)
    var plan: frame.FramePlan = frame.init(tile_words)
    if frame.begin(plan, 63, 192, 1, 64) != scene.error_ok() || frame.mark_tile(plan, 0, 0) != scene.error_ok() || frame.mark_tile(plan, 2, 0) != scene.error_ok() || frame.commit(plan, 63, 192, 1, 64) != scene.error_ok():
        return 2
    var pixels: []u8 = core.make_u8(768)
    var scratch: []u8 = core.make_u8(0)
    var clips: []i32 = core.make_i32(17)
    var empty_words: []i32 = core.make_i32(0)
    var empty_bytes: []u8 = core.make_u8(0)
    let resources: cpu.FrameResources = cpu.frame_resources(empty_words, empty_bytes, 0, empty_words, empty_bytes, 0)
    var index: Int = 0
    while index < pixels.len:
        pixels[index] = 77
        index = index + 1
    var target: cpu.CpuSurface = cpu.init(pixels, scratch, clips, 192, 1, 768)
    if cpu.render_damage(target, list, resources, plan) != scene.error_ok():
        return 3
    if cpu.damage_covers_surface(plan):
        return 5
    if pixels[3] != 255 || pixels[63 * 4 + 3] != 255 || pixels[64 * 4 + 3] != 77 || pixels[127 * 4 + 3] != 77 || pixels[128 * 4 + 3] != 255 || pixels[191 * 4 + 3] != 255:
        return 4
    return 42
`)

func TestSurfaceCPURendererDoesNotRasterCleanGapBetweenDamageTiles(t *testing.T) {
	t.Parallel()
	stdout, exitCode := rendererDoesNotRasterCleanGapBetweenDamageTiles.run(t)
	if stdout != "" || exitCode != 42 {
		t.Fatalf("CPU renderer clean damage gap mismatch: stdout=%q exit=%d", stdout, exitCode)
	}
}

var rendererValidatesScaleBeforeEmptyDamageFastPath = registerRendererFixture(`module app.main
import lib.core.scene as scene
import lib.core.surface_frame as frame
import lib.core.surface_renderer as cpu

func main() -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(32)
    var spans: []i32 = core.make_i32(4)
    var list: scene.DisplayList = scene.display_list_init(words, spans)
    if scene.display_list_begin(list, 64) != scene.error_ok() || scene.display_list_commit(list) != scene.error_ok():
        return 1
    var tile_words: []i32 = core.make_i32(4)
    var plan: frame.FramePlan = frame.init(tile_words)
    if frame.begin(plan, 64, 1, 1, 64) != scene.error_ok() || frame.commit(plan, 64, 1, 1, 64) != scene.error_ok():
        return 2
    var pixels: []u8 = core.make_u8(4)
    var scratch: []u8 = core.make_u8(0)
    var clips: []i32 = core.make_i32(9)
    var empty_words: []i32 = core.make_i32(0)
    var empty_bytes: []u8 = core.make_u8(0)
    let resources: cpu.FrameResources = cpu.frame_resources(empty_words, empty_bytes, 0, empty_words, empty_bytes, 0)
    var target: cpu.CpuSurface = cpu.init(pixels, scratch, clips, 1, 1, 4)
    if cpu.render_damage_at_scale(target, list, resources, plan, 0) != scene.error_invalid():
        return 3
    if cpu.render_damage_at_scale(target, list, resources, plan, 1025) != scene.error_invalid():
        return 4
    return 42
`)

func TestSurfaceCPURendererValidatesScaleBeforeEmptyDamageFastPath(t *testing.T) {
	t.Parallel()
	stdout, exitCode := rendererValidatesScaleBeforeEmptyDamageFastPath.run(t)
	if stdout != "" || exitCode != 42 {
		t.Fatalf("CPU renderer empty-damage scale validation mismatch: stdout=%q exit=%d", stdout, exitCode)
	}
}

var rendererDamageShadowMatchesFullRasterInsideDirtyTile = registerRendererFixture(`module app.main
import lib.core.scene as scene
import lib.core.surface_frame as frame
import lib.core.surface_renderer as cpu

func main() -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(128)
    var spans: []i32 = core.make_i32(8)
    var list: scene.DisplayList = scene.display_list_init(words, spans)
    let box: scene.LayoutBox = scene.LayoutBox(x: 128, y: 64, width: 384, height: 256, content_width: 384, content_height: 256, z_index: 0, flags: 0)
    if scene.display_list_begin(list, 65) != scene.error_ok() || scene.display_list_append_shadow_rrect(list, scene.ref_none(), box, 12, 34, 56, 160, 0, 2, 255, 64, 64, 64, 64) != scene.error_ok() || scene.display_list_commit(list) != scene.error_ok():
        return 1

    var tile_words: []i32 = core.make_i32(8)
    var plan: frame.FramePlan = frame.init(tile_words)
    if frame.begin(plan, 65, 12, 8, 4) != scene.error_ok() || frame.mark_tile(plan, 1, 0) != scene.error_ok() || frame.commit(plan, 65, 12, 8, 4) != scene.error_ok():
        return 2

    var full_pixels: []u8 = core.make_u8(384)
    var damage_pixels: []u8 = core.make_u8(384)
    var full_scratch: []u8 = core.make_u8(192)
    var damage_scratch: []u8 = core.make_u8(192)
    var full_clips: []i32 = core.make_i32(9)
    var damage_clips: []i32 = core.make_i32(17)
    var empty_words: []i32 = core.make_i32(0)
    var empty_bytes: []u8 = core.make_u8(0)
    let resources: cpu.FrameResources = cpu.frame_resources(empty_words, empty_bytes, 0, empty_words, empty_bytes, 0)
    var initialize: Int = 0
    while initialize < full_pixels.len:
        full_pixels[initialize] = 77
        damage_pixels[initialize] = 77
        initialize = initialize + 1
    var full: cpu.CpuSurface = cpu.init(full_pixels, full_scratch, full_clips, 12, 8, 48)
    var damaged: cpu.CpuSurface = cpu.init(damage_pixels, damage_scratch, damage_clips, 12, 8, 48)
    if cpu.render(full, list, resources) != scene.error_ok() || cpu.render_damage(damaged, list, resources, plan) != scene.error_ok():
        return 3
    var y: Int = 0
    while y < 8:
        var x: Int = 0
        while x < 12:
            let offset: Int = (y * 12 + x) * 4
            if x >= 4 && x < 8 && y < 4:
                var channel: Int = 0
                while channel < 4:
                    if damage_pixels[offset + channel] != full_pixels[offset + channel]:
                        return 4
                    channel = channel + 1
            else if damage_pixels[offset] != 77 || damage_pixels[offset + 1] != 77 || damage_pixels[offset + 2] != 77 || damage_pixels[offset + 3] != 77:
                return 5
            x = x + 1
        y = y + 1
    return 42
`)

func TestSurfaceCPURendererDamageShadowMatchesFullRasterInsideDirtyTile(t *testing.T) {
	t.Parallel()
	stdout, exitCode := rendererDamageShadowMatchesFullRasterInsideDirtyTile.run(t)
	if stdout != "" || exitCode != 42 {
		t.Fatalf("CPU renderer damage-shadow equivalence mismatch: stdout=%q exit=%d", stdout, exitCode)
	}
}

var rendererAppliesFramePacketDeviceScale = registerRendererFixture(`module app.main
import lib.core.scene as scene
import lib.core.surface_renderer as cpu

func main() -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(96)
    var spans: []i32 = core.make_i32(8)
    var list: scene.DisplayList = scene.display_list_init(words, spans)
    if scene.display_list_begin(list, 61) != scene.error_ok() || scene.display_list_append(list, scene.display_op_fill_rect(), scene.ref_none(), 64, 64, 128, 128, 255, 255, 255, 255) != scene.error_ok() || scene.display_list_commit(list) != scene.error_ok():
        return 1
    var pixels: []u8 = core.make_u8(100)
    var scratch: []u8 = core.make_u8(0)
    var clips: []i32 = core.make_i32(17)
    var empty_words: []i32 = core.make_i32(0)
    var empty_bytes: []u8 = core.make_u8(0)
    let resources: cpu.FrameResources = cpu.frame_resources(empty_words, empty_bytes, 0, empty_words, empty_bytes, 0)
    var target: cpu.CpuSurface = cpu.init(pixels, scratch, clips, 5, 5, 20)
    // scale_26_6=80 is 1.25x, matching FramePacket v2 metrics.
    if cpu.render_at_scale(target, list, resources, 80) != scene.error_ok():
        return 2
    // Logical [1,3)x[1,3) becomes physical [1.25,3.75). Exact AA coverage
    // at the outer corner is 143/255; center coverage remains opaque.
    if pixels[27] != 143 || pixels[51] != 255 || pixels[55] != 191 || pixels[75] != 143 || pixels[3] != 0 || pixels[79] != 0:
        return 3
    var clear_index: Int = 0
    while clear_index < pixels.len:
        pixels[clear_index] = 0
        clear_index = clear_index + 1
    if cpu.render_at_scale(target, list, resources, 64) != scene.error_ok() || pixels[27] != 255 || pixels[51] != 255 || pixels[55] != 0:
        return 4
    var clear_index_150: Int = 0
    while clear_index_150 < pixels.len:
        pixels[clear_index_150] = 0
        clear_index_150 = clear_index_150 + 1
    if cpu.render_at_scale(target, list, resources, 96) != scene.error_ok() || pixels[27] < 63 || pixels[27] > 64 || pixels[51] != 255 || pixels[59] < 127 || pixels[59] > 128 || pixels[99] < 63 || pixels[99] > 64 || pixels[3] != 0:
        return 5
    var clear_index_200: Int = 0
    while clear_index_200 < pixels.len:
        pixels[clear_index_200] = 0
        clear_index_200 = clear_index_200 + 1
    if cpu.render_at_scale(target, list, resources, 128) != scene.error_ok() || pixels[51] != 255 || pixels[99] != 255 || pixels[47] != 0:
        return 6
    return 42
`)

func TestSurfaceCPURendererAppliesFramePacketDeviceScale(t *testing.T) {
	t.Parallel()
	stdout, exitCode := rendererAppliesFramePacketDeviceScale.run(t)
	if stdout != "" || exitCode != 42 {
		t.Fatalf("CPU renderer FramePacket device-scale contract mismatch: stdout=%q exit=%d", stdout, exitCode)
	}
}
