package compiler_test

import "testing"

var fixtureDisplayListBuildsOptionalTransactionalCommandOffsetIndex = displayListFixtures.register(
	`module app.main
import lib.core.scene as scene

func append_three(list: inout scene.DisplayList, generation: Int) -> Int
uses alloc, mem:
    var empty: []i32 = core.make_i32(0)
    if scene.display_list_begin(list, generation) != scene.error_ok():
        return 1
    if scene.display_list_append_words(list, scene.display_op_save(), scene.ref_none(), empty) != scene.error_ok():
        return 2
    if scene.display_list_append_payload(list, scene.display_op_fill_rect(), scene.ref_none(), 8, 0, 0, 128, 64, 10, 20, 30, 255, 0, 0, 0, 0, 0, 0) != scene.error_ok():
        return 3
    if scene.display_list_append_words(list, scene.display_op_restore(), scene.ref_none(), empty) != scene.error_ok():
        return 4
    return scene.display_list_commit(list)

func main() -> Int
uses alloc, mem:
    var indexed_words: []i32 = core.make_i32(256)
    var indexed_spans: []i32 = core.make_i32(32)
    var indexed: scene.DisplayList = scene.display_list_init(indexed_words, indexed_spans)
    if append_three(indexed, 71) != scene.error_ok() || !scene.display_list_has_command_index(indexed):
        return 1
    if scene.display_list_command_start(indexed, 0) != 11 || scene.display_list_command_start(indexed, 1) != 23 || scene.display_list_command_start(indexed, 2) != 43:
        return 2
    if scene.display_list_command_opcode(indexed, 1) != scene.display_op_fill_rect() || scene.display_list_command_payload_at(indexed, 1, 6) != 30:
        return 3
    var fallback_words: []i32 = core.make_i32(256)
    var fallback_spans: []i32 = core.make_i32(4)
    var fallback: scene.DisplayList = scene.display_list_init(fallback_words, fallback_spans)
    if append_three(fallback, 72) != scene.error_ok() || scene.display_list_has_command_index(fallback):
        return 4
    if scene.display_list_command_start(fallback, 2) != 43 || scene.display_list_command_payload_at(fallback, 1, 6) != 30:
        return 5
    return 42
`)

func TestSurfaceDisplayListBuildsOptionalTransactionalCommandOffsetIndex(t *testing.T) {
	t.Parallel()
	stdout, exitCode := fixtureDisplayListBuildsOptionalTransactionalCommandOffsetIndex.run(t)
	if stdout != "" || exitCode != 42 {
		t.Fatalf("DisplayList command offset index mismatch: stdout=%q exit=%d", stdout, exitCode)
	}
}

var fixtureDisplayListImageCommandPreservesFullAssetIdentity = displayListFixtures.register(
	`module app.main
import lib.core.scene as scene

func constraints(values: inout []i32) -> scene.LayoutConstraints
uses mem:
    return scene.layout_constraints(values, scene.layout_mode_overlay(), 0, 0, scene.layout_size_fill(), scene.layout_size_fill(), 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, scene.layout_align_start(), scene.layout_align_start(), scene.layout_justify_start(), scene.layout_wrap_none(), scene.layout_overflow_visible(), scene.layout_overflow_visible(), 0, 0, 0, 1, 1, 0, 0, 1, 1, scene.layout_dock_none(), 0, 0, 0)

func main() -> Int
uses alloc, mem:
    var arena_words: []i32 = core.make_i32(1024)
    var arena_bytes: []u8 = core.make_u8(64)
    var arena: scene.SceneArena = scene.arena_init_for_window(arena_words, arena_bytes, 91)
    var constraint_words: []i32 = core.make_i32(scene.layout_constraints_word_count())
    var hash_words: []i32 = core.make_i32(8)
    var hash_index: Int = 0
    while hash_index < 8:
        hash_words[hash_index] = 101 + hash_index * 17
        hash_index = hash_index + 1
    if scene.begin_scene(arena) != scene.error_ok():
        return 1
    let layout: scene.LayoutRef = scene.draft_layout_constraints(arena, constraints(constraint_words))
    let asset: scene.AssetRef = scene.draft_asset(arena, scene.asset_props(3, hash_words, 23, 29, 5, 2668, 2))
    let root: scene.NodeRef = scene.draft_node_resolved(arena, scene.key(7, 9), scene.ref_none(), scene.text_none(), scene.paint_none(), layout, scene.interaction_none(), scene.state_none(), scene.motion_none(), asset, 0, scene.text_none(), scene.text_none(), 0, false)
    if scene.node_ref_is_none(root) || scene.commit_scene(arena) != scene.error_ok():
        return 2
    // The scene and DisplayList must own identity rather than borrow this input.
    hash_words[0] = 9999
    hash_words[7] = 9999
    let resolved: scene.ResolvedScene = scene.resolved_scene(arena)
    var layout_entries: []i32 = core.make_i32(32)
    var layout_index: []i32 = core.make_i32(8)
    var dirty: []i32 = core.make_i32(4)
    var cache: scene.LayoutCache = scene.layout_cache_init(layout_entries, layout_index, dirty)
    var intrinsic_words: []i32 = core.make_i32(1)
    let intrinsic: scene.IntrinsicMeasurements = scene.intrinsic_measurements(intrinsic_words, 0)
    if scene.layout_cache_bind(cache, arena, resolved) != scene.error_ok() || scene.layout_cache_compute(cache, arena, resolved, 640, 480, intrinsic) != scene.error_ok():
        return 3
    var run_words: []i32 = core.make_i32(1)
    var glyph_words: []i32 = core.make_i32(1)
    let runs: scene.GlyphRunTable = scene.glyph_run_table(run_words, glyph_words, 0)
    var command_words: []i32 = core.make_i32(256)
    var span_words: []i32 = core.make_i32(16)
    var list: scene.DisplayList = scene.display_list_init(command_words, span_words)
    if scene.display_list_build(list, arena, resolved, cache, runs) != scene.error_ok() || scene.display_list_command_count(list) != 3 || scene.display_list_command_opcode(list, 1) != scene.display_op_image():
        return 4
    if scene.display_list_command_payload_at(list, 1, 4) != 3:
        return 5
    var verify_index: Int = 0
    while verify_index < 8:
        if scene.display_list_command_payload_at(list, 1, 5 + verify_index) != 101 + verify_index * 17:
            return 10 + verify_index
        verify_index = verify_index + 1
    if scene.display_list_command_payload_at(list, 1, 13) != 23 || scene.display_list_command_payload_at(list, 1, 14) != 29 || scene.display_list_command_payload_at(list, 1, 15) != 5 || scene.display_list_command_payload_at(list, 1, 16) != 2668 || scene.display_list_command_payload_at(list, 1, 17) != 2:
        return 30
    return 42
`)

