package compiler_test

import "testing"

func TestSurfaceSceneTextStyleChangeInvalidatesCanonicalText(t *testing.T) {
	t.Parallel()
	src := `module app.main
import lib.core.scene as scene

func build(arena: inout scene.SceneArena, size: Int) -> Int
uses mem:
    if scene.begin_scene(arena) != scene.error_ok():
        return 1
    let text: scene.TextRef = scene.draft_text(arena, "Привіт")
    let language: scene.TextRef = scene.draft_text(arena, "uk-UA")
    let style: scene.TextStyleRef = scene.draft_text_style(arena, scene.text_style_props(1, size, 400, 100, 0, 287454207, 0, size + 256, 0, language, 0, 0))
    let a11y: scene.AccessibilityRef = scene.draft_accessibility(arena, 29, text, scene.text_none(), scene.text_none(), scene.key_none(), scene.key_none(), 0, false, -1, 0)
    let root: scene.NodeRef = scene.draft_node_styled_accessible(arena, scene.key(1, 1), scene.ref_none(), text, scene.paint_none(), scene.layout_none(), scene.interaction_none(), scene.state_none(), scene.motion_none(), scene.asset_none(), style, a11y)
    if scene.node_ref_is_none(root):
        return 2
    return scene.commit_scene(arena)

func main() -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(2048)
    var bytes: []u8 = core.make_u8(256)
    var arena: scene.SceneArena = scene.arena_init_for_window(words, bytes, 115)
    if build(arena, 14 * 64) != scene.error_ok():
        return 1
    let old_scene: scene.ResolvedScene = scene.resolved_scene(arena)
    if build(arena, 28 * 64) != scene.error_ok():
        return 2
    let new_scene: scene.ResolvedScene = scene.resolved_scene(arena)
    var counts: []i32 = core.make_i32(scene.diff_count_len())
    if scene.diff_scenes(arena, old_scene, new_scene, counts) != scene.error_ok():
        return 3
    if counts[scene.diff_text()] != 1 || counts[scene.diff_unchanged()] != 0:
        return 4
    return 42
`
	stdout, exitCode := buildAndRunSurfaceScene(t, src)
	if stdout != "" || exitCode != 42 {
		t.Fatalf("text style diff mismatch: stdout=%q exit=%d", stdout, exitCode)
	}
}

