package compiler_test

import "testing"

func TestSurfaceAccessibilityPayloadComesOnlyFromResolvedSceneAndLayout(t *testing.T) {
	t.Parallel()
	src := `module app.main
import lib.core.scene as scene

func fixed(values: inout []i32, width: Int, height: Int) -> scene.LayoutConstraints
uses mem:
    return scene.layout_constraints(values, scene.layout_mode_column(), 0, 0, scene.layout_size_fixed(), scene.layout_size_fixed(), width, height,
        0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
        scene.layout_align_start(), scene.layout_align_start(), scene.layout_justify_start(), scene.layout_wrap_none(),
        scene.layout_overflow_clip(), scene.layout_overflow_clip(), 0, 0, 0, 1, 1, 0, 0, 1, 1, scene.layout_dock_none(), 0, 0, 0)

func main() -> Int
uses alloc, mem:
    var arena_words: []i32 = core.make_i32(4096)
    var arena_bytes: []u8 = core.make_u8(256)
    var root_words: []i32 = core.make_i32(scene.layout_constraints_word_count())
    var button_words: []i32 = core.make_i32(scene.layout_constraints_word_count())
    var arena: scene.SceneArena = scene.arena_init_for_window(arena_words, arena_bytes, 107)
    if scene.begin_scene(arena) != scene.error_ok():
        return 1
    let root_name: scene.TextRef = scene.draft_text(arena, "Tetra Studio")
    let button_name: scene.TextRef = scene.draft_text(arena, "Зібрати")
    let button_description: scene.TextRef = scene.draft_text(arena, "Запустити збірку")
    let button_value: scene.TextRef = scene.draft_text(arena, "Готово")
    let root_layout: scene.LayoutRef = scene.draft_layout_constraints(arena, fixed(root_words, 640, 480))
    let root_a11y: scene.AccessibilityRef = scene.draft_accessibility(arena, 1, root_name, scene.text_none(), scene.text_none(), scene.key_none(), scene.key_none(), 0, false, 0, 0)
    let root: scene.NodeRef = scene.draft_node_resolved_accessible(arena, scene.key(1, 1), scene.ref_none(), root_name, scene.paint_none(), root_layout, scene.interaction_none(), scene.state_none(), scene.motion_none(), scene.asset_none(), root_a11y)
    let button_layout: scene.LayoutRef = scene.draft_layout_constraints(arena, fixed(button_words, 120, 32))
    let button_state: scene.StateRef = scene.draft_state(arena, scene.state_props(0, 0, 0, 0, 0, 1, 0, 0))
    let button_a11y: scene.AccessibilityRef = scene.draft_accessibility(arena, 7, button_name, button_description, button_value, scene.key(1, 1), scene.key(1, 1), 91, false, 2, 3)
    let button: scene.NodeRef = scene.draft_node_resolved_accessible(arena, scene.key(2, 2), root, button_name, scene.paint_none(), button_layout, scene.interaction_none(), button_state, scene.motion_none(), scene.asset_none(), button_a11y)
    if scene.node_ref_is_none(root) || scene.node_ref_is_none(button) || scene.commit_scene(arena) != scene.error_ok():
        return 2
    let resolved: scene.ResolvedScene = scene.resolved_scene(arena)
    var entries: []i32 = core.make_i32(80)
    var keys: []i32 = core.make_i32(16)
    var dirty: []i32 = core.make_i32(8)
    var measures: []i32 = core.make_i32(1)
    var cache: scene.LayoutCache = scene.layout_cache_init(entries, keys, dirty)
    if scene.layout_cache_bind(cache, arena, resolved) != scene.error_ok() || scene.layout_cache_compute(cache, arena, resolved, 640, 480, scene.intrinsic_measurements(measures, 0)) != scene.error_ok():
        return 3
    let required: Int = scene.accessibility_payload_required_bytes(arena, resolved)
    if required <= scene.accessibility_payload_header_bytes():
        return 4
    var short: []u8 = core.make_u8(required - 1)
    short[0] = 77
    if scene.serialize_accessibility_payload(arena, resolved, cache, short) != -scene.error_capacity() || short[0] != 77:
        return 5
    var payload: []u8 = core.make_u8(required)
    if scene.serialize_accessibility_payload(arena, resolved, cache, payload) != required:
        return 6
    if scene.accessibility_payload_validate(payload) != scene.error_ok() || scene.accessibility_payload_node_count(payload) != 2:
        return 7
    if scene.accessibility_payload_role(payload, 1) != 7 || scene.accessibility_payload_action(payload, 1) != 91:
        return 8
    if scene.accessibility_payload_flags(payload, 1) != scene.accessibility_flag_disabled():
        return 9
    var focused_payload: []u8 = core.make_u8(required)
    if scene.serialize_accessibility_payload_with_focus(arena, resolved, cache, scene.key(2, 2), focused_payload) != required || scene.accessibility_payload_flags(focused_payload, 1) != scene.accessibility_flag_disabled() + scene.accessibility_flag_focused():
        return 14
    let bounds: scene.LayoutBox = scene.accessibility_payload_bounds(payload, 1)
    if bounds.x != 0 || bounds.y != 0 || bounds.width != 120 || bounds.height != 32:
        return 10
    if !scene.accessibility_payload_name_equals(payload, 1, "Зібрати") || !scene.accessibility_payload_description_equals(payload, 1, "Запустити збірку") || !scene.accessibility_payload_value_equals(payload, 1, "Готово"):
        return 11
    if scene.accessibility_payload_relationship_hi(payload, 1, 0) != 1 || scene.accessibility_payload_relationship_lo(payload, 1, 0) != 1 || scene.accessibility_payload_focus_order(payload, 1) != 2 || scene.accessibility_payload_reading_order(payload, 1) != 3:
        return 12
    payload[0] = 0
    if scene.accessibility_payload_validate(payload) == scene.error_ok():
        return 13
    return 42
`
	stdout, exitCode := buildAndRunSurfaceScene(t, src)
	if stdout != "" || exitCode != 42 {
		t.Fatalf("Surface 2 canonical accessibility payload mismatch: stdout=%q exit=%d", stdout, exitCode)
	}
}