func TestSurfaceDisplayListImageCommandPreservesFullAssetIdentity(t *testing.T) {
	t.Parallel()
	stdout, exitCode := fixtureDisplayListImageCommandPreservesFullAssetIdentity.run(t)
	if stdout != "" || exitCode != 42 {
		t.Fatalf("DisplayList image identity contract mismatch: stdout=%q exit=%d", stdout, exitCode)
	}
}

var fixtureDisplayListBuildsPathCommandDirectlyFromResolvedScene = displayListFixtures.register(
	`module app.main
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

func constraints(values: inout []i32) -> scene.LayoutConstraints
uses mem:
    return scene.layout_constraints(values, scene.layout_mode_overlay(), 0, 0, scene.layout_size_fill(), scene.layout_size_fill(), 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, scene.layout_align_start(), scene.layout_align_start(), scene.layout_justify_start(), scene.layout_wrap_none(), scene.layout_overflow_clip(), scene.layout_overflow_clip(), 0, 0, 0, 1, 1, 0, 0, 1, 1, scene.layout_dock_none(), 0, 0, 0)

func main() -> Int
uses alloc, mem:
    var arena_words: []i32 = core.make_i32(1024)
    var arena_bytes: []u8 = core.make_u8(64)
    var arena: scene.SceneArena = scene.arena_init_for_window(arena_words, arena_bytes, 92)
    var constraint_words: []i32 = core.make_i32(scene.layout_constraints_word_count())
    var hash_words: []i32 = core.make_i32(8)
    var hash_index: Int = 0
    while hash_index < 8:
        hash_words[hash_index] = 501 + hash_index * 29
        hash_index = hash_index + 1
    if scene.begin_scene(arena) != scene.error_ok():
        return 1
    let layout: scene.LayoutRef = scene.draft_layout_constraints(arena, constraints(constraint_words))
    let paint: scene.PaintRef = scene.draft_paint_style(arena, scene.paint_layer(1, 17, 34, 51, 255, 0, 64, 0, 0, 0), scene.corner_radii_empty(), scene.gradient_props_empty(), scene.shadow_props_empty())
    let asset: scene.AssetRef = scene.draft_asset(arena, scene.asset_props(4, hash_words, 2, 2, 2, 88, 4))
    let root: scene.NodeRef = scene.draft_node_resolved(arena, scene.key(8, 10), scene.ref_none(), scene.text_none(), paint, layout, scene.interaction_none(), scene.state_none(), scene.motion_none(), asset, 0, scene.text_none(), scene.text_none(), 0, false)
    if scene.node_ref_is_none(root) || scene.commit_scene(arena) != scene.error_ok():
        return 2
    let resolved: scene.ResolvedScene = scene.resolved_scene(arena)
    var layout_entries: []i32 = core.make_i32(32)
    var layout_index: []i32 = core.make_i32(8)
    var dirty: []i32 = core.make_i32(4)
    var cache: scene.LayoutCache = scene.layout_cache_init(layout_entries, layout_index, dirty)
    var intrinsic_words: []i32 = core.make_i32(1)
    let intrinsic: scene.IntrinsicMeasurements = scene.intrinsic_measurements(intrinsic_words, 0)
    if scene.layout_cache_bind(cache, arena, resolved) != scene.error_ok() || scene.layout_cache_compute(cache, arena, resolved, 128, 128, intrinsic) != scene.error_ok():
        return 3
    var run_words: []i32 = core.make_i32(1)
    var glyph_words: []i32 = core.make_i32(1)
    let runs: scene.GlyphRunTable = scene.glyph_run_table(run_words, glyph_words, 0)
    var command_words: []i32 = core.make_i32(256)
    var span_words: []i32 = core.make_i32(16)
    var list: scene.DisplayList = scene.display_list_init(command_words, span_words)
    let built: Int = scene.display_list_build(list, arena, resolved, cache, runs)
    if built != scene.error_ok():
        return 40 + built
    if scene.display_list_command_count(list) != 5:
        return 50 + scene.display_list_command_count(list)
    if scene.display_list_command_opcode(list, 1) != scene.display_op_clip_path():
        return 60 + scene.display_list_command_opcode(list, 1)
    if scene.display_list_command_opcode(list, 2) != scene.display_op_fill_path() || scene.display_list_command_opcode(list, 3) != scene.display_op_stroke_path():
        return 80
    if scene.display_list_command_payload_at(list, 2, 12) != 287454207 || scene.display_list_command_payload_at(list, 2, 13) != 2 || scene.display_list_command_payload_at(list, 2, 14) != 0 || scene.display_list_command_payload_at(list, 2, 15) != 0 || scene.display_list_command_payload_at(list, 2, 16) != 128 || scene.display_list_command_payload_at(list, 2, 17) != 128:
        return 5
    hash_index = 0
    while hash_index < 8:
        if scene.display_list_command_payload_at(list, 1, 4 + hash_index) != 501 + hash_index * 29 || scene.display_list_command_payload_at(list, 2, 4 + hash_index) != 501 + hash_index * 29:
            return 10 + hash_index
        hash_index = hash_index + 1
    if scene.display_list_command_visual_width(list, 2) != 128 || scene.display_list_command_visual_height(list, 2) != 128:
        return 30
    if scene.display_list_command_payload_at(list, 3, 13) != 64 || scene.display_list_command_visual_x(list, 3) != -32 || scene.display_list_command_visual_y(list, 3) != -32 || scene.display_list_command_visual_width(list, 3) != 192 || scene.display_list_command_visual_height(list, 3) != 192:
        return 32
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
    var path_entries: []i32 = core.make_i32(15)
    hash_index = 0
    while hash_index < 8:
        path_entries[hash_index] = 501 + hash_index * 29
        hash_index = hash_index + 1
    path_entries[8] = scene.display_list_generation(list)
    path_entries[9] = 2
    path_entries[10] = 2
    path_entries[13] = 88
    path_entries[14] = cpu.resource_format_path_blob()
    var empty_words: []i32 = core.make_i32(0)
    var empty_bytes: []u8 = core.make_u8(0)
    let resources: cpu.FrameResources = cpu.frame_resources(empty_words, empty_bytes, 0, path_entries, path_bytes, 1)
    var pixels: []u8 = core.make_u8(16)
    var scratch: []u8 = core.make_u8(0)
    var clips: []i32 = core.make_i32(17)
    var target: cpu.CpuSurface = cpu.init(pixels, scratch, clips, 2, 2, 8)
    let rendered: Int = cpu.render(target, list, resources)
    if rendered != scene.error_ok():
        return 50 + rendered
    if pixels[3] != 255:
        return 70
    if pixels[15] != 0:
        return 91
    return 42
`)

