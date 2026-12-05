package compiler_test

import "testing"

func TestSurfaceAccessibilityPacketProjectsExactResolvedSceneSemantics(t *testing.T) {
	t.Parallel()
	src := `module app.main
import lib.core.scene as scene

func constraints(values: inout []i32, mode: Int, width_kind: Int, height_kind: Int, width: Int, height: Int) -> scene.LayoutConstraints
uses mem:
    return scene.layout_constraints(values, mode, 0, 0, width_kind, height_kind, width, height, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, scene.layout_align_start(), scene.layout_align_start(), scene.layout_justify_start(), scene.layout_wrap_none(), scene.layout_overflow_visible(), scene.layout_overflow_visible(), 0, 0, 0, 1, 1, 0, 0, 1, 1, scene.layout_dock_none(), 0, 0, 0)

func main() -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(4096)
    var bytes: []u8 = core.make_u8(512)
    var arena: scene.SceneArena = scene.arena_init_for_window(words, bytes, 99)
    if scene.begin_scene(arena) != scene.error_ok():
        return 1
    let root_label: scene.TextRef = scene.draft_text(arena, "Tetra Studio")
    let label: scene.TextRef = scene.draft_text(arena, "Зібрати")
    let description: scene.TextRef = scene.draft_text(arena, "Компілює проєкт")
    let value: scene.TextRef = scene.draft_text(arena, "Готово")
    var root_words: []i32 = core.make_i32(scene.layout_constraints_word_count())
    var child_words: []i32 = core.make_i32(scene.layout_constraints_word_count())
    let root_layout: scene.LayoutRef = scene.draft_layout_constraints(arena, constraints(root_words, scene.layout_mode_overlay(), scene.layout_size_fill(), scene.layout_size_fill(), 0, 0))
    let root_a11y: scene.AccessibilityRef = scene.draft_accessibility(arena, 1, root_label, scene.text_none(), scene.text_none(), scene.key_none(), scene.key_none(), 0, false, 0, 0)
    let root: scene.NodeRef = scene.draft_node_resolved_accessible(arena, scene.key(1, 1), scene.ref_none(), scene.text_none(), scene.paint_none(), root_layout, scene.interaction_none(), scene.state_none(), scene.motion_none(), scene.asset_none(), root_a11y)
    let child_layout: scene.LayoutRef = scene.draft_layout_constraints(arena, constraints(child_words, scene.layout_mode_absolute(), scene.layout_size_fixed(), scene.layout_size_fixed(), 160 * 64, 32 * 64))
    let child_a11y: scene.AccessibilityRef = scene.draft_accessibility(arena, 7, label, description, value, scene.key(1, 1), scene.key_none(), 13, false, 1, 1)
    let child: scene.NodeRef = scene.draft_node_resolved_accessible(arena, scene.key(2, 2), root, scene.text_none(), scene.paint_none(), child_layout, scene.interaction_none(), scene.state_none(), scene.motion_none(), scene.asset_none(), child_a11y)
    if scene.node_ref_is_none(root) || scene.node_ref_is_none(child) || scene.commit_scene(arena) != scene.error_ok():
        return 2
    let resolved: scene.ResolvedScene = scene.resolved_scene(arena)
    var entries: []i32 = core.make_i32(64)
    var key_index: []i32 = core.make_i32(16)
    var dirty: []i32 = core.make_i32(4)
    var cache: scene.LayoutCache = scene.layout_cache_init(entries, key_index, dirty)
    var intrinsic_words: []i32 = core.make_i32(1)
    let intrinsic: scene.IntrinsicMeasurements = scene.intrinsic_measurements(intrinsic_words, 0)
    if scene.layout_cache_bind(cache, arena, resolved) != scene.error_ok() || scene.layout_cache_compute(cache, arena, resolved, 640 * 64, 480 * 64, intrinsic) != scene.error_ok():
        return 3
    let required: Int = scene.accessibility_packet_required_bytes(arena, resolved, cache)
    if required <= 0:
        return 4
    var packet: []u8 = core.make_u8(required)
    if scene.write_accessibility_packet(arena, resolved, cache, packet) != required:
        return 5
    if scene.accessibility_packet_generation(packet) != resolved.epoch || scene.accessibility_packet_node_count(packet) != 2:
        return 6
    if scene.accessibility_packet_record_field(packet, 1, scene.accessibility_field_key_hi()) != 2 || scene.accessibility_packet_record_field(packet, 1, scene.accessibility_field_parent_hi()) != 1 || scene.accessibility_packet_record_field(packet, 1, scene.accessibility_field_role()) != 7 || scene.accessibility_packet_record_field(packet, 1, scene.accessibility_field_actions()) != 13:
        return 7
    if scene.accessibility_packet_record_field(packet, 1, scene.accessibility_field_width()) != 160 * 64 || scene.accessibility_packet_record_field(packet, 1, scene.accessibility_field_height()) != 32 * 64 || scene.accessibility_packet_record_field(packet, 1, scene.accessibility_field_labelled_by_hi()) != 1:
        return 8
    if !scene.accessibility_packet_text_equals(packet, 1, scene.accessibility_text_label(), "Зібрати") || !scene.accessibility_packet_text_equals(packet, 1, scene.accessibility_text_description(), "Компілює проєкт") || !scene.accessibility_packet_text_equals(packet, 1, scene.accessibility_text_value(), "Готово"):
        return 9
    var short: []u8 = core.make_u8(required - 1)
    short[0] = 77
    if scene.write_accessibility_packet(arena, resolved, cache, short) != -scene.error_capacity() || short[0] != 77:
        return 10
    return 42
`
	stdout, exitCode := buildAndRunSurfaceScene(t, src)
	if stdout != "" || exitCode != 42 {
		t.Fatalf("Surface 2 accessibility packet mismatch: stdout=%q exit=%d", stdout, exitCode)
	}
}