func TestSurfaceSceneKeyedDiffClassifiesExactInvalidations(t *testing.T) {
	t.Parallel()
	src := `module app.main
import lib.core.scene as scene

func build_old(arena: inout scene.SceneArena) -> Int
uses mem:
    if scene.begin_scene(arena) != scene.error_ok():
        return 1
    let root: scene.NodeRef = scene.draft_node(arena, scene.key(1, 1), scene.ref_none(), scene.text_none(), scene.paint_none(), 0, scene.text_none(), scene.text_none(), 0, false)
    let old_paint: scene.PaintRef = scene.draft_paint(arena, scene.paint_layer(1, 10, 20, 30, 255, 6, 0, 0, 0, 0))
    let a: scene.NodeRef = scene.draft_node(arena, scene.key(2, 2), root, scene.text_none(), old_paint, 0, scene.text_none(), scene.text_none(), 0, false)
    let b: scene.NodeRef = scene.draft_node(arena, scene.key(3, 3), root, scene.text_none(), scene.paint_none(), 0, scene.text_none(), scene.text_none(), 0, false)
    let d: scene.NodeRef = scene.draft_node(arena, scene.key(4, 4), root, scene.text_none(), scene.paint_none(), 0, scene.text_none(), scene.text_none(), 0, false)
    if scene.node_ref_is_none(a) || scene.node_ref_is_none(b) || scene.node_ref_is_none(d):
        return 2
    return scene.commit_scene(arena)

func build_new(arena: inout scene.SceneArena) -> Int
uses mem:
    if scene.begin_scene(arena) != scene.error_ok():
        return 1
    let root: scene.NodeRef = scene.draft_node(arena, scene.key(1, 1), scene.ref_none(), scene.text_none(), scene.paint_none(), 0, scene.text_none(), scene.text_none(), 0, false)
    let b: scene.NodeRef = scene.draft_node(arena, scene.key(3, 3), root, scene.text_none(), scene.paint_none(), 0, scene.text_none(), scene.text_none(), 0, false)
    let new_paint: scene.PaintRef = scene.draft_paint(arena, scene.paint_layer(1, 11, 20, 30, 255, 6, 0, 0, 0, 0))
    let a: scene.NodeRef = scene.draft_node(arena, scene.key(2, 2), b, scene.text_none(), new_paint, 0, scene.text_none(), scene.text_none(), 0, false)
    let c: scene.NodeRef = scene.draft_node(arena, scene.key(5, 5), root, scene.text_none(), scene.paint_none(), 0, scene.text_none(), scene.text_none(), 0, false)
    if scene.node_ref_is_none(a) || scene.node_ref_is_none(b) || scene.node_ref_is_none(c):
        return 2
    return scene.commit_scene(arena)

func main() -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(2048)
    var bytes: []u8 = core.make_u8(512)
    var arena: scene.SceneArena = scene.arena_init_for_window(words, bytes, 70)
    if build_old(arena) != scene.error_ok():
        return 1
    let old_scene: scene.ResolvedScene = scene.resolved_scene(arena)
    if build_new(arena) != scene.error_ok():
        return 2
    let new_scene: scene.ResolvedScene = scene.resolved_scene(arena)
    var counts: []i32 = core.make_i32(scene.diff_count_len())
    if scene.diff_scenes(arena, old_scene, new_scene, counts) != scene.error_ok():
        return 3
    if counts[scene.diff_unchanged()] != 1 || counts[scene.diff_added()] != 1 || counts[scene.diff_removed()] != 1:
        return 4
    if counts[scene.diff_paint()] != 1 || counts[scene.diff_reorder()] != 2 || counts[scene.diff_reparent()] != 1:
        return 5
    if counts[scene.diff_text()] != 0 || counts[scene.diff_layout()] != 0 || counts[scene.diff_event()] != 0 || counts[scene.diff_accessibility()] != 0 || counts[scene.diff_state()] != 0 || counts[scene.diff_motion()] != 0:
        return 6
    return 42
`

	stdout, exitCode := buildAndRunSurfaceScene(t, src)
	if stdout != "" || exitCode != 42 {
		t.Fatalf("keyed diff mismatch: stdout=%q exit=%d", stdout, exitCode)
	}
}

