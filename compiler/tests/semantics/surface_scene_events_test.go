package compiler_test

import "testing"

func TestSurfaceSceneEventsNormalizeAndCoalesceOnlyLossyPointerMotion(t *testing.T) {
	t.Parallel()
	src := `module app.main
import lib.core.scene as scene

func main() -> Int
uses alloc, mem:
    var event_words: []i32 = core.make_i32(256)
    var event_text: []u8 = core.make_u8(256)
    var route_words: []i32 = core.make_i32(128)
    var state_words: []i32 = core.make_i32(scene.event_runtime_state_len())
    var runtime: scene.EventRuntime = scene.event_runtime_init(event_words, event_text, route_words, state_words)
    if scene.event_runtime_reset(runtime) != scene.error_ok():
        return 1

    let move_one: scene.UiEvent = scene.ui_event(scene.event_kind_pointer_move(), 9, 1, 10, 20, 0, -5, 7)
    let move_two: scene.UiEvent = scene.ui_event(scene.event_kind_pointer_move(), 9, 0, 30, 40, 0, 6, 7)
    if scene.event_enqueue(runtime, move_one) != scene.error_ok() || scene.event_enqueue(runtime, move_two) != scene.error_ok():
        return 2
    if scene.event_count(runtime) != 1:
        return 3
    let normalized_move: scene.UiEvent = scene.event_at(runtime, 0)
    if normalized_move.x != 30 || normalized_move.y != 40 || normalized_move.timestamp != 6:
        return 4

    let key_down: scene.UiEvent = scene.ui_event(scene.event_kind_key_down(), 9, 65, 0, 0, 2, 7, 0)
    if scene.event_enqueue(runtime, key_down) != scene.error_ok():
        return 5
    let text_input: scene.UiEvent = scene.ui_event(scene.event_kind_text(), 9, 0, 0, 0, 0, 8, 0)
    if scene.event_enqueue_text(runtime, text_input, "ї") != scene.error_ok():
        return 6
    let composition: scene.UiEvent = scene.ui_event(scene.event_kind_composition_update(), 9, 0, 0, 0, 0, 9, 0)
    if scene.event_enqueue_text(runtime, composition, "Привіт") != scene.error_ok():
        return 7
    let close: scene.UiEvent = scene.ui_event(scene.event_kind_close(), 9, 0, 0, 0, 0, 10, 0)
    if scene.event_enqueue(runtime, close) != scene.error_ok():
        return 8
    let move_after_close: scene.UiEvent = scene.ui_event(scene.event_kind_pointer_move(), 9, 7, 50, 60, 0, 11, 0)
    if scene.event_enqueue(runtime, move_after_close) != scene.error_ok():
        return 9

    if scene.event_count(runtime) != 6:
        return 10
    let preserved_key: scene.UiEvent = scene.event_at(runtime, 1)
    let preserved_text: scene.UiEvent = scene.event_at(runtime, 2)
    let preserved_composition: scene.UiEvent = scene.event_at(runtime, 3)
    let preserved_close: scene.UiEvent = scene.event_at(runtime, 4)
    let key_preserved: Bool = preserved_key.kind == scene.event_kind_key_down()
    let text_preserved: Bool = preserved_text.kind == scene.event_kind_text()
    let composition_preserved: Bool = preserved_composition.kind == scene.event_kind_composition_update()
    let close_preserved: Bool = preserved_close.kind == scene.event_kind_close()
    if !key_preserved || !text_preserved || !composition_preserved || !close_preserved:
        return 11
    if !scene.event_text_equals(runtime, 2, "ї") || !scene.event_text_equals(runtime, 3, "Привіт"):
        return 12
    return 42
`

	stdout, exitCode := buildAndRunSurfaceScene(t, src)
	if stdout != "" || exitCode != 42 {
		t.Fatalf("event normalization/coalescing mismatch: stdout=%q exit=%d", stdout, exitCode)
	}
}

