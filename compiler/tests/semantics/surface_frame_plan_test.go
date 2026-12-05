package compiler_test

import "testing"

func TestSurfaceFramePlanDeduplicatesDamageTilesAndRollsBackOnCapacity(t *testing.T) {
	t.Parallel()
	src := `module app.main
import lib.core.scene as scene
import lib.core.surface_frame as frame

func main() -> Int
uses alloc, mem:
    var tile_words: []i32 = core.make_i32(32)
    var plan: frame.FramePlan = frame.init(tile_words)
    if frame.begin(plan, 1, 128, 128, 64) != scene.error_ok():
        return 1
    if frame.mark_rect(plan, 0, 0, 4096, 4096, 128, 128, 64) != scene.error_ok() || frame.mark_rect(plan, 64, 64, 1024, 1024, 128, 128, 64) != scene.error_ok() || frame.commit(plan, 1, 128, 128, 64) != scene.error_ok():
        return 2
    if frame.tile_count(plan) != 1 || frame.tile_x(plan, 0) != 0 || frame.tile_y(plan, 0) != 0 || !frame.has_damage(plan):
        return 3

    // The draft bank can hold at most seven tile pairs. This rect needs nine;
    // failure must leave generation 1 and its active tile untouched.
    if frame.begin(plan, 2, 192, 192, 64) != scene.error_ok():
        return 4
    if frame.mark_rect(plan, 0, 0, 12288, 12288, 192, 192, 64) != scene.error_capacity() || frame.commit(plan, 2, 192, 192, 64) != scene.error_capacity():
        return 5
    if plan.generation != 1 || frame.tile_count(plan) != 1 || frame.tile_x(plan, 0) != 0 || frame.tile_y(plan, 0) != 0:
        return 6
    return 42
`
	stdout, exitCode := buildAndRunSurfaceScene(t, src)
	if stdout != "" || exitCode != 42 {
		t.Fatalf("FramePlan damage/rollback contract mismatch: stdout=%q exit=%d", stdout, exitCode)
	}
}

func TestSurfaceFramePlanUsesDisplayListVisualBoundsInsteadOfFullViewport(t *testing.T) {
	t.Parallel()
	src := `module app.main
import lib.core.scene as scene
import lib.core.surface_frame as frame

func main() -> Int
uses alloc, mem:
    if !frame.display_command_affected_by_diff(scene.display_op_glyph_run(), scene.diff_mask_text()) || !frame.display_command_affected_by_diff(scene.display_op_glyph_run(), scene.diff_mask_text() + scene.diff_mask_accessibility()) || frame.display_command_affected_by_diff(scene.display_op_fill_rect(), scene.diff_mask_text() + scene.diff_mask_accessibility()) || frame.display_command_affected_by_diff(scene.display_op_glyph_run(), scene.diff_mask_event()) || !frame.display_command_affected_by_diff(scene.display_op_fill_rect(), scene.diff_mask_paint()):
        return 9
    var old_words: []i32 = core.make_i32(96)
    var old_spans: []i32 = core.make_i32(16)
    var old_list: scene.DisplayList = scene.display_list_init(old_words, old_spans)
    if scene.display_list_begin(old_list, 1) != scene.error_ok() || scene.display_list_append(old_list, scene.display_op_fill_rect(), scene.ref_none(), 0, 0, 2048, 2048, 255, 0, 0, 255) != scene.error_ok() || scene.display_list_append_span(old_list, scene.key(9, 9), 0, 1, 11, 12) != scene.error_ok() || scene.display_list_commit(old_list) != scene.error_ok():
        return 1

    var new_words: []i32 = core.make_i32(96)
    var new_spans: []i32 = core.make_i32(16)
    var new_list: scene.DisplayList = scene.display_list_init(new_words, new_spans)
    if scene.display_list_begin(new_list, 2) != scene.error_ok() || scene.display_list_append(new_list, scene.display_op_fill_rect(), scene.ref_none(), 4096, 0, 2048, 2048, 255, 0, 0, 255) != scene.error_ok() || scene.display_list_append_span(new_list, scene.key(9, 9), 0, 1, 13, 14) != scene.error_ok() || scene.display_list_commit(new_list) != scene.error_ok():
        return 2

    var diff: []i32 = core.make_i32(scene.diff_entries_required(1))
    if scene.diff_append_entry(diff, scene.key(9, 9), 0, 0, scene.diff_mask_layout()) != scene.error_ok():
        return 3
    var tile_words: []i32 = core.make_i32(24)
    var plan: frame.FramePlan = frame.init(tile_words)
    if frame.build_from_display_diff(plan, 3, 128, 128, 64, old_list, new_list, diff) != scene.error_ok() || frame.commit(plan, 3, 128, 128, 64) != scene.error_ok():
        return 4
    if frame.tile_count(plan) != 2 || frame.tile_x(plan, 0) != 0 || frame.tile_y(plan, 0) != 0 || frame.tile_x(plan, 1) != 1 || frame.tile_y(plan, 1) != 0:
        return 5
    return 42
`
	stdout, exitCode := buildAndRunSurfaceScene(t, src)
	if stdout != "" || exitCode != 42 {
		t.Fatalf("FramePlan DisplayList visual-bounds damage mismatch: stdout=%q exit=%d", stdout, exitCode)
	}
}