func TestSurfaceDisplayListBuildsPathCommandDirectlyFromResolvedScene(t *testing.T) {
	t.Parallel()
	stdout, exitCode := fixtureDisplayListBuildsPathCommandDirectlyFromResolvedScene.run(t)
	if stdout != "" || exitCode != 42 {
		t.Fatalf("ResolvedScene path DisplayList contract mismatch: stdout=%q exit=%d", stdout, exitCode)
	}
}

var fixtureDisplayListBuildsCanonicalTypedCommandsFromResolvedScene = displayListFixtures.register(
	`module app.main
import lib.core.scene as scene

func root_constraints(values: inout []i32) -> scene.LayoutConstraints
uses mem:
    return scene.layout_constraints(values, scene.layout_mode_overlay(), 0, 0, scene.layout_size_fill(), scene.layout_size_fill(), 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, scene.layout_align_start(), scene.layout_align_start(), scene.layout_justify_start(), scene.layout_wrap_none(), scene.layout_overflow_clip(), scene.layout_overflow_clip(), 0, 0, 4, 1, 1, 0, 0, 1, 1, scene.layout_dock_none(), 0, 0, 0)

func main() -> Int
uses alloc, mem:
    var arena_words: []i32 = core.make_i32(2048)
    var arena_bytes: []u8 = core.make_u8(256)
    var arena: scene.SceneArena = scene.arena_init_for_window(arena_words, arena_bytes, 71)
    var constraints_words: []i32 = core.make_i32(scene.layout_constraints_word_count())
    if scene.begin_scene(arena) != scene.error_ok():
        return 1
    let content: scene.TextRef = scene.draft_text(arena, "Привіт")
    let text_style: scene.TextStyleRef = scene.draft_text_style(arena, scene.text_style_props(1, 896, 400, 100, 0, 287454207, 0, 1088, 0, scene.text_none(), 0, 0))
    let paint: scene.PaintRef = scene.draft_paint_style(arena, scene.paint_layer(1, 17, 34, 51, 238, 14, 2, 0, 0, 0), scene.corner_radii(6, 10, 14, 18), scene.gradient_props(2, 0, 0, 6400, 3200, 287454020, 0, 1432778632, 65536, 1), scene.shadow_props(16909060, 5, 7, 19, 3, 2, 224))
    let layout: scene.LayoutRef = scene.draft_layout_constraints(arena, root_constraints(constraints_words))
    let accessibility: scene.AccessibilityRef = scene.draft_accessibility(arena, 0, scene.text_none(), scene.text_none(), scene.text_none(), scene.key_none(), scene.key_none(), 0, false, -1, -1)
    let root: scene.NodeRef = scene.draft_node_styled_accessible(arena, scene.key(10, 20), scene.ref_none(), content, paint, layout, scene.interaction_none(), scene.state_none(), scene.motion_none(), scene.asset_none(), text_style, accessibility)
    if scene.node_ref_is_none(root) || scene.commit_scene(arena) != scene.error_ok():
        return 2

    let resolved: scene.ResolvedScene = scene.resolved_scene(arena)
    var layout_entries: []i32 = core.make_i32(32)
    var layout_index: []i32 = core.make_i32(8)
    var dirty: []i32 = core.make_i32(4)
    var cache: scene.LayoutCache = scene.layout_cache_init(layout_entries, layout_index, dirty)
    // Match the shaped run below: two advances (500 + 510) and its 17 px
    // line box. DisplayList glyph bounds are content measurements, not the
    // fill-sized root border box.
    var intrinsic_words: []i32 = core.make_i32(4)
    intrinsic_words[0] = 10
    intrinsic_words[1] = 20
    intrinsic_words[2] = 1010
    intrinsic_words[3] = 1088
    let intrinsic: scene.IntrinsicMeasurements = scene.intrinsic_measurements(intrinsic_words, 1)
    if scene.layout_cache_bind(cache, arena, resolved) != scene.error_ok() || scene.layout_cache_compute(cache, arena, resolved, 1280, 800, intrinsic) != scene.error_ok():
        return 3

    // Run entry: key, glyph start/count, font id, size 26.6 and premultiplied RGBA.
    var run_words: []i32 = core.make_i32(7)
    run_words[0] = 10
    run_words[1] = 20
    run_words[2] = 0
    run_words[3] = 2
    run_words[4] = 7
    run_words[5] = 896
    run_words[6] = 287454207
    var glyph_words: []i32 = core.make_i32(12)
    glyph_words[0] = 41
    glyph_words[1] = 0
    glyph_words[2] = 500
    glyph_words[6] = 42
    glyph_words[7] = 2
    glyph_words[8] = 510
    let runs: scene.GlyphRunTable = scene.glyph_run_table(run_words, glyph_words, 1)

    var command_words: []i32 = core.make_i32(384)
    var span_words: []i32 = core.make_i32(32)
    var list: scene.DisplayList = scene.display_list_init(command_words, span_words)
    let build_result: Int = scene.display_list_build(list, arena, resolved, cache, runs)
    if build_result != scene.error_ok():
        return 40 + build_result
    if scene.display_list_command_count(list) != 7 || scene.display_list_span_count(list) != 1:
        return 5
    let root_span: Int = scene.display_list_span_find(list, scene.key(10, 20))
    if root_span != 0 || scene.display_list_span_field_at(list, root_span, 2) != 0 || scene.display_list_span_field_at(list, root_span, 3) != 7 || scene.display_list_span_field_at(list, root_span, 4) == 0 && scene.display_list_span_field_at(list, root_span, 5) == 0:
        return 51
    if scene.display_list_command_opcode(list, 0) != scene.display_op_save() || scene.display_list_command_opcode(list, 1) != scene.display_op_shadow_rrect() || scene.display_list_command_opcode(list, 2) != scene.display_op_clip_rrect() || scene.display_list_command_opcode(list, 3) != scene.display_op_gradient_rrect() || scene.display_list_command_opcode(list, 4) != scene.display_op_border_rrect() || scene.display_list_command_opcode(list, 5) != scene.display_op_glyph_run() || scene.display_list_command_opcode(list, 6) != scene.display_op_restore():
        return 6
    if scene.display_list_command_payload_at(list, 1, 11) != 6 || scene.display_list_command_payload_at(list, 1, 12) != 10 || scene.display_list_command_payload_at(list, 1, 13) != 14 || scene.display_list_command_payload_at(list, 1, 14) != 18:
        return 61
    if scene.display_list_command_payload_at(list, 1, 10) != 224 || scene.display_list_command_payload_at(list, 1, 11) != 6 || scene.display_list_command_payload_at(list, 1, 12) != 10 || scene.display_list_command_payload_at(list, 1, 13) != 14 || scene.display_list_command_payload_at(list, 1, 14) != 18 || scene.display_list_command_visual_x(list, 1) != -17 || scene.display_list_command_visual_y(list, 1) != -15 || scene.display_list_command_visual_width(list, 1) != 1324 || scene.display_list_command_visual_height(list, 1) != 844:
        return 61
    if scene.display_list_command_node_slot(list, 3) != root.slot || scene.display_list_command_payload_at(list, 3, 0) != 2 || scene.display_list_command_payload_at(list, 3, 5) != 0 || scene.display_list_command_payload_at(list, 3, 9) != 287454020:
        return 7
    if scene.display_list_command_payload_at(list, 5, 0) != 0:
        return 80
    // The canonical glyph run uses measured content width, not the root's
    // fill-sized border box.
    let glyph_width: Int = scene.display_list_command_payload_at(list, 5, 2)
    if glyph_width != 1010:
        return 82
    // Payload 3 of a glyph run is the baseline offset from the run top, which
    // render_glyph_run adds to the pen. A 14px run on a 17px line leaves 3px of
    // leading, half above the em box, and the baseline sits 50/64 em below it.
    if scene.display_list_command_payload_at(list, 5, 3) != 96 + 700:
        return 83
    if scene.display_list_command_payload_at(list, 5, 4) != 7:
        return 84
    if scene.display_list_command_payload_at(list, 5, 5) != 896:
        return 85
    if scene.display_list_command_payload_at(list, 5, 8) != 2:
        return 88
    if scene.display_list_command_payload_at(list, 5, 9) != 41:
        return 89
    if scene.display_list_command_payload_at(list, 5, 15) != 42:
        return 95
    glyph_words[0] = 999
    glyph_words[6] = 998
    if scene.display_list_command_payload_at(list, 5, 9) != 41 || scene.display_list_command_payload_at(list, 5, 15) != 42:
        return 81
    glyph_words[0] = 41
    glyph_words[6] = 42
    let first_hash: scene.DisplayHash = scene.display_list_hash(list)
    if first_hash.hi == 0 && first_hash.lo == 0:
        return 9

    var second_words: []i32 = core.make_i32(384)
    var second_spans: []i32 = core.make_i32(32)
    var second: scene.DisplayList = scene.display_list_init(second_words, second_spans)
    if scene.display_list_build(second, arena, resolved, cache, runs) != scene.error_ok():
        return 10
    let second_hash: scene.DisplayHash = scene.display_list_hash(second)
    if first_hash.hi != second_hash.hi || first_hash.lo != second_hash.lo || scene.display_list_words_equal(list, second) == false:
        return 11
    run_words[5] = 1024
    var mismatch_words: []i32 = core.make_i32(384)
    var mismatch_spans: []i32 = core.make_i32(32)
    var mismatch: scene.DisplayList = scene.display_list_init(mismatch_words, mismatch_spans)
    if scene.display_list_build(mismatch, arena, resolved, cache, runs) != scene.error_invalid():
        return 12
    return 42
`)