func TestSurfaceSceneEventsBuildCaptureTargetBubbleRouteAndDeferRebuild(t *testing.T) {
	t.Parallel()
	src := `module app.main
import lib.core.scene as scene

func build_scene(arena: inout scene.SceneArena) -> Int
uses mem:
    if scene.begin_scene(arena) != scene.error_ok():
        return 1
    let root_layout: scene.LayoutRef = scene.draft_layout(arena, scene.layout_props(0, 0, 0, 500, 500, 0, 0, 500, 500, 0))
    let root_input: scene.InteractionRef = scene.draft_interaction(arena, scene.interaction_props(100, 101, 102, 103, 0, 0, -1, 0, scene.event_phase_mask_capture(), 0))
    let root: scene.NodeRef = scene.draft_node_resolved(arena, scene.key(1, 1), scene.ref_none(), scene.text_none(), scene.paint_none(), root_layout, root_input, scene.state_none(), scene.motion_none(), scene.asset_none(), 0, scene.text_none(), scene.text_none(), 0, false)
    let back_layout: scene.LayoutRef = scene.draft_layout(arena, scene.layout_props(0, 20, 20, 300, 300, 0, 0, 300, 300, 0))
    let back_input: scene.InteractionRef = scene.draft_interaction(arena, scene.interaction_props(200, 201, 202, 203, 0, 0, 1, 0, scene.event_phase_mask_bubble(), 0))
    let back: scene.NodeRef = scene.draft_node_resolved(arena, scene.key(2, 2), root, scene.text_none(), scene.paint_none(), back_layout, back_input, scene.state_none(), scene.motion_none(), scene.asset_none(), 0, scene.text_none(), scene.text_none(), 0, false)
    let top_layout: scene.LayoutRef = scene.draft_layout(arena, scene.layout_props(0, 40, 40, 200, 200, 0, 0, 200, 200, 0))
    let top_input: scene.InteractionRef = scene.draft_interaction(arena, scene.interaction_props(300, 301, 302, 303, 0, 0, 2, 0, scene.event_phase_mask_target(), 0))
    let top: scene.NodeRef = scene.draft_node_resolved(arena, scene.key(3, 3), back, scene.text_none(), scene.paint_none(), top_layout, top_input, scene.state_none(), scene.motion_none(), scene.asset_none(), 0, scene.text_none(), scene.text_none(), 0, false)
    if scene.node_ref_is_none(root) || scene.node_ref_is_none(back) || scene.node_ref_is_none(top):
        return 2
    return scene.commit_scene(arena)

func main() -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(4096)
    var bytes: []u8 = core.make_u8(512)
    var arena: scene.SceneArena = scene.arena_init_for_window(words, bytes, 9)
    if build_scene(arena) != scene.error_ok():
        return 1
    let resolved: scene.ResolvedScene = scene.resolved_scene(arena)

    var event_words: []i32 = core.make_i32(256)
    var event_text: []u8 = core.make_u8(128)
    var route_words: []i32 = core.make_i32(128)
    var state_words: []i32 = core.make_i32(scene.event_runtime_state_len())
    var runtime: scene.EventRuntime = scene.event_runtime_init(event_words, event_text, route_words, state_words)
    if scene.event_runtime_reset(runtime) != scene.error_ok():
        return 2
    let pointer: scene.UiEvent = scene.ui_event(scene.event_kind_pointer_down(), 9, 4, 60, 60, 0, 1, 0)
    if scene.event_enqueue(runtime, pointer) != scene.error_ok():
        return 3
    if scene.event_prepare_next(runtime, arena, resolved) != scene.error_ok() || scene.event_route_count(runtime) != 5:
        return 4

    let capture_root: scene.EventRouteStep = scene.event_route_step_at(runtime, 0)
    let capture_back: scene.EventRouteStep = scene.event_route_step_at(runtime, 1)
    let target_top: scene.EventRouteStep = scene.event_route_step_at(runtime, 2)
    let bubble_back: scene.EventRouteStep = scene.event_route_step_at(runtime, 3)
    let bubble_root: scene.EventRouteStep = scene.event_route_step_at(runtime, 4)
    let capture_root_key: scene.Key = scene.resolved_node_key(arena, resolved, capture_root.node)
    let capture_back_key: scene.Key = scene.resolved_node_key(arena, resolved, capture_back.node)
    let target_top_key: scene.Key = scene.resolved_node_key(arena, resolved, target_top.node)
    let bubble_back_key: scene.Key = scene.resolved_node_key(arena, resolved, bubble_back.node)
    let bubble_root_key: scene.Key = scene.resolved_node_key(arena, resolved, bubble_root.node)
    if capture_root.phase != scene.event_phase_capture() || capture_root_key.hi != 1 || capture_root.action.lo != 100:
        return 5
    if capture_back.phase != scene.event_phase_capture() || capture_back_key.hi != 2 || capture_back.action.lo != 0:
        return 6
    if target_top.phase != scene.event_phase_target() || target_top_key.hi != 3 || target_top.action.lo != 300:
        return 7
    if bubble_back.phase != scene.event_phase_bubble() || bubble_back_key.hi != 2 || bubble_back.action.lo != 200:
        return 8
    if bubble_root.phase != scene.event_phase_bubble() || bubble_root_key.hi != 1 || bubble_root.action.lo != 0:
        return 9

    var app_windows: []i32 = core.make_i32(2)
    var dispatcher: []i32 = core.make_i32(32)
    var caches: []i32 = core.make_i32(1)
    var app: scene.ApplicationRuntime = scene.application_init(app_windows, dispatcher, caches)
    if scene.application_register_window(app, 9) != scene.error_ok():
        return 10
    let route_payload: Int = scene.event_route_payload(runtime, 0)
    if scene.application_dispatch(app, 9, capture_root.action, route_payload) != scene.error_ok():
        return 11
    if scene.event_mark_route_step_enqueued(runtime, 0) != scene.error_ok():
        return 18
    let queued: scene.QueuedAction = scene.application_action_at(app, 0)
    if queued.window_id != 9 || queued.action.hi != scene.event_action_namespace() || queued.action.lo != 100 || scene.event_payload_event_index(queued.payload) != 0 || scene.event_payload_route_index(queued.payload) != 0:
        return 12

    let update: scene.UpdateResult = scene.update_result(2, 4, scene.event_propagation_stop(), scene.event_default_prevent(), false, 77, 8, 9)
    if scene.event_apply_update_result(runtime, update) != scene.error_ok():
        return 13
    if scene.event_route_can_continue(runtime) || !scene.event_default_prevented(runtime):
        return 14
    if scene.event_take_deferred_rebuild_scope(runtime) != 0:
        return 15
    if scene.event_finish_route(runtime) != scene.error_ok():
        return 16
    if scene.event_take_deferred_rebuild_scope(runtime) != 2 || scene.event_take_deferred_effects(runtime) != 4:
        return 17
    return 42
`

	stdout, exitCode := buildAndRunSurfaceScene(t, src)
	if stdout != "" || exitCode != 42 {
		t.Fatalf("event route/deferred update mismatch: stdout=%q exit=%d", stdout, exitCode)
	}
}

