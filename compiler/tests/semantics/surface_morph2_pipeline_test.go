package compiler_test

import "testing"

func TestSurfaceMorph2RecipeFlowsThroughCanonicalCPUPipeline(t *testing.T) {
	t.Parallel()
	src := `module app.main
import lib.core.morph as morph
import lib.core.scene as scene
import lib.core.surface_renderer as cpu

func main() -> Int
uses alloc, mem:
    var arena_words: []i32 = core.make_i32(4096)
    var arena_bytes: []u8 = core.make_u8(256)
    var token_words: []i32 = core.make_i32(morph.precision_token_word_count())
    var layout_words: []i32 = core.make_i32(scene.layout_constraints_word_count())
    var arena: scene.SceneArena = scene.arena_init_for_window(arena_words, arena_bytes, 96)
    let tokens: morph.TokenTable = morph.precision_token_table(token_words)
    let context: morph.TokenContext = morph.token_context(morph.theme_graphite_id(), morph.contrast_standard_id(), morph.density_normal_id(), 0, morph.state_pressed_id())
    if scene.begin_scene(arena) != scene.error_ok():
        return 1
    let label: scene.TextRef = scene.draft_text(arena, "Зібрати")
    let constraints: scene.LayoutConstraints = morph.recipe_layout(tokens, context, morph.recipe_kind_button(), 32 * 64, 32 * 64, layout_words)
    let layout: scene.LayoutRef = scene.draft_layout_constraints(arena, constraints)
    let spec: morph.MorphRecipeSpec = morph.MorphRecipeSpec(key: scene.key(11, 13), parent: scene.ref_none(), content: label, layout: layout, kind: morph.recipe_kind_button(), action: 77, state: morph.state_pressed_id(), width: 32 * 64, height: 32 * 64, flags: 0)
    let node: scene.NodeRef = morph.recipe_draft(arena, tokens, context, spec)
    if scene.node_ref_is_none(node) || scene.commit_scene(arena) != scene.error_ok():
        return 2

    let resolved: scene.ResolvedScene = scene.resolved_scene(arena)
    let active_paint: scene.PaintLayer = scene.paint_layer_at(arena, scene.node_paint(arena, node), 0)
    if active_paint.blur != 0 || active_paint.offset_x != 0 || active_paint.offset_y != 0:
        return 20
    if !scene.asset_ref_is_none(scene.node_asset(arena, node)):
        return 21
    var event_words: []i32 = core.make_i32(10)
    var event_text: []u8 = core.make_u8(8)
    var event_route: []i32 = core.make_i32(6)
    var event_state: []i32 = core.make_i32(scene.event_runtime_state_len())
    var events: scene.EventRuntime = scene.event_runtime_init(event_words, event_text, event_route, event_state)
    if scene.event_runtime_reset(events) != scene.error_ok() || scene.event_request_focus(events, arena, resolved, scene.key(11, 13)) != scene.error_ok():
        return 22
    if scene.event_enqueue_text(events, scene.ui_event(scene.event_kind_text(), 96, 0, 0, 0, 0, 1, 0), "ї") != scene.error_ok() || scene.event_prepare_next(events, arena, resolved) != scene.error_ok():
        return 23
    let target_step: scene.EventRouteStep = scene.event_route_step_at(events, 0)
    if target_step.phase != scene.event_phase_target() || target_step.action.hi != scene.event_action_namespace() || target_step.action.lo != 77:
        return 24
    var layout_entries: []i32 = core.make_i32(32)
    var layout_index: []i32 = core.make_i32(8)
    var dirty_roots: []i32 = core.make_i32(4)
    var cache: scene.LayoutCache = scene.layout_cache_init(layout_entries, layout_index, dirty_roots)
    var intrinsic_words: []i32 = core.make_i32(1)
    let intrinsic: scene.IntrinsicMeasurements = scene.intrinsic_measurements(intrinsic_words, 0)
    if scene.layout_cache_bind(cache, arena, resolved) != scene.error_ok() || scene.layout_cache_compute(cache, arena, resolved, 32 * 64, 32 * 64, intrinsic) != scene.error_ok():
        return 3

    var display_words: []i32 = core.make_i32(1024)
    var span_words: []i32 = core.make_i32(64)
    var list: scene.DisplayList = scene.display_list_init(display_words, span_words)
    var run_words: []i32 = core.make_i32(7)
    run_words[0] = 11
    run_words[1] = 13
    run_words[2] = 0
    run_words[3] = 0
    run_words[4] = 1
    run_words[5] = 14 * 64
    run_words[6] = 255
    var glyph_words: []i32 = core.make_i32(1)
    let runs: scene.GlyphRunTable = scene.glyph_run_table(run_words, glyph_words, 1)
    let display_status: Int = scene.display_list_build(list, arena, resolved, cache, runs)
    if display_status != scene.error_ok():
        return 40 + display_status

    var pixels: []u8 = core.make_u8(4096)
    var scratch: []u8 = core.make_u8(0)
    var clips: []i32 = core.make_i32(64)
    var resource_entries: []i32 = core.make_i32(0)
    var resource_pixels: []u8 = core.make_u8(0)
    let resources: cpu.FrameResources = cpu.glyph_mask_table(resource_entries, resource_pixels, 0)
    var target: cpu.CpuSurface = cpu.init(pixels, scratch, clips, 32, 32, 128)
    if cpu.render(target, list, resources) != scene.error_ok():
        return 5
    let center: Int = 16 * 128 + 16 * 4
    if pixels[center] != 238 || pixels[center + 1] != 99 || pixels[center + 2] != 64 || pixels[center + 3] != 255:
        return 6
    return 42
`
	stdout, exitCode := buildAndRunSurfaceSceneOnArena(t, src)
	if stdout != "" || exitCode != 42 {
		t.Fatalf("Morph 2 canonical CPU pipeline mismatch: stdout=%q exit=%d", stdout, exitCode)
	}
}