func TestSurfaceDisplayListBuildsCanonicalTypedCommandsFromResolvedScene(t *testing.T) {
	t.Parallel()
	stdout, exitCode := fixtureDisplayListBuildsCanonicalTypedCommandsFromResolvedScene.run(t)
	if stdout != "" || exitCode != 42 {
		t.Fatalf("canonical DisplayList contract mismatch: stdout=%q exit=%d", stdout, exitCode)
	}
}

var (
	fixtureDisplayListRejectsNoncanonicalLayerEffectsWithoutReplacingActiveList = displayListFixtures.
		register(`module app.main
import lib.core.scene as scene

func constraints(values: inout []i32) -> scene.LayoutConstraints
uses mem:
    return scene.layout_constraints(values, scene.layout_mode_overlay(), 0, 0, scene.layout_size_fill(), scene.layout_size_fill(), 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, scene.layout_align_start(), scene.layout_align_start(), scene.layout_justify_start(), scene.layout_wrap_none(), scene.layout_overflow_visible(), scene.layout_overflow_visible(), 0, 0, 0, 1, 1, 0, 0, 1, 1, scene.layout_dock_none(), 0, 0, 0)

func main() -> Int
uses alloc, mem:
    var list_words: []i32 = core.make_i32(512)
    var span_words: []i32 = core.make_i32(32)
    var list: scene.DisplayList = scene.display_list_init(list_words, span_words)
    if scene.display_list_begin(list, 7) != scene.error_ok() || scene.display_list_append(list, scene.display_op_save(), scene.ref_none(), 0, 0, 0, 0, 0, 0, 0, 0) != scene.error_ok() || scene.display_list_commit(list) != scene.error_ok():
        return 1

    var arena_words: []i32 = core.make_i32(1024)
    var arena_bytes: []u8 = core.make_u8(64)
    var arena: scene.SceneArena = scene.arena_init_for_window(arena_words, arena_bytes, 74)
    var constraint_words: []i32 = core.make_i32(scene.layout_constraints_word_count())
    if scene.begin_scene(arena) != scene.error_ok():
        return 2
    let layout: scene.LayoutRef = scene.draft_layout_constraints(arena, constraints(constraint_words))
    let paint: scene.PaintRef = scene.draft_paint_style(arena, scene.paint_layer(1, 1, 2, 3, 255, 0, 0, 64, 0, 0), scene.corner_radii_empty(), scene.gradient_props_empty(), scene.shadow_props_empty())
    let root: scene.NodeRef = scene.draft_node_resolved(arena, scene.key(1, 2), scene.ref_none(), scene.text_none(), paint, layout, scene.interaction_none(), scene.state_none(), scene.motion_none(), scene.asset_none(), 0, scene.text_none(), scene.text_none(), 0, false)
    if scene.node_ref_is_none(root) || scene.commit_scene(arena) != scene.error_ok():
        return 3
    let resolved: scene.ResolvedScene = scene.resolved_scene(arena)
    var layout_entries: []i32 = core.make_i32(32)
    var layout_index: []i32 = core.make_i32(8)
    var dirty: []i32 = core.make_i32(4)
    var cache: scene.LayoutCache = scene.layout_cache_init(layout_entries, layout_index, dirty)
    var intrinsic_words: []i32 = core.make_i32(1)
    let intrinsic: scene.IntrinsicMeasurements = scene.intrinsic_measurements(intrinsic_words, 0)
    if scene.layout_cache_bind(cache, arena, resolved) != scene.error_ok() || scene.layout_cache_compute(cache, arena, resolved, 640, 480, intrinsic) != scene.error_ok():
        return 4
    var run_words: []i32 = core.make_i32(1)
    var glyph_words: []i32 = core.make_i32(1)
    let runs: scene.GlyphRunTable = scene.glyph_run_table(run_words, glyph_words, 0)
    if scene.display_list_build(list, arena, resolved, cache, runs) != scene.error_unsupported():
        return 5
    if scene.display_list_generation(list) != 7 || scene.display_list_command_count(list) != 1 || scene.display_list_command_opcode(list, 0) != scene.display_op_save():
        return 6
    return 42
`)
)

