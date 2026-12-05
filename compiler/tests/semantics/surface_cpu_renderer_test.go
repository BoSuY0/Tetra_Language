package compiler_test

import "testing"

var rendererWritesPackedOpaqueRunsInFourPixelBatches = registerRendererFixture(`module app.main
import lib.core.scene as scene
import lib.core.surface_renderer as cpu

func main() -> Int
uses alloc, mem:
    var bytes: []u8 = core.make_u8(84)
    var words: []i32 = core.make_i32(21)
    var scratch: []u8 = core.make_u8(0)
    var clips: []i32 = core.make_i32(9)
    var index: Int = 0
    while index < words.len:
        words[index] = 17
        index = index + 1
    var target: cpu.CpuSurface = cpu.init_packed(bytes, words, scratch, clips, 7, 3, 28)
    let packed: Int = cpu.packed_opaque_bgra(30, 20, 10)
    if cpu.write_packed_opaque_run(target, 0, 1, 4, packed) != scene.error_ok() || cpu.write_packed_opaque_run(target, 1, 1, 5, packed) != scene.error_ok() || cpu.write_packed_opaque_run(target, 2, 1, 6, packed) != scene.error_ok():
        return 1
    if words[0] != 17 || words[1] != packed || words[2] != packed || words[3] != packed || words[4] != 17 || words[7] != 17 || words[8] != packed || words[9] != packed || words[10] != packed || words[11] != packed || words[12] != 17 || words[14] != 17 || words[15] != packed || words[16] != packed || words[17] != packed || words[18] != packed || words[19] != packed || words[20] != 17:
        return 2
    words[0] = 99
    if cpu.write_packed_opaque_run(target, 0, -1, 2, packed) != scene.error_invalid() || words[0] != 99:
        return 3
    if cpu.write_packed_opaque_run(target, 3, 0, 1, packed) != scene.error_invalid() || words[0] != 99:
        return 4
    return 42
`)

func TestSurfaceCPURendererWritesPackedOpaqueRunsInFourPixelBatches(t *testing.T) {
	t.Parallel()
	stdout, exitCode := rendererWritesPackedOpaqueRunsInFourPixelBatches.run(t)
	if stdout != "" || exitCode != 42 {
		t.Fatalf("CPU renderer packed opaque-run batch mismatch: stdout=%q exit=%d", stdout, exitCode)
	}
}

var rendererBlendsPremultipliedBGRAAndClips = registerRendererFixture(`module app.main
import lib.core.scene as scene
import lib.core.surface_renderer as cpu

func main() -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(256)
    var spans: []i32 = core.make_i32(16)
    var list: scene.DisplayList = scene.display_list_init(words, spans)
    if scene.display_list_begin(list, 11) != scene.error_ok():
        return 1
    if scene.display_list_append_payload(list, scene.display_op_save(), scene.ref_none(), 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0) != scene.error_ok():
        return 2
    if scene.display_list_append_payload(list, scene.display_op_clip_rect(), scene.ref_none(), 4, 64, 64, 128, 128, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0) != scene.error_ok():
        return 3
    if scene.display_list_append_payload(list, scene.display_op_fill_rect(), scene.ref_none(), 8, 0, 0, 256, 256, 200, 100, 50, 128, 0, 0, 0, 0, 0, 0) != scene.error_ok():
        return 4
    if scene.display_list_append_payload(list, scene.display_op_restore(), scene.ref_none(), 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0) != scene.error_ok() || scene.display_list_commit(list) != scene.error_ok():
        return 5

    var pixels: []u8 = core.make_u8(64)
    var scratch: []u8 = core.make_u8(54)
    var clips: []i32 = core.make_i32(17)
    var glyph_entries: []i32 = core.make_i32(0)
    var glyph_pixels: []u8 = core.make_u8(0)
    let glyphs: cpu.FrameResources = cpu.glyph_mask_table(glyph_entries, glyph_pixels, 0)
    var target: cpu.CpuSurface = cpu.init(pixels, scratch, clips, 4, 4, 16)
    if cpu.render(target, list, glyphs) != scene.error_ok():
        return 6
    // Only the clipped 2x2 center is touched; bytes are premultiplied BGRA.
    if pixels[0] != 0 || pixels[20] != 25 || pixels[21] != 50 || pixels[22] != 100 || pixels[23] != 128 || pixels[40] != 25 || pixels[63] != 0:
        return 7
    return 42
`)

func TestSurfaceCPURendererBlendsPremultipliedBGRAAndClips(t *testing.T) {
	t.Parallel()
	stdout, exitCode := rendererBlendsPremultipliedBGRAAndClips.run(t)
	if stdout != "" || exitCode != 42 {
		t.Fatalf("CPU renderer BGRA/clip contract mismatch: stdout=%q exit=%d", stdout, exitCode)
	}
}

var rendererBlendsWithCallerCachedTargetDepth = registerRendererFixture(`module app.main
import lib.core.scene as scene
import lib.core.surface_renderer as cpu

func main() -> Int
uses alloc, mem:
    var direct_pixels: []u8 = core.make_u8(4)
    direct_pixels[0] = 10
    direct_pixels[1] = 20
    direct_pixels[2] = 30
    direct_pixels[3] = 40
    var direct_scratch: []u8 = core.make_u8(0)
    var direct_clips: []i32 = core.make_i32(9)
    var direct: cpu.CpuSurface = cpu.init(direct_pixels, direct_scratch, direct_clips, 1, 1, 4)
    if cpu.blend_pixel_at_depth(direct, 0, 0, 150, 100, 50, 128, 255, 0) != scene.error_ok():
        return 1
    if direct_pixels[0] != 30 || direct_pixels[1] != 60 || direct_pixels[2] != 90 || direct_pixels[3] != 148:
        return 2

    var layer_pixels: []u8 = core.make_u8(4)
    var layer_scratch: []u8 = core.make_u8(6)
    layer_scratch[2] = 10
    layer_scratch[3] = 20
    layer_scratch[4] = 30
    layer_scratch[5] = 40
    var layer_clips: []i32 = core.make_i32(9)
    var layer: cpu.CpuSurface = cpu.init(layer_pixels, layer_scratch, layer_clips, 1, 1, 4)
    if cpu.blend_pixel_at_depth(layer, 0, 0, 150, 100, 50, 128, 255, 1) != scene.error_ok():
        return 3
    if layer_scratch[2] != 30 || layer_scratch[3] != 60 || layer_scratch[4] != 90 || layer_scratch[5] != 148:
        return 4
    if layer_pixels[0] != 0 || layer_pixels[1] != 0 || layer_pixels[2] != 0 || layer_pixels[3] != 0:
        return 5
    return 42
`)

func TestSurfaceCPURendererBlendsWithCallerCachedTargetDepth(t *testing.T) {
	t.Parallel()
	stdout, exitCode := rendererBlendsWithCallerCachedTargetDepth.run(t)
	if stdout != "" || exitCode != 42 {
		t.Fatalf("CPU renderer cached target depth mismatch: stdout=%q exit=%d", stdout, exitCode)
	}
}

var rendererRejectsUnsupportedEffectBeforePixelMutation = registerRendererFixture(`module app.main
import lib.core.scene as scene
import lib.core.surface_renderer as cpu

func main() -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(128)
    var spans: []i32 = core.make_i32(8)
    var list: scene.DisplayList = scene.display_list_init(words, spans)
    if scene.display_list_begin(list, 12) != scene.error_ok() || scene.display_list_append(list, scene.display_op_gradient_rrect(), scene.ref_none(), 0, 0, 64, 64, 1, 2, 3, 4) != scene.error_ok() || scene.display_list_commit(list) != scene.error_ok():
        return 1
    var pixels: []u8 = core.make_u8(16)
    var scratch: []u8 = core.make_u8(0)
    var clips: []i32 = core.make_i32(21)
    var glyph_entries: []i32 = core.make_i32(0)
    var glyph_pixels: []u8 = core.make_u8(0)
    let glyphs: cpu.FrameResources = cpu.glyph_mask_table(glyph_entries, glyph_pixels, 0)
    var index: Int = 0
    while index < pixels.len:
        pixels[index] = 77
        index = index + 1
    var target: cpu.CpuSurface = cpu.init(pixels, scratch, clips, 2, 2, 8)
    if cpu.render(target, list, glyphs) != scene.error_unsupported():
        return 2
    index = 0
    while index < pixels.len:
        if pixels[index] != 77:
            return 3
        index = index + 1
    return 42
`)

func TestSurfaceCPURendererRejectsUnsupportedEffectBeforePixelMutation(t *testing.T) {
	t.Parallel()
	stdout, exitCode := rendererRejectsUnsupportedEffectBeforePixelMutation.run(t)
	if stdout != "" || exitCode != 42 {
		t.Fatalf("CPU renderer fail-closed contract mismatch: stdout=%q exit=%d", stdout, exitCode)
	}
}

var rendererAntialiasesPerCornerRRectsAndRoundedClips = registerRendererFixture(`module app.main
import lib.core.scene as scene
import lib.core.surface_renderer as cpu

func main() -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(256)
    var spans: []i32 = core.make_i32(16)
    var list: scene.DisplayList = scene.display_list_init(words, spans)
    if scene.display_list_begin(list, 13) != scene.error_ok():
        return 1
    if scene.display_list_append_payload(list, scene.display_op_save(), scene.ref_none(), 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0) != scene.error_ok():
        return 2
    if scene.display_list_append_payload(list, scene.display_op_clip_rrect(), scene.ref_none(), 8, 0, 0, 256, 256, 128, 128, 128, 128, 0, 0, 0, 0, 0, 0) != scene.error_ok():
        return 3
    if scene.display_list_append_payload(list, scene.display_op_fill_rrect(), scene.ref_none(), 13, 0, 0, 256, 256, 1, 255, 255, 255, 255, 128, 0, 0, 0, 0) != scene.error_ok():
        return 4
    if scene.display_list_append_payload(list, scene.display_op_restore(), scene.ref_none(), 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0) != scene.error_ok() || scene.display_list_commit(list) != scene.error_ok():
        return 5
    var pixels: []u8 = core.make_u8(64)
    var scratch: []u8 = core.make_u8(0)
    // One save marker plus one rounded clip record, eight words each.
    var clips: []i32 = core.make_i32(17)
    var glyph_entries: []i32 = core.make_i32(0)
    var glyph_pixels: []u8 = core.make_u8(0)
    let glyphs: cpu.FrameResources = cpu.glyph_mask_table(glyph_entries, glyph_pixels, 0)
    var target: cpu.CpuSurface = cpu.init(pixels, scratch, clips, 4, 4, 16)
    if cpu.render(target, list, glyphs) != scene.error_ok():
        return 6
    // Rounded clip and rounded fill compose without dropping either shape.
    // Top-left is antialiased, top-right remains rounded by the clip even
    // though that fill corner is square, and interior pixels are opaque.
    if pixels[3] <= 0 || pixels[3] >= 255 || pixels[15] <= 0 || pixels[15] >= 255 || pixels[23] != 255 || pixels[43] != 255:
        return 7
    if pixels[0] != pixels[1] || pixels[1] != pixels[2] || pixels[12] != pixels[13] || pixels[13] != pixels[14]:
        return 8
    return 42
`)