func TestSurfaceSceneAccessibilityActionTargetsKeyAndUsesSceneOwnedAction(t *testing.T) {
	t.Parallel()
	src := `module app.main
import lib.core.scene as scene

func main() -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(2048)
    var bytes: []u8 = core.make_u8(64)
    var arena: scene.SceneArena = scene.arena_init_for_window(words, bytes, 109)
    if scene.begin_scene(arena) != scene.error_ok():
        return 1
    let root_layout: scene.LayoutRef = scene.draft_layout(arena, scene.layout_props(0, 0, 0, 500, 500, 0, 0, 500, 500, 0))
    let root: scene.NodeRef = scene.draft_node_resolved(arena, scene.key(1, 1), scene.ref_none(), scene.text_none(), scene.paint_none(), root_layout, scene.interaction_none(), scene.state_none(), scene.motion_none(), scene.asset_none(), 1, scene.text_none(), scene.text_none(), 0, false)
    let child_layout: scene.LayoutRef = scene.draft_layout(arena, scene.layout_props(0, 10, 10, 100, 40, 0, 0, 100, 40, 0))
    let child_input: scene.InteractionRef = scene.draft_interaction(arena, scene.interaction_props(30, 31, 32, 33, 0, 0, 0, 0, scene.event_phase_mask_target(), 0))
    let child: scene.NodeRef = scene.draft_node_resolved(arena, scene.key(2, 2), root, scene.text_none(), scene.paint_none(), child_layout, child_input, scene.state_none(), scene.motion_none(), scene.asset_none(), 7, scene.text_none(), scene.text_none(), 91, false)
    let other_layout: scene.LayoutRef = scene.draft_layout(arena, scene.layout_props(0, 10, 60, 100, 40, 0, 0, 100, 40, 0))
    let other_input: scene.InteractionRef = scene.draft_interaction(arena, scene.interaction_props(40, 41, 42, 43, 0, 0, 1, 0, scene.event_phase_mask_target(), 0))
    let other: scene.NodeRef = scene.draft_node_resolved(arena, scene.key(3, 3), root, scene.text_none(), scene.paint_none(), other_layout, other_input, scene.state_none(), scene.motion_none(), scene.asset_none(), 7, scene.text_none(), scene.text_none(), 92, false)
    if scene.node_ref_is_none(root) || scene.node_ref_is_none(child) || scene.node_ref_is_none(other) || scene.commit_scene(arena) != scene.error_ok():
        return 2
    let resolved: scene.ResolvedScene = scene.resolved_scene(arena)
    var event_words: []i32 = core.make_i32(64)
    var event_text: []u8 = core.make_u8(16)
    var route_words: []i32 = core.make_i32(64)
    var state_words: []i32 = core.make_i32(scene.event_runtime_state_len())
    var runtime: scene.EventRuntime = scene.event_runtime_init(event_words, event_text, route_words, state_words)
    if scene.event_runtime_reset(runtime) != scene.error_ok():
        return 3
    let activation: scene.UiEvent = scene.ui_event(scene.event_kind_accessibility_action(), 9, 999, 2, 2, 0, 10, 0)
    if scene.event_enqueue(runtime, activation) != scene.error_ok() || scene.event_prepare_next(runtime, arena, resolved) != scene.error_ok():
        return 4
    if scene.event_route_count(runtime) != 3:
        return 5
    let target: scene.EventRouteStep = scene.event_route_step_at(runtime, 1)
    let target_key: scene.Key = scene.resolved_node_key(arena, resolved, target.node)
    if target.phase != scene.event_phase_target() || target_key.hi != 2 || target_key.lo != 2 || target.action.lo != 91:
        return 6
    if scene.event_finish_route(runtime) != scene.error_ok():
        return 7
    let focus: scene.UiEvent = scene.ui_event(scene.event_kind_accessibility_focus(), 9, 0, 2, 2, 0, 11, 0)
    if scene.event_enqueue(runtime, focus) != scene.error_ok() || scene.event_prepare_next(runtime, arena, resolved) != scene.error_ok():
        return 8
    let focus_target: scene.EventRouteStep = scene.event_route_step_at(runtime, 1)
    let focus_key: scene.Key = scene.resolved_node_key(arena, resolved, focus_target.node)
    if focus_key.hi != 2 || focus_key.lo != 2 || focus_target.action.lo != 0:
        return 9
    if scene.event_apply_default(runtime, arena, resolved) != scene.error_ok():
        return 10
    let focused: scene.Key = scene.event_focused_key(runtime)
    if focused.hi != 2 || focused.lo != 2:
        return 11
    if scene.event_take_deferred_rebuild_scope(runtime) != 0 || scene.event_finish_route(runtime) != scene.error_ok() || scene.event_take_deferred_rebuild_scope(runtime) != 1:
        return 12
    let tab: scene.UiEvent = scene.ui_event(scene.event_kind_key_down(), 9, scene.event_key_tab(), 0, 0, 0, 12, 0)
    if scene.event_enqueue(runtime, tab) != scene.error_ok() || scene.event_prepare_next(runtime, arena, resolved) != scene.error_ok() || scene.event_apply_default(runtime, arena, resolved) != scene.error_ok():
        return 13
    let tab_focus: scene.Key = scene.event_focused_key(runtime)
    if tab_focus.hi != 3 || tab_focus.lo != 3:
        return 14
    if scene.event_take_deferred_rebuild_scope(runtime) != 0 || scene.event_finish_route(runtime) != scene.error_ok() || scene.event_take_deferred_rebuild_scope(runtime) != 1:
        return 15
    return 42
`
	stdout, exitCode := buildAndRunSurfaceScene(t, src)
	if stdout != "" || exitCode != 42 {
		t.Fatalf("accessibility action routing mismatch: stdout=%q exit=%d", stdout, exitCode)
	}
}