func TestSurfaceDisplayListRejectsNoncanonicalLayerEffectsWithoutReplacingActiveList(t *testing.T) {
	t.Parallel()
	stdout, exitCode :=
		fixtureDisplayListRejectsNoncanonicalLayerEffectsWithoutReplacingActiveList.run(t)
	if stdout != "" || exitCode != 42 {
		t.Fatalf("DisplayList noncanonical layer effect boundary mismatch: stdout=%q exit=%d", stdout, exitCode)
	}
}

var fixtureDisplayListPaintsStaticSceneWithUnscheduledMotionMetadata = displayListFixtures.register(
	`module app.main
import lib.core.scene as scene

func constraints(values: inout []i32) -> scene.LayoutConstraints
uses mem:
    return scene.layout_constraints(values, scene.layout_mode_overlay(), 0, 0, scene.layout_size_fill(), scene.layout_size_fill(), 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, scene.layout_align_start(), scene.layout_align_start(), scene.layout_justify_start(), scene.layout_wrap_none(), scene.layout_overflow_visible(), scene.layout_overflow_visible(), 0, 0, 0, 1, 1, 0, 0, 1, 1, scene.layout_dock_none(), 0, 0, 0)

func main() -> Int
uses alloc, mem:
    var list_words: []i32 = core.make_i32(256)
    var span_words: []i32 = core.make_i32(32)
    var list: scene.DisplayList = scene.display_list_init(list_words, span_words)
    if scene.display_list_begin(list, 7) != scene.error_ok() || scene.display_list_append(list, scene.display_op_save(), scene.ref_none(), 0, 0, 0, 0, 0, 0, 0, 0) != scene.error_ok() || scene.display_list_commit(list) != scene.error_ok():
        return 1

    var arena_words: []i32 = core.make_i32(1024)
    var arena_bytes: []u8 = core.make_u8(64)
    var arena: scene.SceneArena = scene.arena_init_for_window(arena_words, arena_bytes, 72)
    var constraint_words: []i32 = core.make_i32(scene.layout_constraints_word_count())
    if scene.begin_scene(arena) != scene.error_ok():
        return 2
    let layout: scene.LayoutRef = scene.draft_layout_constraints(arena, constraints(constraint_words))
    let paint: scene.PaintRef = scene.draft_paint_style(arena, scene.paint_layer(1, 1, 2, 3, 255, 0, 0, 0, 0, 0), scene.corner_radii_empty(), scene.gradient_props_empty(), scene.shadow_props_empty())
    let motion: scene.MotionRef = scene.draft_motion(arena, scene.motion_props(120, 0, 1, 0, 64, 0, 64, 64, 255, 128))
    let root: scene.NodeRef = scene.draft_node_resolved(arena, scene.key(1, 2), scene.ref_none(), scene.text_none(), paint, layout, scene.interaction_none(), scene.state_none(), motion, scene.asset_none(), 0, scene.text_none(), scene.text_none(), 0, false)
    if scene.node_ref_is_none(root) || scene.commit_scene(arena) != scene.error_ok():
        return 3
    let resolved: scene.ResolvedScene = scene.resolved_scene(arena)
    var layout_entries: []i32 = core.make_i32(32)
    var layout_index: []i32 = core.make_i32(8)
    var dirty: []i32 = core.make_i32(4)
    var cache: scene.LayoutCache = scene.layout_cache_init(layout_entries, layout_index, dirty)
    var intrinsic_words: []i32 = core.make_i32(1)
    let intrinsic: scene.IntrinsicMeasurements = scene.intrinsic_measurements(intrinsic_words, 0)
    if scene.layout_cache_bind(cache, arena, resolved) != scene.error_ok() || scene.layout_cache_compute(cache, arena, resolved, 640, 480, intrinsic) != scene.error_ok():
        return 4
    var run_words: []i32 = core.make_i32(1)
    var glyph_words: []i32 = core.make_i32(1)
    let runs: scene.GlyphRunTable = scene.glyph_run_table(run_words, glyph_words, 0)
    if scene.display_list_build(list, arena, resolved, cache, runs) != scene.error_ok():
        return 5
    if scene.display_list_generation(list) != resolved.epoch || scene.display_list_command_count(list) != 3 || scene.display_list_command_opcode(list, 1) != scene.display_op_fill_rrect():
        return 6
    return 42
`)