func TestSurfaceCPURendererAntialiasesPerCornerRRectsAndRoundedClips(t *testing.T) {
	t.Parallel()
	stdout, exitCode := rendererAntialiasesPerCornerRRectsAndRoundedClips.run(t)
	if stdout != "" || exitCode != 42 {
		t.Fatalf("CPU renderer rounded AA/clip contract mismatch: stdout=%q exit=%d", stdout, exitCode)
	}
}

var rendererAlignedInsideCoverageMatchesCanonicalShape = registerRendererFixture(`module app.main
import lib.core.surface_renderer as cpu

func main() -> Int:
    var y: Int = 0
    while y < 6:
        var x: Int = 0
        while x < 8:
            let canonical: Int = cpu.shape_coverage(0, 0, 512, 384, 128, 64, 192, 0, x, y)
            let aligned: Int = cpu.shape_coverage_aligned_inside(0, 0, 512, 384, 128, 64, 192, 0, x, y)
            if canonical != aligned:
                return 1
            x = x + 1
        y = y + 1
    return 42
`)

func TestSurfaceCPURendererAlignedInsideCoverageMatchesCanonicalShape(t *testing.T) {
	t.Parallel()
	stdout, exitCode := rendererAlignedInsideCoverageMatchesCanonicalShape.run(t)
	if stdout != "" || exitCode != 42 {
		t.Fatalf("CPU renderer aligned coverage mismatch: stdout=%q exit=%d", stdout, exitCode)
	}
}

var rendererAlignedCoverageMatchesCanonicalShapeWithHalo = registerRendererFixture(`module app.main
import lib.core.surface_renderer as cpu

func main() -> Int:
    var y: Int = -2
    while y < 8:
        var x: Int = -2
        while x < 10:
            let canonical: Int = cpu.shape_coverage(0, 0, 512, 384, 128, 64, 192, 0, x, y)
            let aligned: Int = cpu.shape_coverage_aligned(0, 0, 512, 384, 128, 64, 192, 0, x, y)
            if canonical != aligned:
                return 1
            x = x + 1
        y = y + 1
    return 42
`)

func TestSurfaceCPURendererAlignedCoverageMatchesCanonicalShapeWithHalo(t *testing.T) {
	t.Parallel()
	stdout, exitCode := rendererAlignedCoverageMatchesCanonicalShapeWithHalo.run(t)
	if stdout != "" || exitCode != 42 {
		t.Fatalf("CPU renderer aligned halo coverage mismatch: stdout=%q exit=%d", stdout, exitCode)
	}
}

var rendererKnownAlignedClipCoverageMatchesCanonical = registerRendererFixture(`module app.main
import lib.core.scene as scene
import lib.core.surface_renderer as cpu

func main() -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(32)
    var spans: []i32 = core.make_i32(4)
    var list: scene.DisplayList = scene.display_list_init(words, spans)
    if scene.display_list_begin(list, 69) != scene.error_ok() || scene.display_list_commit(list) != scene.error_ok():
        return 1
    var pixels: []u8 = core.make_u8(64)
    var scratch: []u8 = core.make_u8(0)
    var clips: []i32 = core.make_i32(17)
    var target: cpu.CpuSurface = cpu.init(pixels, scratch, clips, 4, 4, 16)
    if cpu.clip_push_shape(target, 0, 0, 256, 256, 128, 64, 128, 64) != scene.error_ok():
        return 2
    var empty_words: []i32 = core.make_i32(0)
    var empty_bytes: []u8 = core.make_u8(0)
    let resources: cpu.FrameResources = cpu.frame_resources(empty_words, empty_bytes, 0, empty_words, empty_bytes, 0)
    var y: Int = -1
    while y < 5:
        var x: Int = -1
        while x < 5:
            let canonical: Int = cpu.active_clip_coverage(target, list, resources, x, y)
            let aligned: Int = cpu.active_clip_coverage_known_aligned(target, list, resources, x, y)
            if canonical != aligned:
                return 3
            x = x + 1
        y = y + 1
    return 42
`)

func TestSurfaceCPURendererKnownAlignedClipCoverageMatchesCanonical(t *testing.T) {
	t.Parallel()
	stdout, exitCode := rendererKnownAlignedClipCoverageMatchesCanonical.run(t)
	if stdout != "" || exitCode != 42 {
		t.Fatalf("CPU renderer aligned clip coverage mismatch: stdout=%q exit=%d", stdout, exitCode)
	}
}

var rendererDetectsOnlyPixelAlignedActiveClips = registerRendererFixture(`module app.main
import lib.core.surface_renderer as cpu

func main() -> Int
uses alloc, mem:
    var empty_pixels: []u8 = core.make_u8(64)
    var empty_scratch: []u8 = core.make_u8(0)
    var empty_clips: []i32 = core.make_i32(17)
    var empty_target: cpu.CpuSurface = cpu.init(empty_pixels, empty_scratch, empty_clips, 4, 4, 16)
    if !cpu.active_clips_are_pixel_aligned(empty_target):
        return 1
    if cpu.clip_push_shape(empty_target, 0, 0, 256, 256, 96, 96, 96, 96) != 0 || !cpu.active_clips_are_pixel_aligned(empty_target):
        return 2
    if cpu.clip_push_shape(empty_target, 32, 0, 224, 256, 64, 64, 64, 64) != 0 || cpu.active_clips_are_pixel_aligned(empty_target):
        return 3
    return 42
`)

func TestSurfaceCPURendererDetectsOnlyPixelAlignedActiveClips(t *testing.T) {
	t.Parallel()
	stdout, exitCode := rendererDetectsOnlyPixelAlignedActiveClips.run(t)
	if stdout != "" || exitCode != 42 {
		t.Fatalf("CPU renderer active aligned-clip detection mismatch: stdout=%q exit=%d", stdout, exitCode)
	}
}

var rendererDrawsRoundedBordersWithoutFillingInterior = registerRendererFixture(`module app.main
import lib.core.scene as scene
import lib.core.surface_renderer as cpu

func main() -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(192)
    var spans: []i32 = core.make_i32(8)
    var list: scene.DisplayList = scene.display_list_init(words, spans)
    if scene.display_list_begin(list, 14) != scene.error_ok() || scene.display_list_append_payload(list, scene.display_op_border_rrect(), scene.ref_none(), 13, 0, 0, 320, 320, 64, 32, 128, 224, 255, 128, 128, 128, 128, 0) != scene.error_ok() || scene.display_list_commit(list) != scene.error_ok():
        return 1
    var pixels: []u8 = core.make_u8(100)
    var scratch: []u8 = core.make_u8(0)
    var clips: []i32 = core.make_i32(9)
    var glyph_entries: []i32 = core.make_i32(0)
    var glyph_pixels: []u8 = core.make_u8(0)
    let glyphs: cpu.FrameResources = cpu.glyph_mask_table(glyph_entries, glyph_pixels, 0)
    var target: cpu.CpuSurface = cpu.init(pixels, scratch, clips, 5, 5, 20)
    if cpu.render(target, list, glyphs) != scene.error_ok():
        return 2
    // Rounded outer corner is antialiased, an edge pixel carries exact BGRA,
    // and the 3x3 inner rounded rectangle remains untouched.
    if pixels[3] <= 0 || pixels[3] >= 255 || pixels[11] != 255 || pixels[8] != 224 || pixels[9] != 128 || pixels[10] != 32 || pixels[51] != 0:
        return 3
    return 42
`)

func TestSurfaceCPURendererDrawsRoundedBordersWithoutFillingInterior(t *testing.T) {
	t.Parallel()
	stdout, exitCode := rendererDrawsRoundedBordersWithoutFillingInterior.run(t)
	if stdout != "" || exitCode != 42 {
		t.Fatalf("CPU renderer rounded border contract mismatch: stdout=%q exit=%d", stdout, exitCode)
	}
}

var rendererScansSquareFastClipsOnlyForEligibleFills = registerRendererFixture(`module app.main
import lib.core.surface_renderer as cpu

func main() -> Int:
    if !cpu.opaque_rect_fast_candidate(255, false, 0, 0, 256, 128, 0, 0, 0, 0):
        return 1
    if cpu.opaque_rect_fast_candidate(254, false, 0, 0, 256, 128, 0, 0, 0, 0):
        return 2
    if cpu.opaque_rect_fast_candidate(255, true, 0, 0, 256, 128, 0, 0, 0, 0):
        return 3
    if cpu.opaque_rect_fast_candidate(255, false, 0, 0, 256, 128, 64, 0, 0, 0):
        return 4
    if cpu.opaque_rect_fast_candidate(255, false, 1, 0, 256, 128, 0, 0, 0, 0):
        return 5
    return 42
`)

func TestSurfaceCPURendererScansSquareFastClipsOnlyForEligibleFills(t *testing.T) {
	t.Parallel()
	stdout, exitCode := rendererScansSquareFastClipsOnlyForEligibleFills.run(t)
	if stdout != "" || exitCode != 42 {
		t.Fatalf("CPU renderer square fast candidate mismatch: stdout=%q exit=%d", stdout, exitCode)
	}
}

