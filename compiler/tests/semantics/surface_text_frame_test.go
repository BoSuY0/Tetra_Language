package compiler_test

import "testing"

func TestSurfaceTextRuntimeAllocationSnapshotMeasuresShapeAndRaster(t *testing.T) {
	t.Parallel()
	src := `module app.main
import lib.core.surface as surface
import lib.core.text as text

func main() -> Int
uses alloc, mem, surface:
    var handle_words: []i32 = core.make_i32(1)
    let registration: surface.FontRegistration = surface.register_font_pack(text.font_pack_common(), handle_words)
    if registration.status != surface.text_status_ok():
        return 1
    var before: []i32 = core.make_i32(4)
    var after_shape: []i32 = core.make_i32(4)
    var after_raster: []i32 = core.make_i32(4)
    var tiny_snapshot: []i32 = core.make_i32(3)
    tiny_snapshot[0] = 77
    if surface.allocation_snapshot(tiny_snapshot) != surface.text_status_insufficient_capacity() || tiny_snapshot[0] != 77:
        return 12
    var glyphs: []i32 = core.make_i32(64)
    var required: []i32 = core.make_i32(1)
    var metrics: []i32 = core.make_i32(8)
    var pixels: []u8 = core.make_u8(4096)
    var text_bytes: []u8 = core.make_u8(2)
    text_bytes[0] = 209
    text_bytes[1] = 151
    var warm_index: Int = 0
    while warm_index < 8:
        let warm_shape: surface.TextShapeResult = surface.shape_utf8(registration.font, text_bytes, 16 * 64, 1, glyphs, required)
        if warm_shape.status != surface.text_status_ok() || warm_shape.glyph_count != 1:
            return 2
        let warm_raster: surface.GlyphRasterResult = surface.raster_glyph(registration.font, glyphs[0], 16 * 64, pixels, metrics, required)
        if warm_raster.status != surface.text_status_ok() || warm_raster.required_bytes <= 0:
            return 3
        warm_index = warm_index + 1
    if surface.allocation_snapshot(before) != surface.text_status_ok():
        return 4
    let shaped: surface.TextShapeResult = surface.shape_utf8(registration.font, text_bytes, 16 * 64, 1, glyphs, required)
    if shaped.status != surface.text_status_ok() || shaped.glyph_count != 1:
        return 5
    if surface.allocation_snapshot(after_shape) != surface.text_status_ok():
        return 6
    if after_shape[0] < before[0] || after_shape[1] < before[1]:
        return 21
    let rastered: surface.GlyphRasterResult = surface.raster_glyph(registration.font, glyphs[0], 16 * 64, pixels, metrics, required)
    if rastered.status != surface.text_status_ok() || rastered.required_bytes <= 0:
        return 8
    if surface.allocation_snapshot(after_raster) != surface.text_status_ok():
        return 9
    if after_raster[0] < after_shape[0] || after_raster[1] < after_shape[1]:
        return 22
    if surface.release_font(registration.font) != surface.text_status_ok():
        return 11
    if after_raster[0] - before[0] > 4 || after_raster[1] - before[1] > 16384:
        return 23
    return 42
`
	stdout, exitCode := buildAndRunSurfaceScene(t, src)
	if stdout != "" || exitCode != 42 {
		t.Fatalf("runtime allocation snapshot mismatch: stdout=%q exit=%d", stdout, exitCode)
	}
}