func TestSurfaceDisplayListPaintsStaticSceneWithUnscheduledMotionMetadata(t *testing.T) {
	t.Parallel()
	stdout, exitCode := fixtureDisplayListPaintsStaticSceneWithUnscheduledMotionMetadata.run(t)
	if stdout != "" || exitCode != 42 {
		t.Fatalf("DisplayList static motion metadata mismatch: stdout=%q exit=%d", stdout, exitCode)
	}
}

var fixtureDisplayListUsesZOrderAndReappliesAncestorClips = displayListFixtures.register(
	`module app.main
import lib.core.scene as scene

func constraints(values: inout []i32, mode: Int, width_kind: Int, height_kind: Int, width: Int, height: Int, overflow: Int, z: Int) -> scene.LayoutConstraints
uses mem:
    return scene.layout_constraints(values, mode, 0, 0, width_kind, height_kind, width, height, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, scene.layout_align_start(), scene.layout_align_start(), scene.layout_justify_start(), scene.layout_wrap_none(), overflow, overflow, 0, 0, z, 1, 1, 0, 0, 1, 1, scene.layout_dock_none(), 0, 0, 0)

func main() -> Int
uses alloc, mem:
    var arena_words: []i32 = core.make_i32(2048)
    var arena_bytes: []u8 = core.make_u8(64)
    var arena: scene.SceneArena = scene.arena_init_for_window(arena_words, arena_bytes, 73)
    var root_words: []i32 = core.make_i32(scene.layout_constraints_word_count())
    var high_words: []i32 = core.make_i32(scene.layout_constraints_word_count())
    var low_words: []i32 = core.make_i32(scene.layout_constraints_word_count())
    if scene.begin_scene(arena) != scene.error_ok():
        return 1
    let root_layout: scene.LayoutRef = scene.draft_layout_constraints(arena, constraints(root_words, scene.layout_mode_overlay(), scene.layout_size_fill(), scene.layout_size_fill(), 0, 0, scene.layout_overflow_clip(), 0))
    let root: scene.NodeRef = scene.draft_node_resolved(arena, scene.key(1, 1), scene.ref_none(), scene.text_none(), scene.paint_none(), root_layout, scene.interaction_none(), scene.state_none(), scene.motion_none(), scene.asset_none(), 0, scene.text_none(), scene.text_none(), 0, false)
    let high_layout: scene.LayoutRef = scene.draft_layout_constraints(arena, constraints(high_words, scene.layout_mode_absolute(), scene.layout_size_fixed(), scene.layout_size_fixed(), 640, 640, scene.layout_overflow_visible(), 9))
    let high: scene.NodeRef = scene.draft_node_resolved(arena, scene.key(2, 2), root, scene.text_none(), scene.paint_none(), high_layout, scene.interaction_none(), scene.state_none(), scene.motion_none(), scene.asset_none(), 0, scene.text_none(), scene.text_none(), 0, false)
    let low_layout: scene.LayoutRef = scene.draft_layout_constraints(arena, constraints(low_words, scene.layout_mode_absolute(), scene.layout_size_fixed(), scene.layout_size_fixed(), 640, 640, scene.layout_overflow_visible(), 2))
    let low: scene.NodeRef = scene.draft_node_resolved(arena, scene.key(3, 3), root, scene.text_none(), scene.paint_none(), low_layout, scene.interaction_none(), scene.state_none(), scene.motion_none(), scene.asset_none(), 0, scene.text_none(), scene.text_none(), 0, false)
    if scene.node_ref_is_none(high) || scene.node_ref_is_none(low) || scene.commit_scene(arena) != scene.error_ok():
        return 2
    let resolved: scene.ResolvedScene = scene.resolved_scene(arena)
    var layout_entries: []i32 = core.make_i32(80)
    var layout_index: []i32 = core.make_i32(16)
    var dirty: []i32 = core.make_i32(8)
    var cache: scene.LayoutCache = scene.layout_cache_init(layout_entries, layout_index, dirty)
    var intrinsic_words: []i32 = core.make_i32(1)
    let intrinsic: scene.IntrinsicMeasurements = scene.intrinsic_measurements(intrinsic_words, 0)
    if scene.layout_cache_bind(cache, arena, resolved) != scene.error_ok() || scene.layout_cache_compute(cache, arena, resolved, 1280, 800, intrinsic) != scene.error_ok():
        return 3
    var list_words: []i32 = core.make_i32(512)
    var span_words: []i32 = core.make_i32(64)
    var list: scene.DisplayList = scene.display_list_init(list_words, span_words)
    var run_words: []i32 = core.make_i32(1)
    var glyph_words: []i32 = core.make_i32(1)
    let runs: scene.GlyphRunTable = scene.glyph_run_table(run_words, glyph_words, 0)
    if scene.display_list_build(list, arena, resolved, cache, runs) != scene.error_ok() || scene.display_list_command_count(list) != 9:
        return 4
    if scene.display_list_command_node_slot(list, 0) != root.slot || scene.display_list_command_node_slot(list, 3) != low.slot || scene.display_list_command_node_slot(list, 4) != root.slot || scene.display_list_command_opcode(list, 4) != scene.display_op_clip_rrect() || scene.display_list_command_node_slot(list, 6) != high.slot || scene.display_list_command_node_slot(list, 7) != root.slot:
        return 5
    return 42
`)