var rendererInterpolatesGradientsInLinearLight = registerRendererFixture(`module app.main
import lib.core.scene as scene
import lib.core.surface_renderer as cpu

func main() -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(192)
    var spans: []i32 = core.make_i32(8)
    var list: scene.DisplayList = scene.display_list_init(words, spans)
    var payload: []i32 = core.make_i32(18)
    payload[0] = 2
    payload[1] = 0
    payload[2] = 0
    payload[3] = 128
    payload[4] = 64
    payload[5] = 0
    payload[6] = 0
    payload[7] = 128
    payload[8] = 0
    payload[9] = 1677721855
    payload[10] = 0
    payload[11] = 25855
    payload[12] = 65536
    payload[13] = 1
    if scene.display_list_begin(list, 15) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_gradient_rrect(), scene.ref_none(), payload) != scene.error_ok() || scene.display_list_commit(list) != scene.error_ok():
        return 1
    var pixels: []u8 = core.make_u8(8)
    var scratch: []u8 = core.make_u8(0)
    var clips: []i32 = core.make_i32(9)
    var glyph_entries: []i32 = core.make_i32(0)
    var glyph_pixels: []u8 = core.make_u8(0)
    let glyphs: cpu.FrameResources = cpu.glyph_mask_table(glyph_entries, glyph_pixels, 0)
    var target: cpu.CpuSurface = cpu.init(pixels, scratch, clips, 2, 1, 8)
    if cpu.render(target, list, glyphs) != scene.error_ok():
        return 2
    // Two symmetric samples around the gradient midpoint. Linear-light
    // interpolation is visibly brighter than direct 75/25 sRGB mixing.
    if pixels[3] != 255 || pixels[7] != 255:
        return 31
    if pixels[2] <= 75 || pixels[4] <= 75:
        return 32
    if pixels[2] < pixels[4] - 1 || pixels[2] > pixels[4] + 1:
        return 33
    if pixels[0] < pixels[6] - 1 || pixels[0] > pixels[6] + 1:
        return 34
    if pixels[2] <= pixels[0] || pixels[4] <= pixels[6]:
        return 35
    return 42
`)

func TestSurfaceCPURendererInterpolatesGradientsInLinearLight(t *testing.T) {
	t.Parallel()
	stdout, exitCode := rendererInterpolatesGradientsInLinearLight.run(t)
	if stdout != "" || exitCode != 42 {
		t.Fatalf("CPU renderer linear-light gradient contract mismatch: stdout=%q exit=%d", stdout, exitCode)
	}
}

var rendererAppliesBoundedSeparableRoundedShadowBlur = registerRendererFixture(`module app.main
import lib.core.scene as scene
import lib.core.surface_renderer as cpu

func main() -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(128)
    var spans: []i32 = core.make_i32(8)
    var list: scene.DisplayList = scene.display_list_init(words, spans)
    let box: scene.LayoutBox = scene.LayoutBox(x: 128, y: 128, width: 192, height: 192, content_width: 192, content_height: 192, z_index: 0, flags: 0)
    if scene.display_list_begin(list, 16) != scene.error_ok() || scene.display_list_append_shadow_rrect(list, scene.ref_none(), box, 255, 0, 0, 64, 0, 2, 255, 64, 64, 64, 64) != scene.error_ok() || scene.display_list_commit(list) != scene.error_ok():
        return 1
    var pixels: []u8 = core.make_u8(196)
    var scratch: []u8 = core.make_u8(98)
    var clips: []i32 = core.make_i32(9)
    var glyph_entries: []i32 = core.make_i32(0)
    var glyph_pixels: []u8 = core.make_u8(0)
    let glyphs: cpu.FrameResources = cpu.glyph_mask_table(glyph_entries, glyph_pixels, 0)
    var target: cpu.CpuSurface = cpu.init(pixels, scratch, clips, 7, 7, 28)
    if cpu.render(target, list, glyphs) != scene.error_ok():
        return 2
    let outer_alpha: Int = pixels[(3 * 7 + 1) * 4 + 3]
    let center_alpha: Int = pixels[(3 * 7 + 3) * 4 + 3]
    if pixels[3] != 0 || outer_alpha <= 0 || outer_alpha >= center_alpha || center_alpha <= 0:
        return 3
    if pixels[(3 * 7 + 1) * 4] != 0 || pixels[(3 * 7 + 1) * 4 + 1] != 0 || pixels[(3 * 7 + 1) * 4 + 2] != 0:
        return 4
    return 42
`)

func TestSurfaceCPURendererAppliesBoundedSeparableRoundedShadowBlur(t *testing.T) {
	t.Parallel()
	stdout, exitCode := rendererAppliesBoundedSeparableRoundedShadowBlur.run(t)
	if stdout != "" || exitCode != 42 {
		t.Fatalf("CPU renderer separable rounded shadow mismatch: stdout=%q exit=%d", stdout, exitCode)
	}
}

var rendererComputesOnlyExactOpaqueShadowRowRuns = registerRendererFixture(`module app.main
import lib.core.surface_renderer as cpu

func main() -> Int:
    let corner: cpu.OpaqueRun = cpu.shape_opaque_row_run(0, 0, 640, 640, 128, 128, 128, 128, 0, 10, 0)
    if corner.left != 2 || corner.right != 8:
        return 1
    let middle: cpu.OpaqueRun = cpu.shape_opaque_row_run(0, 0, 640, 640, 128, 128, 128, 128, 0, 10, 2)
    if middle.left != 0 || middle.right != 10:
        return 2
    let clipped: cpu.OpaqueRun = cpu.shape_opaque_row_run(0, 0, 640, 640, 128, 128, 128, 128, 3, 7, 0)
    if clipped.left != 3 || clipped.right != 7:
        return 3
    let fractional: cpu.OpaqueRun = cpu.shape_opaque_row_run(32, 0, 672, 640, 128, 128, 128, 128, 0, 11, 2)
    if fractional.right > fractional.left:
        return 4
    let outside: cpu.OpaqueRun = cpu.shape_opaque_row_run(0, 0, 640, 640, 128, 128, 128, 128, 0, 10, 10)
    if outside.right > outside.left:
        return 5
    return 42
`)

func TestSurfaceCPURendererComputesOnlyExactOpaqueShadowRowRuns(t *testing.T) {
	t.Parallel()
	stdout, exitCode := rendererComputesOnlyExactOpaqueShadowRowRuns.run(t)
	if stdout != "" || exitCode != 42 {
		t.Fatalf("CPU renderer opaque shadow run mismatch: stdout=%q exit=%d", stdout, exitCode)
	}
}

var rendererComputesExactOpaqueCoverRowRuns = registerRendererFixture(`module app.main
import lib.core.surface_renderer as cpu

func main() -> Int:
    let cover: cpu.OpaqueShadowCover = cpu.OpaqueShadowCover(enabled: true, left: 3, top: 2, right: 9, bottom: 6)
    let before: cpu.OpaqueRun = cpu.opaque_cover_row_run(cover, 0, 12, 1)
    if before.right > before.left:
        return 1
    let clipped: cpu.OpaqueRun = cpu.opaque_cover_row_run(cover, 5, 8, 2)
    if clipped.left != 5 || clipped.right != 8:
        return 2
    let full: cpu.OpaqueRun = cpu.opaque_cover_row_run(cover, 0, 12, 5)
    if full.left != 3 || full.right != 9:
        return 3
    let after: cpu.OpaqueRun = cpu.opaque_cover_row_run(cover, 0, 12, 6)
    if after.right > after.left:
        return 4
    let disabled: cpu.OpaqueRun = cpu.opaque_cover_row_run(cpu.OpaqueShadowCover(enabled: false, left: 3, top: 2, right: 9, bottom: 6), 0, 12, 3)
    if disabled.right > disabled.left:
        return 5
    return 42
`)

func TestSurfaceCPURendererComputesExactOpaqueCoverRowRuns(t *testing.T) {
	t.Parallel()
	stdout, exitCode := rendererComputesExactOpaqueCoverRowRuns.run(t)
	if stdout != "" || exitCode != 42 {
		t.Fatalf("CPU renderer opaque cover row mismatch: stdout=%q exit=%d", stdout, exitCode)
	}
}

var rendererBlurredShadowOpaqueCoverMatchesCanonicalPixels = registerRendererFixture(
	`module app.main
import lib.core.scene as scene
import lib.core.surface_renderer as cpu

func append_shadow_and_fill(list: inout scene.DisplayList, separated: Bool) -> Int
uses alloc, mem:
    let box: scene.LayoutBox = scene.LayoutBox(x: 128, y: 128, width: 320, height: 320, content_width: 320, content_height: 320, z_index: 0, flags: 0)
    if scene.display_list_append_shadow_rrect(list, scene.ref_none(), box, 12, 34, 56, 176, 0, 2, 255, 128, 128, 128, 128) != scene.error_ok():
        return 1
    if separated:
        var empty: []i32 = core.make_i32(0)
        if scene.display_list_append_words(list, scene.display_op_save(), scene.ref_none(), empty) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_restore(), scene.ref_none(), empty) != scene.error_ok():
            return 2
    return scene.display_list_append_payload(list, scene.display_op_fill_rrect(), scene.ref_none(), 13, 128, 128, 320, 320, 1, 90, 100, 110, 255, 128, 128, 128, 128, 0)

func main() -> Int
uses alloc, mem:
    var optimized_words: []i32 = core.make_i32(512)
    var reference_words: []i32 = core.make_i32(512)
    var optimized_spans: []i32 = core.make_i32(16)
    var reference_spans: []i32 = core.make_i32(16)
    var optimized_list: scene.DisplayList = scene.display_list_init(optimized_words, optimized_spans)
    var reference_list: scene.DisplayList = scene.display_list_init(reference_words, reference_spans)
    if scene.display_list_begin(optimized_list, 17) != scene.error_ok() || append_shadow_and_fill(optimized_list, false) != scene.error_ok() || scene.display_list_commit(optimized_list) != scene.error_ok():
        return 1
    if scene.display_list_begin(reference_list, 17) != scene.error_ok() || append_shadow_and_fill(reference_list, true) != scene.error_ok() || scene.display_list_commit(reference_list) != scene.error_ok():
        return 2
    var optimized_pixels: []u8 = core.make_u8(324)
    var reference_pixels: []u8 = core.make_u8(324)
    var optimized_scratch: []u8 = core.make_u8(162)
    var reference_scratch: []u8 = core.make_u8(162)
    var optimized_clips: []i32 = core.make_i32(17)
    var reference_clips: []i32 = core.make_i32(17)
    var empty_words: []i32 = core.make_i32(0)
    var empty_bytes: []u8 = core.make_u8(0)
    let resources: cpu.FrameResources = cpu.frame_resources(empty_words, empty_bytes, 0, empty_words, empty_bytes, 0)
    var optimized: cpu.CpuSurface = cpu.init(optimized_pixels, optimized_scratch, optimized_clips, 9, 9, 36)
    var reference: cpu.CpuSurface = cpu.init(reference_pixels, reference_scratch, reference_clips, 9, 9, 36)
    if cpu.render(optimized, optimized_list, resources) != scene.error_ok() || cpu.render(reference, reference_list, resources) != scene.error_ok():
        return 3
    var index: Int = 0
    while index < 324:
        if optimized_pixels[index] != reference_pixels[index]:
            return 4
        index = index + 1
    return 42
`)