func TestSurfaceTextFrameShapesPinnedStudioIconGlyphs(t *testing.T) {
	t.Parallel()
	src := `module app.main
import lib.core.surface as surface
import lib.core.text as text

func main() -> Int
uses alloc, mem, surface:
    var handle_words: []i32 = core.make_i32(1)
    let common: surface.FontRegistration = surface.register_font_pack(text.font_pack_common(), handle_words)
    let emoji: surface.FontRegistration = surface.register_font_pack(text.font_pack_emoji(), handle_words)
    if common.status != surface.text_status_ok() || emoji.status != surface.text_status_ok():
        return 1
    var handles: []i32 = core.make_i32(2)
    handles[0] = common.font.value
    handles[1] = emoji.font.value
    let fallback: text.FontFallbackChain = text.font_fallback_chain(handles, 2, text.font_pack_emoji())
    var icon_bytes: []u8 = core.make_u8(256)
    var icon_words: []i32 = core.make_i32(64)
    var icons: text.TextModel = text.model_init(icon_bytes, icon_words, 64, 4, 0, 1)
    let inserted: text.TextEditResult = text.model_insert_string(icons, "◀▶⚙▪▫⌨✅")
    if !inserted.ok:
        return 2
    var scratch: []i32 = core.make_i32(256)
    var required: []i32 = core.make_i32(1)
    let shaped: text.FallbackShapeResult = text.shape_fallback_cluster(fallback, __method.borrow(icons.bytes.prefix(text.model_len(icons))), 14 * 64, 0, scratch, required)
    if shaped.status != text.fallback_status_ok() || shaped.glyph_count < 7:
        return 3
    let release_common: Int = surface.release_font(common.font)
    let release_emoji: Int = surface.release_font(emoji.font)
    if release_common != surface.text_status_ok() || release_emoji != surface.text_status_ok():
        return 4
    return 42
`
	stdout, exitCode := buildAndRunSurfaceScene(t, src)
	if stdout != "" || exitCode != 42 {
		t.Fatalf("Studio pinned icon shaping mismatch: stdout=%q exit=%d", stdout, exitCode)
	}
}

