package compiler_test

import "testing"

func TestSurfaceMotionOverridesDriveCanonicalDisplayListAndCPUPixels(t *testing.T) {
	t.Parallel()
	src := `module app.main
import lib.core.scene as scene
import lib.core.surface_renderer as cpu

func main() -> Int
uses alloc, mem:
    var arena_words: []i32 = core.make_i32(2048)
    var arena_bytes: []u8 = core.make_u8(64)
    var arena: scene.SceneArena = scene.arena_init_for_window(arena_words, arena_bytes, 100)
    var constraint_words: []i32 = core.make_i32(scene.layout_constraints_word_count())
    if scene.begin_scene(arena) != scene.error_ok():
        return 1
    let constraints: scene.LayoutConstraints = scene.layout_constraints(constraint_words, scene.layout_mode_absolute(), 0, 0, scene.layout_size_fixed(), scene.layout_size_fixed(), 64, 64, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, scene.layout_align_start(), scene.layout_align_start(), scene.layout_justify_start(), scene.layout_wrap_none(), scene.layout_overflow_visible(), scene.layout_overflow_visible(), 0, 0, 0, 1, 1, 0, 0, 1, 1, scene.layout_dock_none(), 0, 0, 0)
    let layout: scene.LayoutRef = scene.draft_layout_constraints(arena, constraints)
    let paint: scene.PaintRef = scene.draft_paint_style(arena, scene.paint_layer(1, 255, 255, 255, 255, 0, 0, 0, 0, 0), scene.corner_radii_empty(), scene.gradient_props_empty(), scene.shadow_props_empty())
    let node: scene.NodeRef = scene.draft_node_resolved(arena, scene.key(8, 12), scene.ref_none(), scene.text_none(), paint, layout, scene.interaction_none(), scene.state_none(), scene.motion_none(), scene.asset_none(), 0, scene.text_none(), scene.text_none(), 0, false)
    if scene.node_ref_is_none(node) || scene.commit_scene(arena) != scene.error_ok():
        return 2
    let resolved: scene.ResolvedScene = scene.resolved_scene(arena)
    var entries: []i32 = core.make_i32(32)
    var key_index: []i32 = core.make_i32(8)
    var dirty: []i32 = core.make_i32(4)
    var cache: scene.LayoutCache = scene.layout_cache_init(entries, key_index, dirty)
    var intrinsic_words: []i32 = core.make_i32(1)
    let intrinsic: scene.IntrinsicMeasurements = scene.intrinsic_measurements(intrinsic_words, 0)
    if scene.layout_cache_bind(cache, arena, resolved) != scene.error_ok() || scene.layout_cache_compute(cache, arena, resolved, 3 * 64, 2 * 64, intrinsic) != scene.error_ok():
        return 3

    var override_words: []i32 = core.make_i32(scene.motion_override_stride())
    var overrides: scene.MotionOverrides = scene.motion_overrides(override_words, resolved.epoch)
    if scene.motion_override_put(overrides, scene.key(8, 12), 64, 0, 65536, 65536, 128) != scene.error_ok():
        return 4
    var display_words: []i32 = core.make_i32(512)
    var spans: []i32 = core.make_i32(32)
    var list: scene.DisplayList = scene.display_list_init(display_words, spans)
    var run_words: []i32 = core.make_i32(1)
    var glyph_words: []i32 = core.make_i32(1)
    let runs: scene.GlyphRunTable = scene.glyph_run_table(run_words, glyph_words, 0)
    if scene.display_list_build_animated(list, arena, resolved, cache, runs, overrides) != scene.error_ok():
        return 5
    if scene.display_list_command_count(list) != 6 || scene.display_list_command_opcode(list, 1) != scene.display_op_transform() || scene.display_list_command_opcode(list, 2) != scene.display_op_push_opacity() || scene.display_list_command_opcode(list, 4) != scene.display_op_pop_layer():
        return 6

    var pixels: []u8 = core.make_u8(24)
    var scratch: []u8 = core.make_u8(128)
    var clips: []i32 = core.make_i32(32)
    var resource_words: []i32 = core.make_i32(0)
    var resource_bytes: []u8 = core.make_u8(0)
    let resources: cpu.FrameResources = cpu.frame_resources(resource_words, resource_bytes, 0, resource_words, resource_bytes, 0)
    var target: cpu.CpuSurface = cpu.init(pixels, scratch, clips, 3, 2, 12)
    if cpu.render(target, list, resources) != scene.error_ok():
        return 7
    if pixels[3] != 0 || pixels[7] < 127 || pixels[7] > 128 || pixels[11] != 0:
        return 8
    return 42
`
	stdout, exitCode := buildAndRunSurfaceSceneOnArena(t, src)
	if stdout != "" || exitCode != 42 {
		t.Fatalf("Surface 2 animated DisplayList mismatch: stdout=%q exit=%d", stdout, exitCode)
	}
}
