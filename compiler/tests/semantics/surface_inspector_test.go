package compiler_test

import "testing"

func TestSurfaceInspectorV2CapturesCanonicalLiveStateTransactionally(t *testing.T) {
	t.Parallel()
	src := `module app.main
import lib.core.scene as scene
import lib.core.surface_frame as frame
import lib.core.surface_inspector_v2 as inspector
import lib.core.surface_loop as loop

func main() -> Int
uses alloc, mem:
    var arena_words: []i32 = core.make_i32(1024)
    var arena_bytes: []u8 = core.make_u8(128)
    var arena: scene.SceneArena = scene.arena_init_for_window(arena_words, arena_bytes, 4)
    var constraint_words: []i32 = core.make_i32(scene.layout_constraints_word_count())
    if scene.begin_scene(arena) != scene.error_ok():
        return 1
    let text: scene.TextRef = scene.draft_text(arena, "Inspector")
    let path: scene.TextRef = scene.draft_text(arena, "src/main.tetra")
    let constraints: scene.LayoutConstraints = scene.layout_constraints(constraint_words, scene.layout_mode_absolute(), 64, 128, scene.layout_size_fixed(), scene.layout_size_fixed(), 1280, 640, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, scene.layout_align_start(), scene.layout_align_start(), scene.layout_justify_start(), scene.layout_wrap_none(), scene.layout_overflow_visible(), scene.layout_overflow_visible(), 0, 0, 0, 1, 1, 0, 0, 1, 1, scene.layout_dock_none(), 0, 0, 0)
    let layout: scene.LayoutRef = scene.draft_layout_constraints(arena, constraints)
    let paint: scene.PaintRef = scene.draft_paint_style(arena, scene.paint_layer(1, 30, 60, 90, 255, 0, 0, 0, 0, 0), scene.corner_radii_empty(), scene.gradient_props_empty(), scene.shadow_props_empty())
    let interaction: scene.InteractionRef = scene.draft_interaction(arena, scene.interaction_props(0, 0, 0, 0, 0, 0, 0, 0, scene.event_phase_mask_target(), 0))
    let node: scene.NodeRef = scene.draft_node_resolved(arena, scene.key(7, 9), scene.ref_none(), scene.text_none(), paint, layout, interaction, scene.state_none(), scene.motion_none(), scene.asset_none(), 7, text, scene.text_none(), 3, false)
    if scene.node_ref_is_none(node) || scene.draft_source_location(arena, scene.key(7, 9), path, 41, 5, 2) != scene.error_ok() || scene.draft_token_provenance(arena, scene.key(7, 9), 101, 4, 1, 30, 60, 90, 255) != scene.error_ok() || scene.commit_scene(arena) != scene.error_ok():
        return 2
    let resolved: scene.ResolvedScene = scene.resolved_scene(arena)
    var layout_entries: []i32 = core.make_i32(64)
    var layout_index: []i32 = core.make_i32(8)
    var dirty: []i32 = core.make_i32(4)
    var cache: scene.LayoutCache = scene.layout_cache_init(layout_entries, layout_index, dirty)
    var intrinsic_words: []i32 = core.make_i32(1)
    let intrinsic: scene.IntrinsicMeasurements = scene.intrinsic_measurements(intrinsic_words, 0)
    if scene.layout_cache_bind(cache, arena, resolved) != scene.error_ok() || scene.layout_cache_compute(cache, arena, resolved, 64 * 64, 32 * 64, intrinsic) != scene.error_ok():
        return 3
    var display_words: []i32 = core.make_i32(256)
    var display_spans: []i32 = core.make_i32(32)
    var display: scene.DisplayList = scene.display_list_init(display_words, display_spans)
    var run_words: []i32 = core.make_i32(1)
    var glyph_words: []i32 = core.make_i32(1)
    let runs: scene.GlyphRunTable = scene.glyph_run_table(run_words, glyph_words, 0)
    if scene.display_list_build(display, arena, resolved, cache, runs) != scene.error_ok():
        return 4
    var tile_words: []i32 = core.make_i32(32)
    var damage: frame.FramePlan = frame.init(tile_words)
    if frame.begin(damage, resolved.epoch, 64, 32, 64) != scene.error_ok() || frame.mark_rect(damage, 64, 128, 1280, 640, 64, 32, 64) != scene.error_ok() || frame.commit(damage, resolved.epoch, 64, 32, 64) != scene.error_ok():
        return 5
    var event_words: []i32 = core.make_i32(20)
    var event_text: []u8 = core.make_u8(1)
    var route_words: []i32 = core.make_i32(24)
    var event_state: []i32 = core.make_i32(scene.event_runtime_state_len())
    var events: scene.EventRuntime = scene.event_runtime_init(event_words, event_text, route_words, event_state)
    if scene.event_runtime_reset(events) != scene.error_ok() || scene.event_request_focus(events, arena, resolved, scene.key(7, 9)) != scene.error_ok():
        return 6
    var scheduler: loop.FrameScheduler = loop.scheduler_init()
    if loop.scheduler_begin_frame(scheduler) != loop.status_frame() || loop.scheduler_commit_frame(scheduler, true, true) != loop.status_ok() || loop.scheduler_host_waited(scheduler) != loop.status_ok():
        return 7
    var snapshot_words: []i32 = core.make_i32(inspector.snapshot_words() * 2)
    var snapshot: inspector.InspectorSnapshot = inspector.snapshot_init(snapshot_words)
    if inspector.capture(snapshot, arena, resolved, cache, display, events, damage, scheduler, scene.key(7, 9)) != scene.error_ok():
        return 8
    if inspector.capture_renderer(snapshot, 2, 12000, 3000, true, false, 1, 2, 3) != scene.error_ok():
        return 19
    var renderer_phases: []i32 = core.make_i32(5)
    renderer_phases[0] = 100
    renderer_phases[1] = 200
    renderer_phases[2] = 2400
    renderer_phases[3] = 300
    renderer_phases[4] = 3000
    if inspector.capture_renderer_phases(snapshot, renderer_phases) != scene.error_ok():
        return 20
    let source_path: scene.TextRef = inspector.snapshot_source_path(snapshot, arena)
    if inspector.snapshot_word(snapshot, 2) != resolved.epoch || inspector.snapshot_word(snapshot, 3) != 7 || inspector.snapshot_word(snapshot, 4) != 9 || inspector.snapshot_word(snapshot, 7) != 64 || inspector.snapshot_word(snapshot, 8) != 128 || inspector.snapshot_word(snapshot, 9) != 1280 || inspector.snapshot_word(snapshot, 10) != 640 || inspector.snapshot_word(snapshot, 13) <= 0 || inspector.snapshot_word(snapshot, 14) != 41 || inspector.snapshot_word(snapshot, 15) != 5 || inspector.snapshot_word(snapshot, 18) != 1 || inspector.snapshot_word(snapshot, 19) != 101 || inspector.snapshot_word(snapshot, 20) != 4 || inspector.snapshot_word(snapshot, 21) != 7 || inspector.snapshot_word(snapshot, 23) != 7 || inspector.snapshot_word(snapshot, 24) != 9 || inspector.snapshot_word(snapshot, 25) != 1 || inspector.snapshot_word(snapshot, 26) != 1 || inspector.snapshot_word(snapshot, 27) != 1 || inspector.snapshot_word(snapshot, 28) != 1 || inspector.snapshot_word(snapshot, 29) != 1 || inspector.snapshot_word(snapshot, 30) != 1 || !scene.text_equals(arena, source_path, "src/main.tetra"):
        return 9
    var formatted: []u8 = core.make_u8(512)
    let formatted_len: Int = inspector.format_snapshot(snapshot, arena, formatted)
    if formatted_len <= 0 || !inspector.formatted_contains(formatted, formatted_len, "node=7:9") || !inspector.formatted_contains(formatted, formatted_len, "bounds=64,128 1280x640") || !inspector.formatted_contains(formatted, formatted_len, "source=src/main.tetra:41:5") || !inspector.formatted_contains(formatted, formatted_len, "tokens=1 first=101@4") || !inspector.formatted_contains(formatted, formatted_len, "a11y=7") || !inspector.formatted_contains(formatted, formatted_len, "focus=7:9") || !inspector.formatted_contains(formatted, formatted_len, "damage=1 cache=1") || !inspector.formatted_contains(formatted, formatted_len, "frame=1/1/1/1") || !inspector.formatted_contains(formatted, formatted_len, " renderer=2 cpu_us=12000 gpu_us=3000 equivalent=1 device=0 probe=1 probe_status=1 policy=2 streak=3") || !inspector.formatted_contains(formatted, formatted_len, " gpu_phase=100/200/2400/300/3000") || !inspector.formatted_contains(formatted, formatted_len, " ops="):
        return 11
    var timeline_words: []i32 = core.make_i32(inspector.timeline_sample_words() * 2)
    var timeline: inspector.InspectorTimeline = inspector.timeline_init(timeline_words)
    if inspector.timeline_push(timeline, snapshot) != scene.error_ok() || inspector.timeline_count(timeline) != 1 || inspector.timeline_word(timeline, 0, 0) != resolved.epoch:
        return 12
    let snapshot_base: Int = snapshot.active_bank * inspector.snapshot_words()
    snapshot.words[snapshot_base + 25] = 2
    if inspector.timeline_push(timeline, snapshot) != scene.error_ok():
        return 13
    snapshot.words[snapshot_base + 25] = 3
    if inspector.timeline_push(timeline, snapshot) != scene.error_ok() || inspector.timeline_count(timeline) != 2 || inspector.timeline_word(timeline, 0, 0) != resolved.epoch || inspector.timeline_word(timeline, 0, 3) != 2 || inspector.timeline_word(timeline, 1, 0) != resolved.epoch || inspector.timeline_word(timeline, 1, 3) != 3:
        return 14
    let timeline_formatted_len: Int = inspector.format_snapshot_with_timeline(snapshot, arena, timeline, formatted)
    if timeline_formatted_len < 0:
        return 17
    if timeline_formatted_len <= formatted_len:
        return 15
    if !inspector.formatted_contains(formatted, timeline_formatted_len, "history=2 latest="):
        return 16
    snapshot.generation = 0
    if inspector.timeline_push(timeline, snapshot) != scene.error_state() || inspector.timeline_count(timeline) != 2 || inspector.timeline_word(timeline, 1, 3) != 3:
        return 18
    snapshot.generation = resolved.epoch
    let committed_generation: Int = snapshot.generation
    damage.generation = damage.generation + 1
    if inspector.capture(snapshot, arena, resolved, cache, display, events, damage, scheduler, scene.key(7, 9)) != scene.error_state() || snapshot.generation != committed_generation || inspector.snapshot_word(snapshot, 14) != 41:
        return 10
    return 42
`
	stdout, exitCode := buildAndRunSurfaceScene(t, src)
	if stdout != "" || exitCode != 42 {
		t.Fatalf("live Inspector snapshot mismatch: stdout=%q exit=%d", stdout, exitCode)
	}
}