func TestSurfaceTextFrameBuildsRealSceneGlyphsAndMasks(t *testing.T) {
	t.Parallel()
	src := `module app.main
import lib.core.scene as scene
import lib.core.surface as surface
import lib.core.text as text
import lib.core.surface_renderer as cpu
import lib.core.surface_text_frame as text_frame

func root_constraints(values: inout []i32) -> scene.LayoutConstraints
uses mem:
    return scene.layout_constraints(values, scene.layout_mode_overlay(), 0, 0, scene.layout_size_fill(), scene.layout_size_fill(), 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, scene.layout_align_start(), scene.layout_align_start(), scene.layout_justify_start(), scene.layout_wrap_none(), scene.layout_overflow_clip(), scene.layout_overflow_clip(), 0, 0, 4, 1, 1, 0, 0, 1, 1, scene.layout_dock_none(), 0, 0, 0)

func main() -> Int
uses alloc, mem, surface:
    var handle_words: []i32 = core.make_i32(1)
    let registration: surface.FontRegistration = surface.register_font_pack(text.font_pack_common(), handle_words)
    let arabic_registration: surface.FontRegistration = surface.register_font_pack(text.font_pack_arabic(), handle_words)
    if registration.status != surface.text_status_ok() || arabic_registration.status != surface.text_status_ok():
        return 1
    var fallback_handles: []i32 = core.make_i32(2)
    fallback_handles[0] = registration.font.value
    fallback_handles[1] = arabic_registration.font.value
    let fallback: text.FontFallbackChain = text.font_fallback_chain(fallback_handles, 2, text.font_pack_arabic())

    var arena_words: []i32 = core.make_i32(2048)
    var arena_bytes: []u8 = core.make_u8(256)
    var constraint_words: []i32 = core.make_i32(scene.layout_constraints_word_count())
    var arena: scene.SceneArena = scene.arena_init_for_window(arena_words, arena_bytes, 77)
    if scene.begin_scene(arena) != scene.error_ok():
        return 2
    let content: scene.TextRef = scene.draft_text(arena, "ії\nسلام")
    let layout: scene.LayoutRef = scene.draft_layout_constraints(arena, root_constraints(constraint_words))
    let style: scene.TextStyleRef = scene.draft_text_style(arena, scene.text_style_props(1, 18 * 64, 400, 100, 0, 255, 0, 24 * 64, 0, scene.text_none(), 0, 0))
    let accessibility: scene.AccessibilityRef = scene.draft_accessibility(arena, 1, content, scene.text_none(), scene.text_none(), scene.key_none(), scene.key_none(), 0, false, 0, 0)
    let node: scene.NodeRef = scene.draft_node_styled_accessible(arena, scene.key(7, 9), scene.ref_none(), content, scene.paint_none(), layout, scene.interaction_none(), scene.state_none(), scene.motion_none(), scene.asset_none(), style, accessibility)
    if scene.node_ref_is_none(node):
        return 30
    if scene.commit_scene(arena) != scene.error_ok():
        return 31
    let resolved: scene.ResolvedScene = scene.resolved_scene(arena)
    if scene.text_byte_len(arena, scene.node_text(arena, node)) != 13:
        return 32

    var run_words: []i32 = core.make_i32(44)
    var glyph_words: []i32 = core.make_i32(1024)
    var glyph_entries: []i32 = core.make_i32(704)
    var glyph_pixels: []u8 = core.make_u8(32768)
    var builder: text_frame.TextFrameBuilder = text_frame.init(run_words, glyph_words, glyph_entries, glyph_pixels)
    var text_scratch: []u8 = core.make_u8(64)
    var shape_scratch: []i32 = core.make_i32(256)
    var raster_scratch: []u8 = core.make_u8(8192)
    var metrics: []i32 = core.make_i32(8)
    var required: []i32 = core.make_i32(1)
    let text_frame_status: Int = text_frame.build(builder, arena, resolved, fallback, text_scratch, shape_scratch, raster_scratch, metrics, required)
    if text_frame_status != scene.error_ok():
        return 40 + text_frame_status
    if text_frame.run_count(builder) != 2 || text_frame.glyph_count(builder) < 4 || text_frame.resource_count(builder) < 4 || text_frame.generation(builder) != scene.resolved_scene_epoch(resolved):
        return 5
    let committed_glyph_count: Int = text_frame.glyph_count(builder)
    let committed_resource_count: Int = text_frame.resource_count(builder)
    var tiny_shape: []i32 = core.make_i32(1)
    if text_frame.build(builder, arena, resolved, fallback, text_scratch, tiny_shape, raster_scratch, metrics, required) != scene.error_capacity():
        return 51
    if text_frame.run_count(builder) != 2 || text_frame.glyph_count(builder) != committed_glyph_count || text_frame.resource_count(builder) != committed_resource_count || text_frame.generation(builder) != scene.resolved_scene_epoch(resolved):
        return 52
    glyph_pixels[glyph_pixels.len / 2] = 13
    if text_frame.build_incremental(builder, arena, resolved, resolved, fallback, text_scratch, tiny_shape, raster_scratch, metrics, required) != scene.error_ok() || text_frame.run_count(builder) != 2 || text_frame.glyph_count(builder) != committed_glyph_count || text_frame.resource_count(builder) != committed_resource_count:
        return 53
    if glyph_pixels[glyph_pixels.len / 2] != 13:
        return 54
    if text_frame.incremental_fast_path_count(builder) != 1:
        return 55
    if scene.begin_scene(arena) != scene.error_ok():
        return 56
    let changed_content: scene.TextRef = scene.draft_text(arena, "ії!\nسلام")
    let changed_layout: scene.LayoutRef = scene.draft_layout_constraints(arena, root_constraints(constraint_words))
    let changed_style: scene.TextStyleRef = scene.draft_text_style(arena, scene.text_style_props(1, 18 * 64, 400, 100, 0, 255, 0, 24 * 64, 0, scene.text_none(), 0, 0))
    let changed_accessibility: scene.AccessibilityRef = scene.draft_accessibility(arena, 1, changed_content, scene.text_none(), scene.text_none(), scene.key_none(), scene.key_none(), 0, false, 0, 0)
    let changed_node: scene.NodeRef = scene.draft_node_styled_accessible(arena, scene.key(7, 9), scene.ref_none(), changed_content, scene.paint_none(), changed_layout, scene.interaction_none(), scene.state_none(), scene.motion_none(), scene.asset_none(), changed_style, changed_accessibility)
    if scene.node_ref_is_none(changed_node) || scene.commit_scene(arena) != scene.error_ok():
        return 57
    let changed_resolved: scene.ResolvedScene = scene.resolved_scene(arena)
    if text_frame.build_incremental(builder, arena, resolved, changed_resolved, fallback, text_scratch, shape_scratch, raster_scratch, metrics, required) != scene.error_ok() || text_frame.incremental_fast_path_count(builder) != 2 || text_frame.generation(builder) != scene.resolved_scene_epoch(changed_resolved):
        return 58

    var layout_entries: []i32 = core.make_i32(32)
    var layout_index: []i32 = core.make_i32(8)
    var dirty: []i32 = core.make_i32(4)
    var cache: scene.LayoutCache = scene.layout_cache_init(layout_entries, layout_index, dirty)
    var intrinsic_words: []i32 = core.make_i32(1)
    let intrinsic: scene.IntrinsicMeasurements = scene.intrinsic_measurements(intrinsic_words, 0)
    if scene.layout_cache_bind(cache, arena, changed_resolved) != scene.error_ok() || scene.layout_cache_compute(cache, arena, changed_resolved, 128 * 64, 64 * 64, intrinsic) != scene.error_ok():
        return 6

    var missing_display_words: []i32 = core.make_i32(256)
    var missing_span_words: []i32 = core.make_i32(16)
    var missing_list: scene.DisplayList = scene.display_list_init(missing_display_words, missing_span_words)
    var no_run_words: []i32 = core.make_i32(1)
    var no_glyph_words: []i32 = core.make_i32(1)
    let no_runs: scene.GlyphRunTable = scene.glyph_run_table(no_run_words, no_glyph_words, 0)
    if scene.display_list_build(missing_list, arena, changed_resolved, cache, no_runs) != scene.error_unsupported():
        return 61

    var display_words: []i32 = core.make_i32(2048)
    var span_words: []i32 = core.make_i32(64)
    var list: scene.DisplayList = scene.display_list_init(display_words, span_words)
    let runs: scene.GlyphRunTable = text_frame.glyph_runs(builder)
    let second_run_glyph_start: Int = runs.runs[13]
    if second_run_glyph_start < 0 || runs.glyphs[second_run_glyph_start * 6 + 5] >= 0:
        return 62
    if scene.display_list_build(list, arena, changed_resolved, cache, runs) != scene.error_ok():
        return 7
    var pixels: []u8 = core.make_u8(128 * 64 * 4)
    var render_scratch: []u8 = core.make_u8(0)
    var clips: []i32 = core.make_i32(64)
    var target: cpu.CpuSurface = cpu.init(pixels, render_scratch, clips, 128, 64, 128 * 4)
    let resources: cpu.FrameResources = text_frame.frame_resources(builder)
    if cpu.render_with_glyphs(target, list, resources) != scene.error_ok():
        return 8
    var pixel: Int = 3
    var painted: Bool = false
    while pixel < pixels.len:
        if pixels[pixel] > 0:
            painted = true
        pixel = pixel + 4
    let release_status: Int = surface.release_font(registration.font)
    let arabic_release_status: Int = surface.release_font(arabic_registration.font)
    if !painted || release_status != surface.text_status_ok() || arabic_release_status != surface.text_status_ok():
        return 9
    return 42
`

	stdout, exitCode := buildAndRunSurfaceSceneOnArena(t, src)
	if stdout != "" || exitCode != 42 {
		t.Fatalf("canonical scene text-frame pipeline mismatch: stdout=%q exit=%d", stdout, exitCode)
	}
}