func TestSurfaceFramePlanIncludesShadowOutsetsInOldAndNewDamage(t *testing.T) {
	t.Parallel()
	src := `module app.main
import lib.core.scene as scene
import lib.core.surface_frame as frame

func main() -> Int
uses alloc, mem:
    var old_words: []i32 = core.make_i32(128)
    var old_spans: []i32 = core.make_i32(16)
    var old_list: scene.DisplayList = scene.display_list_init(old_words, old_spans)
    if scene.display_list_begin(old_list, 1) != scene.error_ok() || scene.display_list_append_payload(old_list, scene.display_op_shadow_rrect(), scene.ref_none(), 11, 3072, 3072, 512, 512, 255, 0, 0, 1024, 0, 0, 255, 0, 0, 0) != scene.error_ok() || scene.display_list_append_span(old_list, scene.key(7, 7), 0, 1, 1, 2) != scene.error_ok() || scene.display_list_commit(old_list) != scene.error_ok():
        return 1

    var new_words: []i32 = core.make_i32(128)
    var new_spans: []i32 = core.make_i32(16)
    var new_list: scene.DisplayList = scene.display_list_init(new_words, new_spans)
    if scene.display_list_begin(new_list, 2) != scene.error_ok() || scene.display_list_append(new_list, scene.display_op_fill_rect(), scene.ref_none(), 8192, 0, 512, 512, 255, 0, 0, 255) != scene.error_ok() || scene.display_list_append_span(new_list, scene.key(7, 7), 0, 1, 3, 4) != scene.error_ok() || scene.display_list_commit(new_list) != scene.error_ok():
        return 2

    var diff: []i32 = core.make_i32(scene.diff_entries_required(1))
    if scene.diff_append_entry(diff, scene.key(7, 7), 0, 0, scene.diff_mask_paint()) != scene.error_ok():
        return 3
    var tile_words: []i32 = core.make_i32(32)
    var plan: frame.FramePlan = frame.init(tile_words)
    if frame.build_from_display_diff(plan, 3, 192, 192, 64, old_list, new_list, diff) != scene.error_ok() || frame.commit(plan, 3, 192, 192, 64) != scene.error_ok():
        return 4
    if frame.tile_count(plan) != 5 || frame.tile_x(plan, 0) != 0 || frame.tile_y(plan, 0) != 0 || frame.tile_x(plan, 1) != 1 || frame.tile_y(plan, 1) != 0 || frame.tile_x(plan, 2) != 0 || frame.tile_y(plan, 2) != 1 || frame.tile_x(plan, 3) != 1 || frame.tile_y(plan, 3) != 1 || frame.tile_x(plan, 4) != 2 || frame.tile_y(plan, 4) != 0:
        return 5
    return 42
`
	stdout, exitCode := buildAndRunSurfaceScene(t, src)
	if stdout != "" || exitCode != 42 {
		t.Fatalf("FramePlan shadow-outset damage mismatch: stdout=%q exit=%d", stdout, exitCode)
	}
}