func TestSurfaceCPURendererBlurredShadowOpaqueCoverMatchesCanonicalPixels(t *testing.T) {
	t.Parallel()
	stdout, exitCode := rendererBlurredShadowOpaqueCoverMatchesCanonicalPixels.run(t)
	if stdout != "" || exitCode != 42 {
		t.Fatalf("CPU renderer blurred shadow opaque cover parity mismatch: stdout=%q exit=%d", stdout, exitCode)
	}
}

var rendererReusesBoundedShadowMaskAcrossGenerations = registerRendererFixture(`module app.main
import lib.core.scene as scene
import lib.core.surface_frame as frame
import lib.core.surface_renderer as cpu

func append_shadow_and_fill(list: inout scene.DisplayList) -> Int
uses alloc, mem:
    let box: scene.LayoutBox = scene.LayoutBox(x: 128, y: 128, width: 256, height: 192, content_width: 256, content_height: 192, z_index: 0, flags: 0)
    if scene.display_list_append_shadow_rrect(list, scene.ref_none(), box, 12, 34, 56, 176, 0, 2, 255, 64, 64, 64, 64) != scene.error_ok():
        return 1
    return scene.display_list_append_payload(list, scene.display_op_fill_rrect(), scene.ref_none(), 13, 128, 128, 256, 192, 1, 90, 100, 110, 255, 64, 64, 64, 64, 0)

func main() -> Int
uses alloc, mem:
    var first_words: []i32 = core.make_i32(256)
    var second_words: []i32 = core.make_i32(256)
    var first_spans: []i32 = core.make_i32(16)
    var second_spans: []i32 = core.make_i32(16)
    var first_list: scene.DisplayList = scene.display_list_init(first_words, first_spans)
    var second_list: scene.DisplayList = scene.display_list_init(second_words, second_spans)
    if scene.display_list_begin(first_list, 21) != scene.error_ok() || append_shadow_and_fill(first_list) != scene.error_ok() || scene.display_list_commit(first_list) != scene.error_ok():
        return 1
    if scene.display_list_begin(second_list, 22) != scene.error_ok() || append_shadow_and_fill(second_list) != scene.error_ok() || scene.display_list_commit(second_list) != scene.error_ok():
        return 2

    var pixels: []u8 = core.make_u8(384)
    var scratch: []u8 = core.make_u8(192)
    var clips: []i32 = core.make_i32(17)
    var cache_words: []i32 = core.make_i32(40)
    var cache_pixels: []u8 = core.make_u8(256)
    var cache: cpu.ShadowCache = cpu.shadow_cache_init(cache_words, cache_pixels)
    var empty_words: []i32 = core.make_i32(0)
    var empty_bytes: []u8 = core.make_u8(0)
    let resources: cpu.FrameResources = cpu.frame_resources(empty_words, empty_bytes, 0, empty_words, empty_bytes, 0)
    var first: cpu.CpuSurface = cpu.init_cached(pixels, scratch, clips, cache, 12, 8, 48)
    if cpu.render(first, first_list, resources) != scene.error_ok() || cpu.shadow_cache_entry_count(cache) != 1 || cpu.shadow_cache_hit_count(cache) != 0:
        return 3
    let offset: Int = (1 * 12 + 1) * 4
    let expected_blue: Int = pixels[offset]
    let expected_green: Int = pixels[offset + 1]
    let expected_red: Int = pixels[offset + 2]
    let expected_alpha: Int = pixels[offset + 3]
    if expected_alpha <= 0:
        return 4

    pixels[offset] = 0
    pixels[offset + 1] = 0
    pixels[offset + 2] = 0
    pixels[offset + 3] = 0
    var index: Int = 0
    while index < scratch.len:
        scratch[index] = 123
        index = index + 1
    var tile_words: []i32 = core.make_i32(8)
    var plan: frame.FramePlan = frame.init(tile_words)
    if frame.begin(plan, 22, 12, 8, 1) != scene.error_ok() || frame.mark_tile(plan, 1, 1) != scene.error_ok() || frame.commit(plan, 22, 12, 8, 1) != scene.error_ok():
        return 5
    var second: cpu.CpuSurface = cpu.init_cached(pixels, scratch, clips, cache, 12, 8, 48)
    if cpu.render_damage(second, second_list, resources, plan) != scene.error_ok() || cpu.shadow_cache_entry_count(cache) != 1 || cpu.shadow_cache_hit_count(cache) != 1:
        return 6
    if pixels[offset] != expected_blue || pixels[offset + 1] != expected_green || pixels[offset + 2] != expected_red || pixels[offset + 3] != expected_alpha:
        return 7
    index = 0
    while index < scratch.len:
        if scratch[index] != 123:
            return 8
        index = index + 1
    return 42
`)

func TestSurfaceCPURendererReusesBoundedShadowMaskAcrossGenerations(t *testing.T) {
	t.Parallel()
	stdout, exitCode := rendererReusesBoundedShadowMaskAcrossGenerations.run(t)
	if stdout != "" || exitCode != 42 {
		t.Fatalf("CPU renderer bounded shadow cache mismatch: stdout=%q exit=%d", stdout, exitCode)
	}
}

var rendererShadowCacheEvictsWithinCallerBudget = registerRendererFixture(`module app.main
import lib.core.surface_renderer as cpu

func main() -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(22)
    var pixels: []u8 = core.make_u8(4)
    let source_len: Int = words.len - 6
    var eviction_source: []u8 = core.make_u8(source_len)
    var index: Int = 0
    while index < eviction_source.len:
        eviction_source[index] = index + 1
        index = index + 1
    var cache: cpu.ShadowCache = cpu.shadow_cache_init(words, pixels)
    let first: Int = cpu.shadow_cache_store(cache, eviction_source.borrow(), 4, 0, 0, 128, 128, 0, 0, 0, 0, 1, 0, 0, 2, 2, 4, 4)
    if first != 0 || cpu.shadow_cache_entry_count(cache) != 1 || cpu.shadow_cache_mask_at(cache, first, 1, 1) != 6:
        return 1
    let second: Int = cpu.shadow_cache_store(cache, eviction_source.borrow(), 4, 64, 64, 192, 192, 0, 0, 0, 0, 1, 2, 2, 4, 4, 4, 4)
    if second != 0 || cpu.shadow_cache_entry_count(cache) != 1 || cpu.shadow_cache_find(cache, 0, 0, 128, 128, 0, 0, 0, 0, 1, 0, 0, 2, 2, 4, 4) != -1 || cpu.shadow_cache_find(cache, 64, 64, 192, 192, 0, 0, 0, 0, 1, 2, 2, 4, 4, 4, 4) != 0 || cpu.shadow_cache_mask_at(cache, second, 3, 3) != 16:
        return 2
    let oversized: Int = cpu.shadow_cache_store(cache, eviction_source.borrow(), 4, 128, 128, 320, 256, 0, 0, 0, 0, 1, 0, 0, 3, 2, 4, 4)
    if oversized != -1 || cpu.shadow_cache_entry_count(cache) != 1 || cpu.shadow_cache_find(cache, 64, 64, 192, 192, 0, 0, 0, 0, 1, 2, 2, 4, 4, 4, 4) != 0:
        return 3
    return 42
`)

func TestSurfaceCPURendererShadowCacheEvictsWithinCallerBudget(t *testing.T) {
	t.Parallel()
	stdout, exitCode := rendererShadowCacheEvictsWithinCallerBudget.run(t)
	if stdout != "" || exitCode != 42 {
		t.Fatalf("CPU renderer bounded shadow cache eviction mismatch: stdout=%q exit=%d", stdout, exitCode)
	}
}

var rendererShadowSourceLeavesBlurDestinationPlaneUntouched = registerRendererFixture(
	`module app.main
import lib.core.scene as scene
import lib.core.surface_renderer as cpu

func main() -> Int
uses alloc, mem:
    var pixels: []u8 = core.make_u8(64)
    var scratch: []u8 = core.make_u8(32)
    var clips: []i32 = core.make_i32(9)
    var index: Int = 0
    while index < scratch.len:
        scratch[index] = 73
        index = index + 1
    var target: cpu.CpuSurface = cpu.init(pixels, scratch, clips, 4, 4, 16)
    if cpu.shadow_alpha_source(target, 64, 64, 192, 192, 0, 0, 0, 0, 0, 0, 4, 4) != scene.error_ok():
        return 1
    if scratch[5] != 255:
        return 2
    index = 16
    while index < scratch.len:
        if scratch[index] != 73:
            return 3
        index = index + 1
    return 42
`)

func TestSurfaceCPURendererShadowSourceLeavesBlurDestinationPlaneUntouched(t *testing.T) {
	t.Parallel()
	stdout, exitCode := rendererShadowSourceLeavesBlurDestinationPlaneUntouched.run(t)
	if stdout != "" || exitCode != 42 {
		t.Fatalf("CPU renderer shadow source plane ownership mismatch: stdout=%q exit=%d", stdout, exitCode)
	}
}