func TestSurfaceSceneEventsConstrainFocusModalScopeAndPointerCapture(t *testing.T) {
	t.Parallel()
	src := `module app.main
import lib.core.scene as scene

func build_scene(arena: inout scene.SceneArena) -> Int
uses mem:
    if scene.begin_scene(arena) != scene.error_ok():
        return 1
    let root_layout: scene.LayoutRef = scene.draft_layout(arena, scene.layout_props(0, 0, 0, 500, 500, 0, 0, 500, 500, 0))
    let root_input: scene.InteractionRef = scene.draft_interaction(arena, scene.interaction_props(100, 101, 102, 103, 0, 0, -1, 0, scene.event_phase_mask_target(), 0))
    let root: scene.NodeRef = scene.draft_node_resolved(arena, scene.key(1, 1), scene.ref_none(), scene.text_none(), scene.paint_none(), root_layout, root_input, scene.state_none(), scene.motion_none(), scene.asset_none(), 0, scene.text_none(), scene.text_none(), 0, false)
    let back_layout: scene.LayoutRef = scene.draft_layout(arena, scene.layout_props(0, 20, 20, 300, 300, 0, 0, 300, 300, 0))
    let back_input: scene.InteractionRef = scene.draft_interaction(arena, scene.interaction_props(200, 201, 202, 203, 0, 0, 1, 0, scene.event_phase_mask_target(), 0))
    let back: scene.NodeRef = scene.draft_node_resolved(arena, scene.key(2, 2), root, scene.text_none(), scene.paint_none(), back_layout, back_input, scene.state_none(), scene.motion_none(), scene.asset_none(), 0, scene.text_none(), scene.text_none(), 0, false)
    let top_layout: scene.LayoutRef = scene.draft_layout(arena, scene.layout_props(0, 40, 40, 200, 200, 0, 0, 200, 200, 0))
    let top_input: scene.InteractionRef = scene.draft_interaction(arena, scene.interaction_props(300, 301, 302, 303, 0, 0, 2, 0, scene.event_phase_mask_target(), 0))
    let top: scene.NodeRef = scene.draft_node_resolved(arena, scene.key(3, 3), back, scene.text_none(), scene.paint_none(), top_layout, top_input, scene.state_none(), scene.motion_none(), scene.asset_none(), 0, scene.text_none(), scene.text_none(), 0, false)
    let outside_layout: scene.LayoutRef = scene.draft_layout(arena, scene.layout_props(0, 350, 20, 100, 100, 0, 0, 100, 100, 0))
    let outside_input: scene.InteractionRef = scene.draft_interaction(arena, scene.interaction_props(400, 401, 402, 403, 0, 0, 3, 0, scene.event_phase_mask_target(), 0))
    let outside: scene.NodeRef = scene.draft_node_resolved(arena, scene.key(4, 4), root, scene.text_none(), scene.paint_none(), outside_layout, outside_input, scene.state_none(), scene.motion_none(), scene.asset_none(), 0, scene.text_none(), scene.text_none(), 0, false)
    if scene.node_ref_is_none(top) || scene.node_ref_is_none(outside):
        return 2
    return scene.commit_scene(arena)

func main() -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(4096)
    var bytes: []u8 = core.make_u8(512)
    var arena: scene.SceneArena = scene.arena_init_for_window(words, bytes, 9)
    if build_scene(arena) != scene.error_ok():
        return 1
    let resolved: scene.ResolvedScene = scene.resolved_scene(arena)
    var event_words: []i32 = core.make_i32(256)
    var event_text: []u8 = core.make_u8(128)
    var route_words: []i32 = core.make_i32(128)
    var state_words: []i32 = core.make_i32(scene.event_runtime_state_len())
    var runtime: scene.EventRuntime = scene.event_runtime_init(event_words, event_text, route_words, state_words)
    if scene.event_runtime_reset(runtime) != scene.error_ok():
        return 2

    if scene.event_set_focus_scope(runtime, arena, resolved, scene.key(2, 2)) != scene.error_ok():
        return 3
    if scene.event_request_focus(runtime, arena, resolved, scene.key(3, 3)) != scene.error_ok():
        return 4
    if scene.event_request_focus(runtime, arena, resolved, scene.key(1, 1)) != scene.error_invalid():
        return 5
    let focused: scene.Key = scene.event_focused_key(runtime)
    if focused.hi != 3 || focused.lo != 3:
        return 6
    if scene.event_move_focus(runtime, arena, resolved, 1) != scene.error_ok():
        return 23
    let wrapped_focus: scene.Key = scene.event_focused_key(runtime)
    if wrapped_focus.hi != 2 || wrapped_focus.lo != 2:
        return 24
    if scene.event_move_focus(runtime, arena, resolved, -1) != scene.error_ok():
        return 25
    let reverse_focus: scene.Key = scene.event_focused_key(runtime)
    if reverse_focus.hi != 3 || reverse_focus.lo != 3:
        return 26
    if scene.event_set_modal_scope(runtime, arena, resolved, scene.key(2, 2)) != scene.error_ok():
        return 7
    if scene.event_capture_pointer(runtime, arena, resolved, 17, scene.key(2, 2)) != scene.error_ok():
        return 8

    let pointer: scene.UiEvent = scene.ui_event(scene.event_kind_pointer_down(), 9, 0, 60, 60, 0, 1, 17)
    if scene.event_enqueue(runtime, pointer) != scene.error_ok() || scene.event_prepare_next(runtime, arena, resolved) != scene.error_ok():
        return 9
    let captured_target: scene.NodeRef = scene.event_route_target(runtime)
    let captured_key: scene.Key = scene.resolved_node_key(arena, resolved, captured_target)
    if captured_key.hi != 2 || scene.event_route_count(runtime) != 3:
        return 10
    if scene.event_finish_route(runtime) != scene.error_ok() || scene.event_release_pointer(runtime, 17) != scene.error_ok():
        return 11

    let key_down: scene.UiEvent = scene.ui_event(scene.event_kind_key_down(), 9, 65, 0, 0, 0, 2, 0)
    if scene.event_enqueue(runtime, key_down) != scene.error_ok() || scene.event_prepare_next(runtime, arena, resolved) != scene.error_ok():
        return 12
    let focused_target: scene.NodeRef = scene.event_route_target(runtime)
    let focused_target_key: scene.Key = scene.resolved_node_key(arena, resolved, focused_target)
    if focused_target_key.hi != 3 || scene.event_route_count(runtime) != 5:
        return 13
    if scene.event_finish_route(runtime) != scene.error_ok():
        return 14

    if scene.event_set_modal_scope(runtime, arena, resolved, scene.key(3, 3)) != scene.error_ok():
        return 15
    let outside_pointer: scene.UiEvent = scene.ui_event(scene.event_kind_pointer_down(), 9, 5, 25, 25, 0, 3, 0)
    if scene.event_enqueue(runtime, outside_pointer) != scene.error_ok() || scene.event_prepare_next(runtime, arena, resolved) != scene.error_ok():
        return 16
    if scene.event_route_count(runtime) != 0:
        return 17
    if scene.event_finish_batch(runtime) != scene.error_state():
        return 20
    if scene.event_finish_route(runtime) != scene.error_ok():
        return 18

    let close: scene.UiEvent = scene.ui_event(scene.event_kind_close(), 9, 0, 0, 0, 0, 4, 0)
    let system_action: scene.ActionId = scene.event_system_action(close)
    if system_action.hi != scene.event_system_action_namespace() || system_action.lo != scene.event_kind_close():
        return 19
    if scene.event_finish_batch(runtime) != scene.error_ok() || scene.event_count(runtime) != 0 || scene.event_text_count(runtime) != 0:
        return 21
    if scene.event_enqueue(runtime, close) != scene.error_ok() || scene.event_prepare_next(runtime, arena, resolved) != scene.error_ok():
        return 23
    let close_target: scene.NodeRef = scene.event_route_target(runtime)
    let close_target_key: scene.Key = scene.resolved_node_key(arena, resolved, close_target)
    var close_route_found: Bool = false
    var close_route_index: Int = 0
    while close_route_index < scene.event_route_count(runtime):
        let close_step: scene.EventRouteStep = scene.event_route_step_at(runtime, close_route_index)
        if close_step.phase == scene.event_phase_target() && close_step.action.hi == scene.event_system_action_namespace() && close_step.action.lo == scene.event_kind_close():
            close_route_found = true
        let close_marked: Int = scene.event_mark_route_step_enqueued(runtime, close_route_index)
        close_route_index = close_route_index + 1
    if close_target_key.hi != 1 || !close_route_found || scene.event_finish_route(runtime) != scene.error_ok() || scene.event_finish_batch(runtime) != scene.error_ok():
        return 24
    let reused_text: scene.UiEvent = scene.ui_event(scene.event_kind_text(), 9, 0, 0, 0, 0, 5, 0)
    if scene.event_enqueue_text(runtime, reused_text, "ї") != scene.error_ok() || scene.event_count(runtime) != 1 || !scene.event_text_equals(runtime, 0, "ї"):
        return 22
    return 42
`

	stdout, exitCode := buildAndRunSurfaceScene(t, src)
	if stdout != "" || exitCode != 42 {
		t.Fatalf("event focus/modal/capture mismatch: stdout=%q exit=%d", stdout, exitCode)
	}
}