func TestSurfaceDisplayListUsesZOrderAndReappliesAncestorClips(t *testing.T) {
	t.Parallel()
	stdout, exitCode := fixtureDisplayListUsesZOrderAndReappliesAncestorClips.run(t)
	if stdout != "" || exitCode != 42 {
		t.Fatalf("DisplayList z-order/ancestor clip mismatch: stdout=%q exit=%d", stdout, exitCode)
	}
}

var fixtureDisplayListCommitIsTransactionalOnCapacityFailure = displayListFixtures.register(
	`module app.main
import lib.core.scene as scene

func main() -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(48)
    var spans: []i32 = core.make_i32(8)
    var list: scene.DisplayList = scene.display_list_init(words, spans)
    if scene.display_list_begin(list, 17) != scene.error_ok() || scene.display_list_append(list, scene.display_op_save(), scene.ref_none(), 0, 0, 0, 0, 0, 0, 0, 0) != scene.error_ok() || scene.display_list_commit(list) != scene.error_ok():
        return 1
    let before: scene.DisplayHash = scene.display_list_hash(list)
    if scene.display_list_begin(list, 18) != scene.error_ok():
        return 2
    var index: Int = 0
    var failed: Bool = false
    while index < 8:
        if scene.display_list_append(list, scene.display_op_shadow_rrect(), scene.ref_none(), 1, 2, 3, 4, 5, 6, 7, 8) != scene.error_ok():
            failed = true
        index = index + 1
    if !failed || scene.display_list_commit(list) != scene.error_capacity():
        return 3
    let after: scene.DisplayHash = scene.display_list_hash(list)
    if before.hi != after.hi || before.lo != after.lo || scene.display_list_generation(list) != 17 || scene.display_list_command_count(list) != 1:
        return 4
    return 42
`)