var rendererUsesCallerOwnedSeparableShadowBlur = registerRendererFixture(`module app.main
import lib.core.scene as scene
import lib.core.surface_renderer as cpu

func main() -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(192)
    var spans: []i32 = core.make_i32(8)
    var list: scene.DisplayList = scene.display_list_init(words, spans)
    var payload: []i32 = core.make_i32(15)
    payload[0] = 128
    payload[1] = 128
    payload[2] = 64
    payload[3] = 64
    payload[4] = 255
    payload[7] = 64
    payload[9] = 2
    payload[10] = 255
    if scene.display_list_begin(list, 16) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_shadow_rrect(), scene.ref_none(), payload) != scene.error_ok() || scene.display_list_commit(list) != scene.error_ok():
        return 1
    var pixels: []u8 = core.make_u8(100)
    var scratch: []u8 = core.make_u8(50)
    var clips: []i32 = core.make_i32(9)
    var glyph_entries: []i32 = core.make_i32(0)
    var glyph_pixels: []u8 = core.make_u8(0)
    let glyphs: cpu.FrameResources = cpu.glyph_mask_table(glyph_entries, glyph_pixels, 0)
    var target: cpu.CpuSurface = cpu.init(pixels, scratch, clips, 5, 5, 20)
    let rendered: Int = cpu.render(target, list, glyphs)
    if rendered != scene.error_ok():
        return 20 + rendered
    // A one-pixel-radius separable box blur of one opaque source pixel yields
    // a bounded 3x3 footprint with approximately 255/9 alpha.
    if pixels[3] != 0 || pixels[27] < 27 || pixels[27] > 29 || pixels[51] < 27 || pixels[51] > 29 || pixels[99] != 0:
        return 3
    return 42
`)

func TestSurfaceCPURendererUsesCallerOwnedSeparableShadowBlur(t *testing.T) {
	t.Parallel()
	stdout, exitCode := rendererUsesCallerOwnedSeparableShadowBlur.run(t)
	if stdout != "" || exitCode != 42 {
		t.Fatalf("CPU renderer caller-owned shadow blur contract mismatch: stdout=%q exit=%d", stdout, exitCode)
	}
}

var rendererCompositesOwnedGlyphMasks = registerRendererFixture(`module app.main
import lib.core.scene as scene
import lib.core.surface_renderer as cpu

func main() -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(160)
    var spans: []i32 = core.make_i32(8)
    var list: scene.DisplayList = scene.display_list_init(words, spans)
    var payload: []i32 = core.make_i32(15)
    payload[2] = 256
    payload[3] = 256
    payload[4] = 7
    payload[5] = 896
    payload[6] = -1
    payload[8] = 1
    payload[9] = 41
    payload[11] = 64
    if scene.display_list_begin(list, 17) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_glyph_run(), scene.ref_none(), payload) != scene.error_ok() || scene.display_list_commit(list) != scene.error_ok():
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
    glyph_entries[10] = 17
    var glyph_pixels: []u8 = core.make_u8(4)
    glyph_pixels[0] = 255
    glyph_pixels[1] = 128
    glyph_pixels[2] = 64
    let glyphs: cpu.FrameResources = cpu.glyph_mask_table(glyph_entries, glyph_pixels, 1)
    var pixels: []u8 = core.make_u8(64)
    var scratch: []u8 = core.make_u8(0)
    var clips: []i32 = core.make_i32(9)
    var target: cpu.CpuSurface = cpu.init(pixels, scratch, clips, 4, 4, 16)
    if cpu.render_with_glyphs(target, list, glyphs) != scene.error_ok():
        return 2
    if pixels[35] != 255 || pixels[39] < 127 || pixels[39] > 128 || pixels[51] < 63 || pixels[51] > 64 || pixels[55] != 0 || pixels[34] != pixels[35]:
        return 3
    var transform: []i32 = core.make_i32(6)
    transform[0] = 131072
    transform[3] = 131072
    payload[3] = 128
    if scene.display_list_begin(list, 18) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_transform(), scene.ref_none(), transform) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_glyph_run(), scene.ref_none(), payload) != scene.error_ok() || scene.display_list_commit(list) != scene.error_ok():
        return 4
    glyph_entries[10] = 18
    var clear_index: Int = 0
    while clear_index < pixels.len:
        pixels[clear_index] = 0
        clear_index = clear_index + 1
    if cpu.render_with_glyphs(target, list, glyphs) != scene.error_ok():
        return 5
    if pixels[3] != 255 || pixels[23] != 255 || pixels[11] < 127 || pixels[11] > 128 || pixels[35] < 63 || pixels[35] > 64 || pixels[63] != 0:
        return 6
    return 42
`)

func TestSurfaceCPURendererCompositesOwnedGlyphMasks(t *testing.T) {
	t.Parallel()
	stdout, exitCode := rendererCompositesOwnedGlyphMasks.run(t)
	if stdout != "" || exitCode != 42 {
		t.Fatalf("CPU renderer glyph-mask contract mismatch: stdout=%q exit=%d", stdout, exitCode)
	}
}

var rendererKeepsGlyphPixelsOutsideCommittedDamageUntouched = registerRendererFixture(
	`module app.main
import lib.core.scene as scene
import lib.core.surface_frame as frame
import lib.core.surface_renderer as cpu

func main() -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(256)
    var spans: []i32 = core.make_i32(8)
    var list: scene.DisplayList = scene.display_list_init(words, spans)
    var payload: []i32 = core.make_i32(21)
    payload[2] = 130 * 64
    payload[3] = 4 * 64
    payload[4] = 7
    payload[5] = 128
    payload[6] = -1
    payload[8] = 2
    payload[9] = 41
    payload[11] = 100 * 64
    payload[15] = 41
    payload[17] = 64
    if scene.display_list_begin(list, 170) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_glyph_run(), scene.ref_none(), payload) != scene.error_ok() || scene.display_list_commit(list) != scene.error_ok():
        return 1
    var glyph_entries: []i32 = core.make_i32(11)
    glyph_entries[0] = 7
    glyph_entries[1] = 41
    glyph_entries[2] = 128
    glyph_entries[3] = 1
    glyph_entries[4] = 1
    glyph_entries[5] = 1
    glyph_entries[7] = 1
    glyph_entries[9] = 1
    glyph_entries[10] = 170
    var glyph_pixels: []u8 = core.make_u8(1)
    glyph_pixels[0] = 255
    let resources: cpu.FrameResources = cpu.glyph_mask_table(glyph_entries, glyph_pixels, 1)
    var tile_words: []i32 = core.make_i32(8)
    var plan: frame.FramePlan = frame.init(tile_words)
    if frame.begin(plan, 170, 130, 4, 64) != scene.error_ok() || frame.mark_tile(plan, 0, 0) != scene.error_ok() || frame.commit(plan, 170, 130, 4, 64) != scene.error_ok():
        return 2
    var pixels: []u8 = core.make_u8(2080)
    var pixel_index: Int = 0
    while pixel_index < pixels.len:
        pixels[pixel_index] = 77
        pixel_index = pixel_index + 1
    var scratch: []u8 = core.make_u8(0)
    var clips: []i32 = core.make_i32(17)
    var full_pixels: []u8 = core.make_u8(2080)
    var full_clips: []i32 = core.make_i32(17)
    var full_target: cpu.CpuSurface = cpu.init(full_pixels, scratch, full_clips, 130, 4, 520)
    if cpu.render_with_glyphs(full_target, list, resources) != scene.error_ok() || full_pixels[(3 * 130) * 4 + 3] != 255 || full_pixels[(3 * 130 + 100) * 4 + 3] != 255:
        return 6
    var target: cpu.CpuSurface = cpu.init(pixels, scratch, clips, 130, 4, 520)
    if cpu.render_damage(target, list, resources, plan) != scene.error_ok():
        return 3
    if pixels[(3 * 130) * 4 + 3] != 255:
        return 4
    if pixels[(3 * 130 + 100) * 4 + 3] != 77:
        return 5
    return 42
`)

func TestSurfaceCPURendererKeepsGlyphPixelsOutsideCommittedDamageUntouched(t *testing.T) {
	t.Parallel()
	stdout, exitCode := rendererKeepsGlyphPixelsOutsideCommittedDamageUntouched.run(t)
	if stdout != "" || exitCode != 42 {
		t.Fatalf("CPU renderer glyph damage clipping mismatch: stdout=%q exit=%d", stdout, exitCode)
	}
}

var rendererResolvesFullHashImageResources = registerRendererFixture(`module app.main
import lib.core.scene as scene
import lib.core.surface_renderer as cpu

func main() -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(192)
    var spans: []i32 = core.make_i32(8)
    var list: scene.DisplayList = scene.display_list_init(words, spans)
    var payload: []i32 = core.make_i32(18)
    payload[2] = 128
    payload[3] = 128
    payload[4] = 3
    var hash_index: Int = 0
    while hash_index < 8:
        payload[5 + hash_index] = 101 + hash_index * 17
        hash_index = hash_index + 1
    payload[13] = 2
    payload[14] = 2
    payload[17] = 1
    if scene.display_list_begin(list, 18) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_image(), scene.ref_none(), payload) != scene.error_ok() || scene.display_list_commit(list) != scene.error_ok():
        return 1
    var resource_words: []i32 = core.make_i32(15)
    hash_index = 0
    while hash_index < 8:
        resource_words[hash_index] = 101 + hash_index * 17
        hash_index = hash_index + 1
    resource_words[8] = 18
    resource_words[9] = 2
    resource_words[10] = 2
    resource_words[11] = 8
    resource_words[13] = 16
    resource_words[14] = cpu.image_format_bgra8_premultiplied()
    var resource_bytes: []u8 = core.make_u8(16)
    resource_bytes[2] = 255
    resource_bytes[3] = 255
    resource_bytes[5] = 255
    resource_bytes[7] = 255
    resource_bytes[8] = 255
    resource_bytes[11] = 255
    var glyph_words: []i32 = core.make_i32(0)
    var glyph_bytes: []u8 = core.make_u8(0)
    let resources: cpu.FrameResources = cpu.frame_resources(glyph_words, glyph_bytes, 0, resource_words, resource_bytes, 1)
    var pixels: []u8 = core.make_u8(16)
    var scratch: []u8 = core.make_u8(0)
    var clips: []i32 = core.make_i32(9)
    var target: cpu.CpuSurface = cpu.init(pixels, scratch, clips, 2, 2, 8)
    if cpu.render(target, list, resources) != scene.error_ok():
        return 2
    var pixel_index: Int = 0
    while pixel_index < 16:
        if pixels[pixel_index] != resource_bytes[pixel_index]:
            return 3
        pixel_index = pixel_index + 1
    // A collision in the final SHA word and a stale generation both fail
    // before any caller-owned destination byte is changed.
    pixel_index = 0
    while pixel_index < 16:
        pixels[pixel_index] = 77
        pixel_index = pixel_index + 1
    resource_words[7] = 9999
    if cpu.render(target, list, resources) != scene.error_unsupported():
        return 4
    resource_words[7] = 101 + 7 * 17
    resource_words[8] = 17
    if cpu.render(target, list, resources) != scene.error_state():
        return 5
    pixel_index = 0
    while pixel_index < 16:
        if pixels[pixel_index] != 77:
            return 6
        pixel_index = pixel_index + 1
    return 42
`)