func TestSurfaceSceneIndexedDiffEmitsAllocationFreePatchEntries(t *testing.T) {
	t.Parallel()
	src := `module app.main
import lib.core.scene as scene

func build_old(arena: inout scene.SceneArena) -> Int
uses mem:
    if scene.begin_scene(arena) != scene.error_ok():
        return 1
    let root: scene.NodeRef = scene.draft_node(arena, scene.key(1, 1), scene.ref_none(), scene.text_none(), scene.paint_none(), 0, scene.text_none(), scene.text_none(), 0, false)
    let old_paint: scene.PaintRef = scene.draft_paint(arena, scene.paint_layer(1, 10, 20, 30, 255, 6, 0, 0, 0, 0))
    let old_layout: scene.LayoutRef = scene.draft_layout(arena, scene.layout_props(1, 0, 0, 100, 40, 0, 0, 100, 40, 0))
    let old_input: scene.InteractionRef = scene.draft_interaction(arena, scene.interaction_props(10, 0, 0, 0, 1, 0, 0, 0, 0, 0))
    let child: scene.NodeRef = scene.draft_node_resolved(arena, scene.key(2, 2), root, scene.text_none(), old_paint, old_layout, old_input, scene.state_none(), scene.motion_none(), scene.asset_none(), 0, scene.text_none(), scene.text_none(), 0, false)
    let removed: scene.NodeRef = scene.draft_node(arena, scene.key(3, 3), root, scene.text_none(), scene.paint_none(), 0, scene.text_none(), scene.text_none(), 0, false)
    if scene.node_ref_is_none(child) || scene.node_ref_is_none(removed):
        return 2
    return scene.commit_scene(arena)

func build_new(arena: inout scene.SceneArena) -> Int
uses mem:
    if scene.begin_scene(arena) != scene.error_ok():
        return 1
    let root: scene.NodeRef = scene.draft_node(arena, scene.key(1, 1), scene.ref_none(), scene.text_none(), scene.paint_none(), 0, scene.text_none(), scene.text_none(), 0, false)
    let new_paint: scene.PaintRef = scene.draft_paint(arena, scene.paint_layer(1, 11, 20, 30, 255, 6, 0, 0, 0, 0))
    let new_layout: scene.LayoutRef = scene.draft_layout(arena, scene.layout_props(1, 0, 0, 120, 40, 0, 0, 120, 40, 0))
    let new_input: scene.InteractionRef = scene.draft_interaction(arena, scene.interaction_props(11, 0, 0, 0, 1, 0, 0, 0, 0, 0))
    let child: scene.NodeRef = scene.draft_node_resolved(arena, scene.key(2, 2), root, scene.text_none(), new_paint, new_layout, new_input, scene.state_none(), scene.motion_none(), scene.asset_none(), 0, scene.text_none(), scene.text_none(), 0, false)
    let added: scene.NodeRef = scene.draft_node(arena, scene.key(4, 4), root, scene.text_none(), scene.paint_none(), 0, scene.text_none(), scene.text_none(), 0, false)
    if scene.node_ref_is_none(child) || scene.node_ref_is_none(added):
        return 2
    return scene.commit_scene(arena)

func main() -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(4096)
    var bytes: []u8 = core.make_u8(512)
    var arena: scene.SceneArena = scene.arena_init_for_window(words, bytes, 71)
    if build_old(arena) != scene.error_ok():
        return 1
    let old_scene: scene.ResolvedScene = scene.resolved_scene(arena)
    if build_new(arena) != scene.error_ok():
        return 2
    let new_scene: scene.ResolvedScene = scene.resolved_scene(arena)
    let maximum_entries: Int = scene.resolved_node_count(arena, old_scene) + scene.resolved_node_count(arena, new_scene)
    var index: []i32 = core.make_i32(scene.diff_index_required(scene.resolved_node_count(arena, new_scene)))
    var entries: []i32 = core.make_i32(scene.diff_entries_required(maximum_entries))
    var counts: []i32 = core.make_i32(scene.diff_count_len())
    if scene.diff_scenes_indexed(arena, old_scene, new_scene, index, entries, counts) != scene.error_ok():
        return 3
    if scene.diff_entry_count(entries) != 3:
        return 4
    let changed_mask: Int = scene.diff_entry_mask_at(entries, 0)
    if scene.diff_entry_key_hi_at(entries, 0) != 2 || scene.diff_entry_key_lo_at(entries, 0) != 2:
        return 5
    if changed_mask != scene.diff_mask_paint() + scene.diff_mask_layout() + scene.diff_mask_event():
        return 6
    if scene.diff_entry_mask_at(entries, 1) != scene.diff_mask_removed() || scene.diff_entry_mask_at(entries, 2) != scene.diff_mask_added():
        return 7
    if counts[scene.diff_unchanged()] != 1 || counts[scene.diff_paint()] != 1 || counts[scene.diff_layout()] != 1 || counts[scene.diff_event()] != 1 || counts[scene.diff_removed()] != 1 || counts[scene.diff_added()] != 1:
        return 8

    var too_small_index: []i32 = core.make_i32(1)
    var untouched_entries: []i32 = core.make_i32(scene.diff_entries_required(maximum_entries))
    var untouched_counts: []i32 = core.make_i32(scene.diff_count_len())
    untouched_entries[0] = 77
    untouched_counts[0] = 88
    if scene.diff_scenes_indexed(arena, old_scene, new_scene, too_small_index, untouched_entries, untouched_counts) != scene.error_capacity():
        return 9
    if untouched_entries[0] != 77 || untouched_counts[0] != 88:
        return 10
    return 42
`

	stdout, exitCode := buildAndRunSurfaceScene(t, src)
	if stdout != "" || exitCode != 42 {
		t.Fatalf("indexed diff patch mismatch: stdout=%q exit=%d", stdout, exitCode)
	}
}