func TestSurfaceDisplayListCommitIsTransactionalOnCapacityFailure(t *testing.T) {
	t.Parallel()
	stdout, exitCode := fixtureDisplayListCommitIsTransactionalOnCapacityFailure.run(t)
	if stdout != "" || exitCode != 42 {
		t.Fatalf("transactional DisplayList contract mismatch: stdout=%q exit=%d", stdout, exitCode)
	}
}

var fixtureDisplayListAppliesTranslationToExactVisualBounds = displayListFixtures.register(
	`module app.main
import lib.core.scene as scene

func main() -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(320)
    var spans: []i32 = core.make_i32(8)
    var list: scene.DisplayList = scene.display_list_init(words, spans)
    var transform: []i32 = core.make_i32(6)
    transform[0] = 65536
    transform[3] = 65536
    transform[4] = 64
    transform[5] = 128
    var scale: []i32 = core.make_i32(6)
    scale[0] = 131072
    scale[3] = 131072
    if scene.display_list_begin(list, 47) != scene.error_ok() || scene.display_list_append_payload(list, scene.display_op_save(), scene.ref_none(), 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_transform(), scene.ref_none(), transform) != scene.error_ok() || scene.display_list_append_payload(list, scene.display_op_fill_rect(), scene.ref_none(), 8, 0, 0, 64, 64, 255, 255, 255, 255, 0, 0, 0, 0, 0, 0) != scene.error_ok() || scene.display_list_append_payload(list, scene.display_op_restore(), scene.ref_none(), 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0) != scene.error_ok() || scene.display_list_append_payload(list, scene.display_op_fill_rect(), scene.ref_none(), 8, 0, 0, 64, 64, 255, 0, 0, 255, 0, 0, 0, 0, 0, 0) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_transform(), scene.ref_none(), scale) != scene.error_ok() || scene.display_list_append_payload(list, scene.display_op_fill_rect(), scene.ref_none(), 8, 0, 0, 64, 64, 255, 255, 255, 255, 0, 0, 0, 0, 0, 0) != scene.error_ok() || scene.display_list_commit(list) != scene.error_ok():
        return 1
    if scene.display_list_command_visual_x(list, 2) != 64 || scene.display_list_command_visual_y(list, 2) != 128 || scene.display_list_command_visual_width(list, 2) != 64 || scene.display_list_command_visual_height(list, 2) != 64:
        return 2
    if scene.display_list_command_visual_x(list, 4) != 0 || scene.display_list_command_visual_y(list, 4) != 0:
        return 3
    if scene.display_list_command_visual_width(list, 6) != 128 || scene.display_list_command_visual_height(list, 6) != 128:
        return 4
    return 42
`)

func TestSurfaceDisplayListAppliesTranslationToExactVisualBounds(t *testing.T) {
	t.Parallel()
	stdout, exitCode := fixtureDisplayListAppliesTranslationToExactVisualBounds.run(t)
	if stdout != "" || exitCode != 42 {
		t.Fatalf("DisplayList translation bounds mismatch: stdout=%q exit=%d", stdout, exitCode)
	}
}

var fixtureDisplayListAppliesAffineMatrixToExactVisualBounds = displayListFixtures.register(
	`module app.main
import lib.core.scene as scene

func main() -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(192)
    var spans: []i32 = core.make_i32(8)
    var list: scene.DisplayList = scene.display_list_init(words, spans)
    var transform: []i32 = core.make_i32(6)
    transform[1] = 65536
    transform[2] = -65536
    transform[4] = 128
    var fill: []i32 = core.make_i32(8)
    fill[2] = 64
    fill[3] = 128
    fill[4] = 255
    fill[7] = 255
    if scene.display_list_begin(list, 53) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_transform(), scene.ref_none(), transform) != scene.error_ok() || scene.display_list_append_words(list, scene.display_op_fill_rect(), scene.ref_none(), fill) != scene.error_ok() || scene.display_list_commit(list) != scene.error_ok():
        return 1
    if scene.display_list_command_visual_x(list, 1) != 0 || scene.display_list_command_visual_y(list, 1) != 0 || scene.display_list_command_visual_width(list, 1) != 128 || scene.display_list_command_visual_height(list, 1) != 64:
        return 2
    return 42
`)

func TestSurfaceDisplayListAppliesAffineMatrixToExactVisualBounds(t *testing.T) {
	t.Parallel()
	stdout, exitCode := fixtureDisplayListAppliesAffineMatrixToExactVisualBounds.run(t)
	if stdout != "" || exitCode != 42 {
		t.Fatalf("DisplayList affine bounds mismatch: stdout=%q exit=%d", stdout, exitCode)
	}
}