func TestSurfaceCPURendererResolvesFullHashImageResources(t *testing.T) {
	t.Parallel()
	stdout, exitCode := rendererResolvesFullHashImageResources.run(t)
	if stdout != "" || exitCode != 42 {
		t.Fatalf("CPU renderer full-hash image resource mismatch: stdout=%q exit=%d", stdout, exitCode)
	}
}

var rendererFillsLineOnlyPathBlobResource = registerRendererFixture(`module app.main
import lib.core.scene as scene
import lib.core.surface_renderer as cpu

func put_path_word(bytes: inout []u8, index: Int, value: Int) -> Int
uses mem:
    let base: Int = index * 4
    bytes[base] = value % 256
    bytes[base + 1] = value / 256 % 256
    bytes[base + 2] = value / 65536 % 256
    bytes[base + 3] = value / 16777216 % 256
    return 0

func main() -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(160)
    var spans: []i32 = core.make_i32(8)
    var list: scene.DisplayList = scene.display_list_init(words, spans)
    var payload: []i32 = core.make_i32(18)
    payload[2] = 256
    payload[3] = 256
    var hash_index: Int = 0
    while hash_index < 8:
        payload[4 + hash_index] = 201 + hash_index * 19
        hash_index = hash_index + 1
    payload[12] = -16776961
    payload[13] = 1
    payload[16] = 256
    payload[17] = 256
    if scene.display_list_begin(list, 19) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_fill_path(), scene.ref_none(), payload) != scene.error_ok() || scene.display_list_commit(list) != scene.error_ok():
        return 1
    var resources_words: []i32 = core.make_i32(15)
    hash_index = 0
    while hash_index < 8:
        resources_words[hash_index] = 201 + hash_index * 19
        hash_index = hash_index + 1
    resources_words[8] = 19
    resources_words[9] = 4
    resources_words[10] = 4
    resources_words[13] = 88
    resources_words[14] = cpu.resource_format_path_blob()
    var resource_bytes: []u8 = core.make_u8(88)
    put_path_word(resource_bytes, 0, 826429524)
    put_path_word(resource_bytes, 1, 1)
    put_path_word(resource_bytes, 4, 256)
    put_path_word(resource_bytes, 5, 256)
    put_path_word(resource_bytes, 6, 4)
    put_path_word(resource_bytes, 7, 22)
    put_path_word(resource_bytes, 8, 1)
    put_path_word(resource_bytes, 9, 2)
    put_path_word(resource_bytes, 12, 2)
    put_path_word(resource_bytes, 13, 2)
    put_path_word(resource_bytes, 14, 256)
    put_path_word(resource_bytes, 16, 2)
    put_path_word(resource_bytes, 17, 2)
    put_path_word(resource_bytes, 19, 256)
    put_path_word(resource_bytes, 20, 6)
    var glyph_words: []i32 = core.make_i32(0)
    var glyph_bytes: []u8 = core.make_u8(0)
    let resources: cpu.FrameResources = cpu.frame_resources(glyph_words, glyph_bytes, 0, resources_words, resource_bytes, 1)
    var pixels: []u8 = core.make_u8(64)
    var scratch: []u8 = core.make_u8(0)
    var clips: []i32 = core.make_i32(9)
    var target: cpu.CpuSurface = cpu.init(pixels, scratch, clips, 4, 4, 16)
    if cpu.render(target, list, resources) != scene.error_ok():
        return 2
    if pixels[3] != 255 || pixels[15] <= 0 || pixels[15] >= 255 || pixels[63] != 0 || pixels[2] != pixels[3]:
        return 3
    var transform: []i32 = core.make_i32(6)
    transform[0] = 131072
    transform[3] = 131072
    payload[2] = 128
    payload[3] = 128
    if scene.display_list_begin(list, 20) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_transform(), scene.ref_none(), transform) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_fill_path(), scene.ref_none(), payload) != scene.error_ok() || scene.display_list_commit(list) != scene.error_ok():
        return 4
    resources_words[8] = 20
    var clear_index: Int = 0
    while clear_index < pixels.len:
        pixels[clear_index] = 0
        clear_index = clear_index + 1
    if cpu.render(target, list, resources) != scene.error_ok():
        return 5
    if pixels[3] != 255 || pixels[15] <= 0 || pixels[15] >= 255 || pixels[63] != 0 || pixels[2] != pixels[3]:
        return 6
    return 42
`)

func TestSurfaceCPURendererFillsLineOnlyPathBlobResource(t *testing.T) {
	t.Parallel()
	stdout, exitCode := rendererFillsLineOnlyPathBlobResource.run(t)
	if stdout != "" || exitCode != 42 {
		t.Fatalf("CPU renderer line PathBlob fill mismatch: stdout=%q exit=%d", stdout, exitCode)
	}
}

var rendererSelectsExactSizedGenerationGlyphLease = registerRendererFixture(`module app.main
import lib.core.scene as scene
import lib.core.surface_renderer as cpu

func main() -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(192)
    var spans: []i32 = core.make_i32(8)
    var list: scene.DisplayList = scene.display_list_init(words, spans)
    var payload: []i32 = core.make_i32(15)
    payload[2] = 256
    payload[3] = 256
    payload[4] = 7
    payload[5] = 128
    payload[6] = -1
    payload[8] = 1
    payload[9] = 41
    payload[11] = 64
    if scene.display_list_begin(list, 22) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_glyph_run(), scene.ref_none(), payload) != scene.error_ok() || scene.display_list_commit(list) != scene.error_ok():
        return 1

    // Two leases intentionally share font/glyph identity. Only size 128 is valid.
    var glyph_entries: []i32 = core.make_i32(22)
    glyph_entries[0] = 7
    glyph_entries[1] = 41
    glyph_entries[2] = 64
    glyph_entries[3] = 1
    glyph_entries[4] = 1
    glyph_entries[5] = 1
    glyph_entries[7] = 1
    glyph_entries[9] = 1
    glyph_entries[10] = 22
    glyph_entries[11] = 7
    glyph_entries[12] = 41
    glyph_entries[13] = 128
    glyph_entries[14] = 1
    glyph_entries[15] = 1
    glyph_entries[16] = 1
    glyph_entries[18] = 1
    glyph_entries[19] = 1
    glyph_entries[20] = 1
    glyph_entries[21] = 22
    var glyph_pixels: []u8 = core.make_u8(2)
    glyph_pixels[1] = 255
    let glyphs: cpu.FrameResources = cpu.glyph_mask_table(glyph_entries, glyph_pixels, 2)
    var pixels: []u8 = core.make_u8(64)
    var scratch: []u8 = core.make_u8(0)
    var clips: []i32 = core.make_i32(9)
    var target: cpu.CpuSurface = cpu.init(pixels, scratch, clips, 4, 4, 16)
    if cpu.render_with_glyphs(target, list, glyphs) != scene.error_ok() || pixels[48] != 255 || pixels[49] != 255 || pixels[50] != 255 || pixels[51] != 255:
        return 2

    // A lease from an older generation must fail before destination mutation.
    glyph_entries[21] = 21
    var stale_pixels: []u8 = core.make_u8(64)
    var stale_index: Int = 0
    while stale_index < stale_pixels.len:
        stale_pixels[stale_index] = 77
        stale_index = stale_index + 1
    var stale_clips: []i32 = core.make_i32(9)
    var stale_target: cpu.CpuSurface = cpu.init(stale_pixels, scratch, stale_clips, 4, 4, 16)
    if cpu.render_with_glyphs(stale_target, list, glyphs) != scene.error_state():
        return 3
    stale_index = 0
    while stale_index < stale_pixels.len:
        if stale_pixels[stale_index] != 77:
            return 4
        stale_index = stale_index + 1
    return 42
`)

func TestSurfaceCPURendererSelectsExactSizedGenerationGlyphLease(t *testing.T) {
	t.Parallel()
	stdout, exitCode := rendererSelectsExactSizedGenerationGlyphLease.run(t)
	if stdout != "" || exitCode != 42 {
		t.Fatalf("CPU renderer exact glyph lease contract mismatch: stdout=%q exit=%d", stdout, exitCode)
	}
}

var rendererFillsLeasedCanonicalPathBlob = registerRendererFixture(`module app.main
import lib.core.scene as scene
import lib.core.surface_renderer as cpu

func put_word(bytes: inout []u8, index: Int, value: Int) -> Int
uses mem:
    let base: Int = index * 4
    bytes[base] = value % 256
    bytes[base + 1] = value / 256 % 256
    bytes[base + 2] = value / 65536 % 256
    bytes[base + 3] = value / 16777216 % 256
    return 0

func main() -> Int
uses alloc, mem:
    var path_bytes: []u8 = core.make_u8(88)
    put_word(path_bytes, 0, 826429524)
    put_word(path_bytes, 1, 1)
    put_word(path_bytes, 2, 0)
    put_word(path_bytes, 3, 0)
    put_word(path_bytes, 4, 128)
    put_word(path_bytes, 5, 128)
    put_word(path_bytes, 6, 4)
    put_word(path_bytes, 7, 22)
    // M0,0 L2,0 L0,2 Z in canonical 26.6 coordinates.
    put_word(path_bytes, 8, 1)
    put_word(path_bytes, 9, 2)
    put_word(path_bytes, 10, 0)
    put_word(path_bytes, 11, 0)
    put_word(path_bytes, 12, 2)
    put_word(path_bytes, 13, 2)
    put_word(path_bytes, 14, 128)
    put_word(path_bytes, 15, 0)
    put_word(path_bytes, 16, 2)
    put_word(path_bytes, 17, 2)
    put_word(path_bytes, 18, 0)
    put_word(path_bytes, 19, 128)
    put_word(path_bytes, 20, 6)
    put_word(path_bytes, 21, 0)

    var words: []i32 = core.make_i32(192)
    var spans: []i32 = core.make_i32(8)
    var list: scene.DisplayList = scene.display_list_init(words, spans)
    var payload: []i32 = core.make_i32(18)
    payload[2] = 128
    payload[3] = 128
    var hash_index: Int = 0
    while hash_index < 8:
        payload[4 + hash_index] = 301 + hash_index * 19
        hash_index = hash_index + 1
    payload[12] = -1
    payload[13] = 2
    payload[16] = 128
    payload[17] = 128
    if scene.display_list_begin(list, 24) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_fill_path(), scene.ref_none(), payload) != scene.error_ok() || scene.display_list_commit(list) != scene.error_ok():
        return 1

    var path_entries: []i32 = core.make_i32(15)
    hash_index = 0
    while hash_index < 8:
        path_entries[hash_index] = 301 + hash_index * 19
        hash_index = hash_index + 1
    path_entries[8] = 24
    path_entries[9] = 2
    path_entries[10] = 2
    path_entries[13] = 88
    path_entries[14] = cpu.resource_format_path_blob()
    var glyph_entries: []i32 = core.make_i32(0)
    var glyph_bytes: []u8 = core.make_u8(0)
    let resources: cpu.FrameResources = cpu.frame_resources(glyph_entries, glyph_bytes, 0, path_entries, path_bytes, 1)
    var pixels: []u8 = core.make_u8(16)
    var scratch: []u8 = core.make_u8(0)
    var clips: []i32 = core.make_i32(9)
    var target: cpu.CpuSurface = cpu.init(pixels, scratch, clips, 2, 2, 8)
    if cpu.render(target, list, resources) != scene.error_ok():
        return 2
    if pixels[3] != 255 || pixels[15] != 0:
        return 3
    var pixel_index: Int = 0
    while pixel_index < pixels.len:
        pixels[pixel_index] = 77
        pixel_index = pixel_index + 1
    path_bytes[0] = 0
    if cpu.render(target, list, resources) != scene.error_invalid():
        return 4
    path_bytes[0] = 84
    path_entries[8] = 23
    if cpu.render(target, list, resources) != scene.error_state():
        return 5
    pixel_index = 0
    while pixel_index < pixels.len:
        if pixels[pixel_index] != 77:
            return 6
        pixel_index = pixel_index + 1
    return 42
`)

func TestSurfaceCPURendererFillsLeasedCanonicalPathBlob(t *testing.T) {
	t.Parallel()
	stdout, exitCode := rendererFillsLeasedCanonicalPathBlob.run(t)
	if stdout != "" || exitCode != 42 {
		t.Fatalf("CPU renderer PathBlob fill contract mismatch: stdout=%q exit=%d", stdout, exitCode)
	}
}

var rendererClipsThroughLeasedPathBlob = registerRendererFixture(`module app.main
import lib.core.scene as scene
import lib.core.surface_renderer as cpu

func put_word(bytes: inout []u8, index: Int, value: Int) -> Int
uses mem:
    let base: Int = index * 4
    bytes[base] = value % 256
    bytes[base + 1] = value / 256 % 256
    bytes[base + 2] = value / 65536 % 256
    bytes[base + 3] = value / 16777216 % 256
    return 0

func main() -> Int
uses alloc, mem:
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
    var words: []i32 = core.make_i32(256)
    var spans: []i32 = core.make_i32(8)
    var list: scene.DisplayList = scene.display_list_init(words, spans)
    var path_payload: []i32 = core.make_i32(18)
    path_payload[2] = 128
    path_payload[3] = 128
    var hash_index: Int = 0
    while hash_index < 8:
        path_payload[4 + hash_index] = 701 + hash_index * 37
        hash_index = hash_index + 1
    path_payload[13] = 2
    path_payload[16] = 128
    path_payload[17] = 128
    if scene.display_list_begin(list, 41) != scene.error_ok() || scene.display_list_append_payload(list, scene.display_op_save(), scene.ref_none(), 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_clip_path(), scene.ref_none(), path_payload) != scene.error_ok() || scene.display_list_append_payload(list, scene.display_op_fill_rect(), scene.ref_none(), 8, 0, 0, 128, 128, 255, 255, 255, 255, 0, 0, 0, 0, 0, 0) != scene.error_ok() || scene.display_list_append_payload(list, scene.display_op_restore(), scene.ref_none(), 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0) != scene.error_ok() || scene.display_list_commit(list) != scene.error_ok():
        return 1
    var entries: []i32 = core.make_i32(15)
    hash_index = 0
    while hash_index < 8:
        entries[hash_index] = 701 + hash_index * 37
        hash_index = hash_index + 1
    entries[8] = 41
    entries[9] = 2
    entries[10] = 2
    entries[13] = 88
    entries[14] = cpu.resource_format_path_blob()
    var empty_words: []i32 = core.make_i32(0)
    var empty_bytes: []u8 = core.make_u8(0)
    let resources: cpu.FrameResources = cpu.frame_resources(empty_words, empty_bytes, 0, entries, path_bytes, 1)
    var pixels: []u8 = core.make_u8(16)
    var scratch: []u8 = core.make_u8(0)
    var clips: []i32 = core.make_i32(17)
    var target: cpu.CpuSurface = cpu.init(pixels, scratch, clips, 2, 2, 8)
    if cpu.render(target, list, resources) != scene.error_ok():
        return 2
    if pixels[3] != 255 || pixels[15] != 0:
        return 3
    return 42
`)

func TestSurfaceCPURendererClipsThroughLeasedPathBlob(t *testing.T) {
	t.Parallel()
	stdout, exitCode := rendererClipsThroughLeasedPathBlob.run(t)
	if stdout != "" || exitCode != 42 {
		t.Fatalf("CPU renderer PathBlob clip mismatch: stdout=%q exit=%d", stdout, exitCode)
	}
}

var rendererFillsQuadraticAndCubicPathBlob = registerRendererFixture(`module app.main
import lib.core.scene as scene
import lib.core.surface_renderer as cpu

func put_word(bytes: inout []u8, index: Int, value: Int) -> Int
uses mem:
    let base: Int = index * 4
    bytes[base] = value % 256
    bytes[base + 1] = value / 256 % 256
    bytes[base + 2] = value / 65536 % 256
    bytes[base + 3] = value / 16777216 % 256
    return 0

func main() -> Int
uses alloc, mem:
    // Two closed contours exercise both canonical curve opcodes.
    var path_bytes: []u8 = core.make_u8(136)
    put_word(path_bytes, 0, 826429524)
    put_word(path_bytes, 1, 1)
    put_word(path_bytes, 4, 256)
    put_word(path_bytes, 5, 256)
    put_word(path_bytes, 6, 6)
    put_word(path_bytes, 7, 34)
    put_word(path_bytes, 8, 1)
    put_word(path_bytes, 9, 2)
    put_word(path_bytes, 11, 128)
    put_word(path_bytes, 12, 3)
    put_word(path_bytes, 13, 4)
    put_word(path_bytes, 14, 128)
    put_word(path_bytes, 16, 256)
    put_word(path_bytes, 17, 128)
    put_word(path_bytes, 18, 6)
    put_word(path_bytes, 20, 1)
    put_word(path_bytes, 21, 2)
    put_word(path_bytes, 23, 256)
    put_word(path_bytes, 24, 4)
    put_word(path_bytes, 25, 6)
    put_word(path_bytes, 26, 64)
    put_word(path_bytes, 27, 128)
    put_word(path_bytes, 28, 192)
    put_word(path_bytes, 29, 128)
    put_word(path_bytes, 30, 256)
    put_word(path_bytes, 31, 256)
    put_word(path_bytes, 32, 6)

    var words: []i32 = core.make_i32(192)
    var spans: []i32 = core.make_i32(8)
    var list: scene.DisplayList = scene.display_list_init(words, spans)
    var payload: []i32 = core.make_i32(18)
    payload[2] = 256
    payload[3] = 256
    var hash_index: Int = 0
    while hash_index < 8:
        payload[4 + hash_index] = 401 + hash_index * 23
        hash_index = hash_index + 1
    payload[12] = -16776961
    payload[13] = 1
    payload[16] = 256
    payload[17] = 256
    if scene.display_list_begin(list, 29) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_fill_path(), scene.ref_none(), payload) != scene.error_ok() || scene.display_list_commit(list) != scene.error_ok():
        return 1

    var entries: []i32 = core.make_i32(15)
    hash_index = 0
    while hash_index < 8:
        entries[hash_index] = 401 + hash_index * 23
        hash_index = hash_index + 1
    entries[8] = 29
    entries[9] = 4
    entries[10] = 4
    entries[13] = 136
    entries[14] = cpu.resource_format_path_blob()
    var glyph_entries: []i32 = core.make_i32(0)
    var glyph_pixels: []u8 = core.make_u8(0)
    let resources: cpu.FrameResources = cpu.frame_resources(glyph_entries, glyph_pixels, 0, entries, path_bytes, 1)
    var pixels: []u8 = core.make_u8(64)
    var scratch: []u8 = core.make_u8(0)
    var clips: []i32 = core.make_i32(9)
    var target: cpu.CpuSurface = cpu.init(pixels, scratch, clips, 4, 4, 16)
    if cpu.render(target, list, resources) != scene.error_ok():
        return 2
    var colored: Int = 0
    var pixel_index: Int = 3
    while pixel_index < pixels.len:
        if pixels[pixel_index] > 0:
            colored = colored + 1
        pixel_index = pixel_index + 4
    if colored < 4 || colored >= 16:
        return 3
    return 42
`)

func TestSurfaceCPURendererFillsQuadraticAndCubicPathBlob(t *testing.T) {
	t.Parallel()
	stdout, exitCode := rendererFillsQuadraticAndCubicPathBlob.run(t)
	if stdout != "" || exitCode != 42 {
		t.Fatalf("CPU renderer curved PathBlob fill mismatch: stdout=%q exit=%d", stdout, exitCode)
	}
}

var rendererStrokesLeasedPathBlob = registerRendererFixture(`module app.main
import lib.core.scene as scene
import lib.core.surface_renderer as cpu

func put_word(bytes: inout []u8, index: Int, value: Int) -> Int
uses mem:
    let base: Int = index * 4
    bytes[base] = value % 256
    bytes[base + 1] = value / 256 % 256
    bytes[base + 2] = value / 65536 % 256
    bytes[base + 3] = value / 16777216 % 256
    return 0

func main() -> Int
uses alloc, mem:
    var path_bytes: []u8 = core.make_u8(104)
    put_word(path_bytes, 0, 826429524)
    put_word(path_bytes, 1, 1)
    put_word(path_bytes, 4, 256)
    put_word(path_bytes, 5, 256)
    put_word(path_bytes, 6, 5)
    put_word(path_bytes, 7, 26)
    put_word(path_bytes, 8, 1)
    put_word(path_bytes, 9, 2)
    put_word(path_bytes, 10, 64)
    put_word(path_bytes, 11, 64)
    put_word(path_bytes, 12, 2)
    put_word(path_bytes, 13, 2)
    put_word(path_bytes, 14, 192)
    put_word(path_bytes, 15, 64)
    put_word(path_bytes, 16, 2)
    put_word(path_bytes, 17, 2)
    put_word(path_bytes, 18, 192)
    put_word(path_bytes, 19, 192)
    put_word(path_bytes, 20, 2)
    put_word(path_bytes, 21, 2)
    put_word(path_bytes, 22, 64)
    put_word(path_bytes, 23, 192)
    put_word(path_bytes, 24, 6)

    var words: []i32 = core.make_i32(192)
    var spans: []i32 = core.make_i32(8)
    var list: scene.DisplayList = scene.display_list_init(words, spans)
    var payload: []i32 = core.make_i32(18)
    payload[2] = 384
    payload[3] = 384
    var hash_index: Int = 0
    while hash_index < 8:
        payload[4 + hash_index] = 601 + hash_index * 31
        hash_index = hash_index + 1
    payload[12] = -1
    payload[13] = 64
    payload[16] = 256
    payload[17] = 256
    if scene.display_list_begin(list, 37) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_stroke_path(), scene.ref_none(), payload) != scene.error_ok() || scene.display_list_commit(list) != scene.error_ok():
        return 1

    var entries: []i32 = core.make_i32(15)
    hash_index = 0
    while hash_index < 8:
        entries[hash_index] = 601 + hash_index * 31
        hash_index = hash_index + 1
    entries[8] = 37
    entries[9] = 4
    entries[10] = 4
    entries[13] = 104
    entries[14] = cpu.resource_format_path_blob()
    var empty_words: []i32 = core.make_i32(0)
    var empty_bytes: []u8 = core.make_u8(0)
    let resources: cpu.FrameResources = cpu.frame_resources(empty_words, empty_bytes, 0, entries, path_bytes, 1)
    var pixels: []u8 = core.make_u8(144)
    var scratch: []u8 = core.make_u8(0)
    var clips: []i32 = core.make_i32(21)
    var target: cpu.CpuSurface = cpu.init(pixels, scratch, clips, 6, 6, 24)
    if cpu.render(target, list, resources) != scene.error_ok():
        return 2
    if pixels[35] == 0 || pixels[87] != 0 || pixels[3] != 0:
        return 3
    var empty_payload: []i32 = core.make_i32(0)
    var fill_payload: []i32 = core.make_i32(8)
    fill_payload[2] = 384
    fill_payload[3] = 384
    fill_payload[4] = 255
    fill_payload[7] = 255
    payload[13] = 1
    if scene.display_list_begin(list, 38) != scene.error_ok():
        return 4
    if scene.display_list_append_words(list, scene.display_op_save(), scene.ref_none(), empty_payload) != scene.error_ok():
        return 14
    if scene.display_list_append_words(list, scene.display_op_clip_path(), scene.ref_none(), payload) != scene.error_ok():
        return 24
    if scene.display_list_append_words(list, scene.display_op_fill_rect(), scene.ref_none(), fill_payload) != scene.error_ok():
        return 34
    if scene.display_list_append_words(list, scene.display_op_restore(), scene.ref_none(), empty_payload) != scene.error_ok() || scene.display_list_commit(list) != scene.error_ok():
        return 44
    entries[8] = 38
    var clear_index: Int = 0
    while clear_index < pixels.len:
        pixels[clear_index] = 0
        clear_index = clear_index + 1
    if cpu.render(target, list, resources) != scene.error_ok():
        return 5
    if pixels[3] != 0 || pixels[35] <= 0 || pixels[35] >= 255 || pixels[87] != 255:
        return 6
    return 42
`)

func TestSurfaceCPURendererStrokesLeasedPathBlob(t *testing.T) {
	t.Parallel()
	stdout, exitCode := rendererStrokesLeasedPathBlob.run(t)
	if stdout != "" || exitCode != 42 {
		t.Fatalf("CPU renderer PathBlob stroke/clip mismatch: stdout=%q exit=%d", stdout, exitCode)
	}
}

var rendererAppliesNestedTranslationTransform = registerRendererFixture(`module app.main
import lib.core.scene as scene
import lib.core.surface_renderer as cpu

func main() -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(256)
    var spans: []i32 = core.make_i32(8)
    var list: scene.DisplayList = scene.display_list_init(words, spans)
    var transform: []i32 = core.make_i32(6)
    transform[0] = 65536
    transform[3] = 65536
    transform[4] = 64
    transform[5] = 64
    if scene.display_list_begin(list, 43) != scene.error_ok() || scene.display_list_append_payload(list, scene.display_op_save(), scene.ref_none(), 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_transform(), scene.ref_none(), transform) != scene.error_ok() || scene.display_list_append_payload(list, scene.display_op_clip_rect(), scene.ref_none(), 4, 0, 0, 64, 64, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0) != scene.error_ok() || scene.display_list_append_payload(list, scene.display_op_fill_rect(), scene.ref_none(), 8, 0, 0, 128, 128, 255, 255, 255, 255, 0, 0, 0, 0, 0, 0) != scene.error_ok() || scene.display_list_append_payload(list, scene.display_op_restore(), scene.ref_none(), 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0) != scene.error_ok() || scene.display_list_append_payload(list, scene.display_op_fill_rect(), scene.ref_none(), 8, 0, 0, 64, 64, 255, 0, 0, 255, 0, 0, 0, 0, 0, 0) != scene.error_ok() || scene.display_list_commit(list) != scene.error_ok():
        return 1
    var pixels: []u8 = core.make_u8(36)
    var scratch: []u8 = core.make_u8(54)
    var clips: []i32 = core.make_i32(25)
    var empty_words: []i32 = core.make_i32(0)
    var empty_bytes: []u8 = core.make_u8(0)
    let resources: cpu.FrameResources = cpu.frame_resources(empty_words, empty_bytes, 0, empty_words, empty_bytes, 0)
    var target: cpu.CpuSurface = cpu.init(pixels, scratch, clips, 3, 3, 12)
    let rendered: Int = cpu.render(target, list, resources)
    if rendered != scene.error_ok():
        return 20 + rendered
    if pixels[2] != 255 || pixels[3] != 255 || pixels[16] != 255 || pixels[17] != 255 || pixels[18] != 255 || pixels[19] != 255 || pixels[35] != 0:
        return 3
    var rotated_words: []i32 = core.make_i32(160)
    var rotated_spans: []i32 = core.make_i32(8)
    var rotated: scene.DisplayList = scene.display_list_init(rotated_words, rotated_spans)
    transform[0] = 0
    transform[1] = 65536
    transform[2] = -65536
    transform[3] = 0
    transform[4] = 128
    transform[5] = 0
    var empty_payload: []i32 = core.make_i32(0)
    if scene.display_list_begin(rotated, 44) != scene.error_ok() || scene.display_list_append_words(rotated, scene.display_op_save(), scene.ref_none(), empty_payload) != scene.error_ok() || scene.display_list_append_words(rotated, scene.display_op_transform(), scene.ref_none(), transform) != scene.error_ok() || scene.display_list_append_payload(rotated, scene.display_op_fill_rect(), scene.ref_none(), 8, 0, 0, 64, 128, 255, 255, 255, 255, 0, 0, 0, 0, 0, 0) != scene.error_ok() || scene.display_list_append_words(rotated, scene.display_op_restore(), scene.ref_none(), empty_payload) != scene.error_ok() || scene.display_list_commit(rotated) != scene.error_ok():
        return 4
    var pixel_index: Int = 0
    while pixel_index < pixels.len:
        pixels[pixel_index] = 0
        pixel_index = pixel_index + 1
    if cpu.render(target, rotated, resources) != scene.error_ok():
        return 5
    if pixels[3] != 255 || pixels[7] != 255 || pixels[11] != 0 || pixels[15] != 0 || pixels[19] != 0:
        return 6
    return 42
`)

func TestSurfaceCPURendererAppliesNestedTranslationTransform(t *testing.T) {
	t.Parallel()
	stdout, exitCode := rendererAppliesNestedTranslationTransform.run(t)
	if stdout != "" || exitCode != 42 {
		t.Fatalf("CPU renderer nested translation mismatch: stdout=%q exit=%d", stdout, exitCode)
	}
}

var rendererAppliesNonUniformScaleTransform = registerRendererFixture(`module app.main
import lib.core.scene as scene
import lib.core.surface_renderer as cpu

func main() -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(192)
    var spans: []i32 = core.make_i32(8)
    var list: scene.DisplayList = scene.display_list_init(words, spans)
    var transform: []i32 = core.make_i32(6)
    transform[0] = 131072
    transform[3] = 65536
    var fill: []i32 = core.make_i32(8)
    fill[2] = 64
    fill[3] = 64
    fill[4] = 255
    fill[5] = 255
    fill[6] = 255
    fill[7] = 255
    var empty: []i32 = core.make_i32(0)
    if scene.display_list_begin(list, 46) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_save(), scene.ref_none(), empty) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_transform(), scene.ref_none(), transform) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_fill_rect(), scene.ref_none(), fill) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_restore(), scene.ref_none(), empty) != scene.error_ok() || scene.display_list_commit(list) != scene.error_ok():
        return 1
    var pixels: []u8 = core.make_u8(36)
    var scratch: []u8 = core.make_u8(54)
    var clips: []i32 = core.make_i32(25)
    var empty_resources: []i32 = core.make_i32(0)
    var no_bytes: []u8 = core.make_u8(0)
    let resources: cpu.FrameResources = cpu.frame_resources(empty_resources, no_bytes, 0, empty_resources, no_bytes, 0)
    var target: cpu.CpuSurface = cpu.init(pixels, scratch, clips, 3, 3, 12)
    if cpu.render(target, list, resources) != scene.error_ok():
        return 2
    if pixels[3] != 255 || pixels[7] != 255 || pixels[15] != 0 || pixels[19] != 0 || pixels[23] != 0:
        return 3
    return 42
`)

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
