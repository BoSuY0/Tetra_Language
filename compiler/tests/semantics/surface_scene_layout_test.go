package compiler_test

import "testing"

var fixtureSceneCanonicalLayoutConstraintsRoundTripAndRejectInvalid = sceneLayoutFixtures.register(
	`module app.main
import lib.core.scene as scene

func constraints(values: inout []i32, mode: Int) -> scene.LayoutConstraints
uses mem:
    return scene.layout_constraints(
        values,
        mode,
        -64, 128,
        scene.layout_size_fill(), scene.layout_size_intrinsic(),
        2048, 1024,
        320, 192, 4096, 2048,
        96, 32,
        64, 128, 192, 256,
        -32, 16, 48, -64,
        2, 1, 640,
        scene.layout_align_stretch(), scene.layout_align_center(), scene.layout_justify_space_between(),
        scene.layout_wrap_enabled(), scene.layout_overflow_clip(), scene.layout_overflow_scroll(),
        16, 9,
        7,
        4, 3, 1, 2, 2, 1,
        scene.layout_dock_right(),
        80, 160,
        5
    )

func main() -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(1024)
    var bytes: []u8 = core.make_u8(128)
    var constraint_words: []i32 = core.make_i32(scene.layout_constraints_word_count())
    var arena: scene.SceneArena = scene.arena_init_for_window(words, bytes, 63)
    if scene.begin_scene(arena) != scene.error_ok():
        return 1
    let layout: scene.LayoutRef = scene.draft_layout_constraints(arena, constraints(constraint_words, scene.layout_mode_grid()))
    let root: scene.NodeRef = scene.draft_node_resolved(arena, scene.key(1, 1), scene.ref_none(), scene.text_none(), scene.paint_none(), layout, scene.interaction_none(), scene.state_none(), scene.motion_none(), scene.asset_none(), 0, scene.text_none(), scene.text_none(), 0, false)
    if scene.node_ref_is_none(root) || scene.commit_scene(arena) != scene.error_ok():
        return 2
    if scene.copy_layout_constraints(arena, scene.node_layout(arena, root), constraint_words) != scene.layout_constraints_word_count():
        return 3
    let exact: Bool = constraint_words[0] == scene.layout_mode_grid() && constraint_words[1] == -64 && constraint_words[2] == 128 &&
        constraint_words[3] == scene.layout_size_fill() && constraint_words[4] == scene.layout_size_intrinsic() &&
        constraint_words[5] == 2048 && constraint_words[6] == 1024 && constraint_words[7] == 320 && constraint_words[8] == 192 &&
        constraint_words[9] == 4096 && constraint_words[10] == 2048 && constraint_words[11] == 96 && constraint_words[12] == 32 &&
        constraint_words[13] == 64 && constraint_words[14] == 128 && constraint_words[15] == 192 && constraint_words[16] == 256 &&
        constraint_words[17] == -32 && constraint_words[18] == 16 && constraint_words[19] == 48 && constraint_words[20] == -64 &&
        constraint_words[21] == 2 && constraint_words[22] == 1 && constraint_words[23] == 640 &&
        constraint_words[24] == scene.layout_align_stretch() && constraint_words[25] == scene.layout_align_center() &&
        constraint_words[26] == scene.layout_justify_space_between() && constraint_words[27] == scene.layout_wrap_enabled() &&
        constraint_words[28] == scene.layout_overflow_clip() && constraint_words[29] == scene.layout_overflow_scroll() &&
        constraint_words[30] == 16 && constraint_words[31] == 9 && constraint_words[32] == 7 &&
        constraint_words[33] == 4 && constraint_words[34] == 3 && constraint_words[35] == 1 && constraint_words[36] == 2 &&
        constraint_words[37] == 2 && constraint_words[38] == 1 && constraint_words[39] == scene.layout_dock_right() &&
        constraint_words[40] == 80 && constraint_words[41] == 160 && constraint_words[42] == 5
    if !exact:
        return 3

    if scene.begin_scene(arena) != scene.error_ok():
        return 4
    let invalid: scene.LayoutRef = scene.draft_layout_constraints(arena, constraints(constraint_words, 99))
    if !scene.layout_ref_is_none(invalid) || scene.commit_scene(arena) != scene.error_invalid():
        return 5
    let overflow: scene.Fixed26_6 = scene.fixed_26_6_from_pixels(33554432)
    let valid_negative: scene.Fixed26_6 = scene.fixed_26_6_from_pixels(-33554432)
    if overflow.error != scene.error_invalid() || valid_negative.error != scene.error_ok() || valid_negative.value != -2147483648:
        return 6
    return 42
`)

func TestSurfaceSceneCanonicalLayoutConstraintsRoundTripAndRejectInvalid(t *testing.T) {
	t.Parallel()
	stdout, exitCode := fixtureSceneCanonicalLayoutConstraintsRoundTripAndRejectInvalid.run(t)
	if stdout != "" || exitCode != 42 {
		t.Fatalf("canonical layout constraints contract mismatch: stdout=%q exit=%d", stdout, exitCode)
	}
}

var fixtureSceneAllocationFreeIncrementalLayoutAndReverseZHitTest = sceneLayoutFixtures.register(
	`module app.main
import lib.core.scene as scene

func box(values: inout []i32, mode: Int, x: Int, y: Int, width_kind: Int, height_kind: Int, width: Int, height: Int, z: Int) -> scene.LayoutConstraints
uses mem:
    return scene.layout_constraints(values, mode, x, y, width_kind, height_kind, width, height, 0, 0, 0, 0, 64, 64, 64, 64, 64, 64, 0, 0, 0, 0, 0, 0, 0, scene.layout_align_start(), scene.layout_align_start(), scene.layout_justify_start(), scene.layout_wrap_none(), scene.layout_overflow_clip(), scene.layout_overflow_clip(), 0, 0, z, 1, 1, 0, 0, 1, 1, scene.layout_dock_none(), 0, 0, 0)

func main() -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(2048)
    var bytes: []u8 = core.make_u8(128)
    var arena: scene.SceneArena = scene.arena_init_for_window(words, bytes, 64)
    var root_words: []i32 = core.make_i32(scene.layout_constraints_word_count())
    var back_words: []i32 = core.make_i32(scene.layout_constraints_word_count())
    var top_words: []i32 = core.make_i32(scene.layout_constraints_word_count())
    if scene.begin_scene(arena) != scene.error_ok():
        return 1
    let root_layout: scene.LayoutRef = scene.draft_layout_constraints(arena, box(root_words, scene.layout_mode_overlay(), 0, 0, scene.layout_size_fill(), scene.layout_size_fill(), 0, 0, 0))
    let root: scene.NodeRef = scene.draft_node_resolved(arena, scene.key(1, 1), scene.ref_none(), scene.text_none(), scene.paint_none(), root_layout, scene.interaction_none(), scene.state_none(), scene.motion_none(), scene.asset_none(), 0, scene.text_none(), scene.text_none(), 0, false)
    let back_layout: scene.LayoutRef = scene.draft_layout_constraints(arena, box(back_words, scene.layout_mode_absolute(), 64, 128, scene.layout_size_fixed(), scene.layout_size_fixed(), 640, 320, 1))
    let back: scene.NodeRef = scene.draft_node_resolved(arena, scene.key(2, 2), root, scene.text_none(), scene.paint_none(), back_layout, scene.interaction_none(), scene.state_none(), scene.motion_none(), scene.asset_none(), 0, scene.text_none(), scene.text_none(), 0, false)
    let top_layout: scene.LayoutRef = scene.draft_layout_constraints(arena, box(top_words, scene.layout_mode_absolute(), 64, 128, scene.layout_size_intrinsic(), scene.layout_size_intrinsic(), 0, 0, 7))
    let top: scene.NodeRef = scene.draft_node_resolved(arena, scene.key(3, 3), root, scene.text_none(), scene.paint_none(), top_layout, scene.interaction_none(), scene.state_none(), scene.motion_none(), scene.asset_none(), 0, scene.text_none(), scene.text_none(), 0, false)
    if scene.node_ref_is_none(back) || scene.node_ref_is_none(top) || scene.commit_scene(arena) != scene.error_ok():
        return 2

    let resolved: scene.ResolvedScene = scene.resolved_scene(arena)
    var entries: []i32 = core.make_i32(80)
    var key_index: []i32 = core.make_i32(16)
    var dirty: []i32 = core.make_i32(8)
    var cache: scene.LayoutCache = scene.layout_cache_init(entries, key_index, dirty)
    if scene.layout_cache_bind(cache, arena, resolved) != scene.error_ok():
        return 3

    var measures: []i32 = core.make_i32(4)
    measures[0] = 3
    measures[1] = 3
    measures[2] = 800
    measures[3] = 400
    let intrinsic: scene.IntrinsicMeasurements = scene.intrinsic_measurements(measures, 1)
    if scene.layout_cache_compute(cache, arena, resolved, 1280, 960, intrinsic) != scene.error_ok():
        return 4
    let root_box: scene.LayoutBox = scene.layout_box_for_key(cache, scene.key(1, 1))
    let top_box: scene.LayoutBox = scene.layout_box_for_key(cache, scene.key(3, 3))
    if root_box.x != 0 || root_box.y != 0 || root_box.width != 1280 || root_box.height != 960:
        return 5
    if top_box.x != 128:
        return 61
    if top_box.y != 192:
        return 62
    if top_box.width != 800:
        return 63
    if top_box.height != 400:
        return 64
    if top_box.z_index != 7:
        return 65
    let hit: scene.NodeRef = scene.layout_hit_test(arena, resolved, cache, 200, 300)
    let hit_key: scene.Key = scene.resolved_node_key(arena, resolved, hit)
    if hit_key.hi != 3 || hit_key.lo != 3:
        return 7

    measures[2] = 900
    measures[3] = 500
    if scene.layout_cache_mark_dirty(cache, scene.key(1, 1)) != scene.error_ok() || scene.layout_cache_compute(cache, arena, resolved, 1280, 960, intrinsic) != scene.error_ok():
        return 8
    let changed: scene.LayoutBox = scene.layout_box_for_key(cache, scene.key(3, 3))
    if changed.width != 900 || changed.height != 500:
        return 9

    let range: scene.VirtualRange = scene.layout_virtual_range(640, 1280, 64, 100, 2)
    let compact: scene.ResponsiveProfile = scene.layout_responsive_profile(20416, 50000)
    let medium_short: scene.ResponsiveProfile = scene.layout_responsive_profile(46080, 38000)
    let expanded: scene.ResponsiveProfile = scene.layout_responsive_profile(65536, 50000)
    if range.first != 8 || range.last != 32 || compact.kind != scene.layout_profile_compact() || compact.short_height || medium_short.kind != scene.layout_profile_medium() || !medium_short.short_height || expanded.kind != scene.layout_profile_expanded():
        return 10
    return 42
`)

func TestSurfaceSceneAllocationFreeIncrementalLayoutAndReverseZHitTest(t *testing.T) {
	t.Parallel()
	stdout, exitCode := fixtureSceneAllocationFreeIncrementalLayoutAndReverseZHitTest.run(t)
	if stdout != "" || exitCode != 42 {
		t.Fatalf("incremental layout/cache contract mismatch: stdout=%q exit=%d", stdout, exitCode)
	}
}

var fixtureSceneLayoutFailsClosedForUnimplementedExecutionClaims = sceneLayoutFixtures.register(
	`module app.main
import lib.core.scene as scene

func bind_result(mode: Int, flex_grow: Int, flex_shrink: Int, flex_basis: Int, align_items: Int, align_self: Int, justify: Int, wrap: Int) -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(1024)
    var bytes: []u8 = core.make_u8(64)
    var constraint_words: []i32 = core.make_i32(scene.layout_constraints_word_count())
    var entries: []i32 = core.make_i32(40)
    var key_index: []i32 = core.make_i32(8)
    var dirty: []i32 = core.make_i32(4)
    var arena: scene.SceneArena = scene.arena_init_for_window(words, bytes, 81)
    let constraints: scene.LayoutConstraints = scene.layout_constraints(
        constraint_words, mode, 0, 0,
        scene.layout_size_fill(), scene.layout_size_fill(), 0, 0,
        0, 0, 0, 0, 0, 0,
        0, 0, 0, 0, 0, 0, 0, 0,
        flex_grow, flex_shrink, flex_basis,
        align_items, align_self, justify, wrap,
        scene.layout_overflow_clip(), scene.layout_overflow_clip(),
        0, 0, 0, 1, 1, 0, 0, 1, 1,
        scene.layout_dock_none(), 0, 0, 0
    )
    if scene.begin_scene(arena) != scene.error_ok():
        return 90
    let layout: scene.LayoutRef = scene.draft_layout_constraints(arena, constraints)
    let root: scene.NodeRef = scene.draft_node_resolved(arena, scene.key(1, 1), scene.ref_none(), scene.text_none(), scene.paint_none(), layout, scene.interaction_none(), scene.state_none(), scene.motion_none(), scene.asset_none(), 0, scene.text_none(), scene.text_none(), 0, false)
    if scene.node_ref_is_none(root) || scene.commit_scene(arena) != scene.error_ok():
        return 91
    let resolved: scene.ResolvedScene = scene.resolved_scene(arena)
    var cache: scene.LayoutCache = scene.layout_cache_init(entries, key_index, dirty)
    return scene.layout_cache_bind(cache, arena, resolved)

func main() -> Int
uses alloc, mem:
    if bind_result(scene.layout_mode_row(), 1, 0, 0, scene.layout_align_start(), scene.layout_align_start(), scene.layout_justify_start(), scene.layout_wrap_none()) != scene.error_ok():
        return 1
    if bind_result(scene.layout_mode_row(), 0, 1, 0, scene.layout_align_start(), scene.layout_align_start(), scene.layout_justify_start(), scene.layout_wrap_none()) != scene.error_ok():
        return 2
    if bind_result(scene.layout_mode_row(), 0, 0, 64, scene.layout_align_start(), scene.layout_align_start(), scene.layout_justify_start(), scene.layout_wrap_none()) != scene.error_ok():
        return 3
    if bind_result(scene.layout_mode_row(), 0, 0, 0, scene.layout_align_center(), scene.layout_align_start(), scene.layout_justify_start(), scene.layout_wrap_none()) != scene.error_ok():
        return 4
    if bind_result(scene.layout_mode_row(), 0, 0, 0, scene.layout_align_start(), scene.layout_align_end(), scene.layout_justify_start(), scene.layout_wrap_none()) != scene.error_ok():
        return 5
    if bind_result(scene.layout_mode_row(), 0, 0, 0, scene.layout_align_start(), scene.layout_align_start(), scene.layout_justify_space_between(), scene.layout_wrap_none()) != scene.error_ok():
        return 6
    if bind_result(scene.layout_mode_column(), 0, 0, 0, scene.layout_align_start(), scene.layout_align_start(), scene.layout_justify_start(), scene.layout_wrap_enabled()) != scene.error_ok():
        return 7
    if bind_result(scene.layout_mode_dock(), 0, 0, 0, scene.layout_align_start(), scene.layout_align_start(), scene.layout_justify_start(), scene.layout_wrap_none()) != scene.error_ok():
        return 8
    if bind_result(scene.layout_mode_row(), 0, 0, 0, scene.layout_align_start(), scene.layout_align_start(), scene.layout_justify_start(), scene.layout_wrap_enabled()) != scene.error_ok():
        return 9
    if bind_result(scene.layout_mode_overlay(), 0, 0, 0, scene.layout_align_start(), scene.layout_align_start(), scene.layout_justify_start(), scene.layout_wrap_none()) != scene.error_ok():
        return 10
    return 42
`)

func TestSurfaceSceneLayoutFailsClosedForUnimplementedExecutionClaims(t *testing.T) {
	t.Parallel()
	stdout, exitCode := fixtureSceneLayoutFailsClosedForUnimplementedExecutionClaims.run(t)
	if stdout != "" || exitCode != 42 {
		t.Fatalf("layout execution capability contract mismatch: stdout=%q exit=%d", stdout, exitCode)
	}
}

var fixtureSceneDockConsumesRemainingBoxInPaintOrder = sceneLayoutFixtures.register(`module app.main
import lib.core.scene as scene

func constraints(values: inout []i32, mode: Int, width_kind: Int, height_kind: Int, width: Int, height: Int, dock: Int) -> scene.LayoutConstraints
uses mem:
    return scene.layout_constraints(values, mode, 0, 0, width_kind, height_kind, width, height,
        0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
        scene.layout_align_start(), scene.layout_align_start(), scene.layout_justify_start(), scene.layout_wrap_none(),
        scene.layout_overflow_clip(), scene.layout_overflow_clip(), 0, 0, 0, 1, 1, 0, 0, 1, 1, dock, 0, 0, 0)

func exact(value: scene.LayoutBox, x: Int, y: Int, width: Int, height: Int) -> Bool:
    return value.x == x && value.y == y && value.width == width && value.height == height

func main() -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(4096)
    var bytes: []u8 = core.make_u8(64)
    var arena: scene.SceneArena = scene.arena_init_for_window(words, bytes, 91)
    var root_words: []i32 = core.make_i32(scene.layout_constraints_word_count())
    var left_words: []i32 = core.make_i32(scene.layout_constraints_word_count())
    var top_words: []i32 = core.make_i32(scene.layout_constraints_word_count())
    var right_words: []i32 = core.make_i32(scene.layout_constraints_word_count())
    var bottom_words: []i32 = core.make_i32(scene.layout_constraints_word_count())
    var fill_words: []i32 = core.make_i32(scene.layout_constraints_word_count())
    if scene.begin_scene(arena) != scene.error_ok():
        return 1
    let root_layout: scene.LayoutRef = scene.draft_layout_constraints(arena, constraints(root_words, scene.layout_mode_dock(), scene.layout_size_fill(), scene.layout_size_fill(), 0, 0, scene.layout_dock_none()))
    let root: scene.NodeRef = scene.draft_node_resolved(arena, scene.key(1, 1), scene.ref_none(), scene.text_none(), scene.paint_none(), root_layout, scene.interaction_none(), scene.state_none(), scene.motion_none(), scene.asset_none(), 0, scene.text_none(), scene.text_none(), 0, false)
    let left_layout: scene.LayoutRef = scene.draft_layout_constraints(arena, constraints(left_words, scene.layout_mode_overlay(), scene.layout_size_fixed(), scene.layout_size_fill(), 100, 0, scene.layout_dock_left()))
    let left: scene.NodeRef = scene.draft_node_resolved(arena, scene.key(2, 2), root, scene.text_none(), scene.paint_none(), left_layout, scene.interaction_none(), scene.state_none(), scene.motion_none(), scene.asset_none(), 0, scene.text_none(), scene.text_none(), 0, false)
    let top_layout: scene.LayoutRef = scene.draft_layout_constraints(arena, constraints(top_words, scene.layout_mode_overlay(), scene.layout_size_fill(), scene.layout_size_fixed(), 0, 100, scene.layout_dock_top()))
    let top: scene.NodeRef = scene.draft_node_resolved(arena, scene.key(3, 3), root, scene.text_none(), scene.paint_none(), top_layout, scene.interaction_none(), scene.state_none(), scene.motion_none(), scene.asset_none(), 0, scene.text_none(), scene.text_none(), 0, false)
    let right_layout: scene.LayoutRef = scene.draft_layout_constraints(arena, constraints(right_words, scene.layout_mode_overlay(), scene.layout_size_fixed(), scene.layout_size_fill(), 200, 0, scene.layout_dock_right()))
    let right: scene.NodeRef = scene.draft_node_resolved(arena, scene.key(4, 4), root, scene.text_none(), scene.paint_none(), right_layout, scene.interaction_none(), scene.state_none(), scene.motion_none(), scene.asset_none(), 0, scene.text_none(), scene.text_none(), 0, false)
    let bottom_layout: scene.LayoutRef = scene.draft_layout_constraints(arena, constraints(bottom_words, scene.layout_mode_overlay(), scene.layout_size_fill(), scene.layout_size_fixed(), 0, 150, scene.layout_dock_bottom()))
    let bottom: scene.NodeRef = scene.draft_node_resolved(arena, scene.key(5, 5), root, scene.text_none(), scene.paint_none(), bottom_layout, scene.interaction_none(), scene.state_none(), scene.motion_none(), scene.asset_none(), 0, scene.text_none(), scene.text_none(), 0, false)
    let fill_layout: scene.LayoutRef = scene.draft_layout_constraints(arena, constraints(fill_words, scene.layout_mode_overlay(), scene.layout_size_fill(), scene.layout_size_fill(), 0, 0, scene.layout_dock_fill()))
    let fill: scene.NodeRef = scene.draft_node_resolved(arena, scene.key(6, 6), root, scene.text_none(), scene.paint_none(), fill_layout, scene.interaction_none(), scene.state_none(), scene.motion_none(), scene.asset_none(), 0, scene.text_none(), scene.text_none(), 0, false)
    if scene.node_ref_is_none(left) || scene.node_ref_is_none(top) || scene.node_ref_is_none(right) || scene.node_ref_is_none(bottom) || scene.node_ref_is_none(fill) || scene.commit_scene(arena) != scene.error_ok():
        return 2
    let resolved: scene.ResolvedScene = scene.resolved_scene(arena)
    var entries: []i32 = core.make_i32(160)
    var keys: []i32 = core.make_i32(32)
    var dirty: []i32 = core.make_i32(16)
    var measures: []i32 = core.make_i32(1)
    var cache: scene.LayoutCache = scene.layout_cache_init(entries, keys, dirty)
    if scene.layout_cache_bind(cache, arena, resolved) != scene.error_ok() || scene.layout_cache_compute(cache, arena, resolved, 1000, 800, scene.intrinsic_measurements(measures, 0)) != scene.error_ok():
        return 3
    if !exact(scene.layout_box_for_key(cache, scene.key(2, 2)), 0, 0, 100, 800):
        return 4
    if !exact(scene.layout_box_for_key(cache, scene.key(3, 3)), 100, 0, 900, 100):
        return 5
    if !exact(scene.layout_box_for_key(cache, scene.key(4, 4)), 800, 100, 200, 700):
        return 6
    if !exact(scene.layout_box_for_key(cache, scene.key(5, 5)), 100, 650, 700, 150):
        return 7
    if !exact(scene.layout_box_for_key(cache, scene.key(6, 6)), 100, 100, 700, 550):
        return 8
    return 42
`)

func TestSurfaceSceneDockConsumesRemainingBoxInPaintOrder(t *testing.T) {
	t.Parallel()
	stdout, exitCode := fixtureSceneDockConsumesRemainingBoxInPaintOrder.run(t)
	if stdout != "" || exitCode != 42 {
		t.Fatalf("sequential dock layout mismatch: stdout=%q exit=%d", stdout, exitCode)
	}
}

var fixtureSceneRowCrossAxisAlignmentUsesParentAndSelf = sceneLayoutFixtures.register(
	`module app.main
import lib.core.scene as scene

func aligned(values: inout []i32, mode: Int, width: Int, height: Int, align_items: Int, align_self: Int, justify: Int) -> scene.LayoutConstraints
uses mem:
    return scene.layout_constraints(values, mode, 0, 0, scene.layout_size_fixed(), scene.layout_size_fixed(), width, height,
        0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, align_items, align_self,
        justify, scene.layout_wrap_none(), scene.layout_overflow_clip(), scene.layout_overflow_clip(),
        0, 0, 0, 1, 1, 0, 0, 1, 1, scene.layout_dock_none(), 0, 0, 0)

func main() -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(2048)
    var bytes: []u8 = core.make_u8(64)
    var root_words: []i32 = core.make_i32(scene.layout_constraints_word_count())
    var first_words: []i32 = core.make_i32(scene.layout_constraints_word_count())
    var second_words: []i32 = core.make_i32(scene.layout_constraints_word_count())
    var arena: scene.SceneArena = scene.arena_init_for_window(words, bytes, 92)
    if scene.begin_scene(arena) != scene.error_ok():
        return 1
    let root_constraints: scene.LayoutConstraints = aligned(root_words, scene.layout_mode_row(), 1000, 800, scene.layout_align_center(), scene.layout_align_start(), scene.layout_justify_space_between())
    let root_layout: scene.LayoutRef = scene.draft_layout_constraints(arena, root_constraints)
    let root: scene.NodeRef = scene.draft_node_resolved(arena, scene.key(1, 1), scene.ref_none(), scene.text_none(), scene.paint_none(), root_layout, scene.interaction_none(), scene.state_none(), scene.motion_none(), scene.asset_none(), 0, scene.text_none(), scene.text_none(), 0, false)
    let first_layout: scene.LayoutRef = scene.draft_layout_constraints(arena, aligned(first_words, scene.layout_mode_overlay(), 100, 100, scene.layout_align_start(), scene.layout_align_start(), scene.layout_justify_start()))
    let first: scene.NodeRef = scene.draft_node_resolved(arena, scene.key(2, 2), root, scene.text_none(), scene.paint_none(), first_layout, scene.interaction_none(), scene.state_none(), scene.motion_none(), scene.asset_none(), 0, scene.text_none(), scene.text_none(), 0, false)
    let second_layout: scene.LayoutRef = scene.draft_layout_constraints(arena, aligned(second_words, scene.layout_mode_overlay(), 100, 100, scene.layout_align_start(), scene.layout_align_end(), scene.layout_justify_start()))
    let second: scene.NodeRef = scene.draft_node_resolved(arena, scene.key(3, 3), root, scene.text_none(), scene.paint_none(), second_layout, scene.interaction_none(), scene.state_none(), scene.motion_none(), scene.asset_none(), 0, scene.text_none(), scene.text_none(), 0, false)
    if scene.node_ref_is_none(first) || scene.node_ref_is_none(second) || scene.commit_scene(arena) != scene.error_ok():
        return 2
    let resolved: scene.ResolvedScene = scene.resolved_scene(arena)
    var entries: []i32 = core.make_i32(80)
    var keys: []i32 = core.make_i32(16)
    var dirty: []i32 = core.make_i32(8)
    var measures: []i32 = core.make_i32(1)
    var cache: scene.LayoutCache = scene.layout_cache_init(entries, keys, dirty)
    if scene.layout_cache_bind(cache, arena, resolved) != scene.error_ok() || scene.layout_cache_compute(cache, arena, resolved, 1000, 800, scene.intrinsic_measurements(measures, 0)) != scene.error_ok():
        return 3
    let first_box: scene.LayoutBox = scene.layout_box_for_key(cache, scene.key(2, 2))
    let second_box: scene.LayoutBox = scene.layout_box_for_key(cache, scene.key(3, 3))
    if first_box.x != 0 || first_box.y != 350 || second_box.x != 900 || second_box.y != 700:
        return 4
    return 42
`)

func TestSurfaceSceneRowCrossAxisAlignmentUsesParentAndSelf(t *testing.T) {
	t.Parallel()
	stdout, exitCode := fixtureSceneRowCrossAxisAlignmentUsesParentAndSelf.run(t)
	if stdout != "" || exitCode != 42 {
		t.Fatalf("row cross-axis alignment mismatch: stdout=%q exit=%d", stdout, exitCode)
	}
}

var fixtureSceneRowWrapTracksMaximumLineCrossExtent = sceneLayoutFixtures.register(`module app.main
import lib.core.scene as scene

func box(values: inout []i32, mode: Int, width: Int, height: Int, gap_main: Int, gap_cross: Int, wrap: Int) -> scene.LayoutConstraints
uses mem:
    return scene.layout_constraints(values, mode, 0, 0, scene.layout_size_fixed(), scene.layout_size_fixed(), width, height,
        0, 0, 0, 0, gap_main, gap_cross, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
        scene.layout_align_start(), scene.layout_align_start(), scene.layout_justify_start(), wrap,
        scene.layout_overflow_clip(), scene.layout_overflow_clip(), 0, 0, 0, 1, 1, 0, 0, 1, 1, scene.layout_dock_none(), 0, 0, 0)

func main() -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(2048)
    var bytes: []u8 = core.make_u8(64)
    var root_words: []i32 = core.make_i32(scene.layout_constraints_word_count())
    var a_words: []i32 = core.make_i32(scene.layout_constraints_word_count())
    var b_words: []i32 = core.make_i32(scene.layout_constraints_word_count())
    var c_words: []i32 = core.make_i32(scene.layout_constraints_word_count())
    var arena: scene.SceneArena = scene.arena_init_for_window(words, bytes, 93)
    if scene.begin_scene(arena) != scene.error_ok():
        return 1
    let root_layout: scene.LayoutRef = scene.draft_layout_constraints(arena, box(root_words, scene.layout_mode_row(), 250, 250, 10, 20, scene.layout_wrap_enabled()))
    let root: scene.NodeRef = scene.draft_node_resolved(arena, scene.key(1, 1), scene.ref_none(), scene.text_none(), scene.paint_none(), root_layout, scene.interaction_none(), scene.state_none(), scene.motion_none(), scene.asset_none(), 0, scene.text_none(), scene.text_none(), 0, false)
    let a_layout: scene.LayoutRef = scene.draft_layout_constraints(arena, box(a_words, scene.layout_mode_overlay(), 100, 50, 0, 0, scene.layout_wrap_none()))
    let a: scene.NodeRef = scene.draft_node_resolved(arena, scene.key(2, 2), root, scene.text_none(), scene.paint_none(), a_layout, scene.interaction_none(), scene.state_none(), scene.motion_none(), scene.asset_none(), 0, scene.text_none(), scene.text_none(), 0, false)
    let b_layout: scene.LayoutRef = scene.draft_layout_constraints(arena, box(b_words, scene.layout_mode_overlay(), 100, 80, 0, 0, scene.layout_wrap_none()))
    let b: scene.NodeRef = scene.draft_node_resolved(arena, scene.key(3, 3), root, scene.text_none(), scene.paint_none(), b_layout, scene.interaction_none(), scene.state_none(), scene.motion_none(), scene.asset_none(), 0, scene.text_none(), scene.text_none(), 0, false)
    let c_layout: scene.LayoutRef = scene.draft_layout_constraints(arena, box(c_words, scene.layout_mode_overlay(), 100, 40, 0, 0, scene.layout_wrap_none()))
    let c: scene.NodeRef = scene.draft_node_resolved(arena, scene.key(4, 4), root, scene.text_none(), scene.paint_none(), c_layout, scene.interaction_none(), scene.state_none(), scene.motion_none(), scene.asset_none(), 0, scene.text_none(), scene.text_none(), 0, false)
    if scene.node_ref_is_none(a) || scene.node_ref_is_none(b) || scene.node_ref_is_none(c) || scene.commit_scene(arena) != scene.error_ok():
        return 2
    let resolved: scene.ResolvedScene = scene.resolved_scene(arena)
    var entries: []i32 = core.make_i32(100)
    var keys: []i32 = core.make_i32(16)
    var dirty: []i32 = core.make_i32(8)
    var measures: []i32 = core.make_i32(1)
    var cache: scene.LayoutCache = scene.layout_cache_init(entries, keys, dirty)
    if scene.layout_cache_bind(cache, arena, resolved) != scene.error_ok() || scene.layout_cache_compute(cache, arena, resolved, 250, 250, scene.intrinsic_measurements(measures, 0)) != scene.error_ok():
        return 3
    let ab: scene.LayoutBox = scene.layout_box_for_key(cache, scene.key(2, 2))
    let bb: scene.LayoutBox = scene.layout_box_for_key(cache, scene.key(3, 3))
    let cb: scene.LayoutBox = scene.layout_box_for_key(cache, scene.key(4, 4))
    if ab.x != 0 || ab.y != 0 || bb.x != 110 || bb.y != 0 || cb.x != 0 || cb.y != 100:
        return 4
    return 42
`)

func TestSurfaceSceneRowWrapTracksMaximumLineCrossExtent(t *testing.T) {
	t.Parallel()
	stdout, exitCode := fixtureSceneRowWrapTracksMaximumLineCrossExtent.run(t)
	if stdout != "" || exitCode != 42 {
		t.Fatalf("row wrap line metrics mismatch: stdout=%q exit=%d", stdout, exitCode)
	}
}

var fixtureSceneFlexGrowUsesBasisAndDeterministicRemainder = sceneLayoutFixtures.register(
	`module app.main
import lib.core.scene as scene

func fixed(values: inout []i32, mode: Int, width: Int, height: Int) -> scene.LayoutConstraints
uses mem:
    return scene.layout_constraints(values, mode, 0, 0, scene.layout_size_fixed(), scene.layout_size_fixed(), width, height,
        0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
        scene.layout_align_start(), scene.layout_align_start(), scene.layout_justify_start(), scene.layout_wrap_none(),
        scene.layout_overflow_clip(), scene.layout_overflow_clip(), 0, 0, 0, 1, 1, 0, 0, 1, 1, scene.layout_dock_none(), 0, 0, 0)

func main() -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(2048)
    var bytes: []u8 = core.make_u8(64)
    var root_words: []i32 = core.make_i32(scene.layout_constraints_word_count())
    var first_words: []i32 = core.make_i32(scene.layout_constraints_word_count())
    var second_words: []i32 = core.make_i32(scene.layout_constraints_word_count())
    var arena: scene.SceneArena = scene.arena_init_for_window(words, bytes, 94)
    if scene.begin_scene(arena) != scene.error_ok():
        return 1
    let root_layout: scene.LayoutRef = scene.draft_layout_constraints(arena, fixed(root_words, scene.layout_mode_row(), 1000, 100))
    let root: scene.NodeRef = scene.draft_node_resolved(arena, scene.key(1, 1), scene.ref_none(), scene.text_none(), scene.paint_none(), root_layout, scene.interaction_none(), scene.state_none(), scene.motion_none(), scene.asset_none(), 0, scene.text_none(), scene.text_none(), 0, false)
    var first_constraints: scene.LayoutConstraints = fixed(first_words, scene.layout_mode_overlay(), 100, 100)
    first_constraints.values[21] = 1
    first_constraints.values[23] = 100
    let first_layout: scene.LayoutRef = scene.draft_layout_constraints(arena, first_constraints)
    let first: scene.NodeRef = scene.draft_node_resolved(arena, scene.key(2, 2), root, scene.text_none(), scene.paint_none(), first_layout, scene.interaction_none(), scene.state_none(), scene.motion_none(), scene.asset_none(), 0, scene.text_none(), scene.text_none(), 0, false)
    var second_constraints: scene.LayoutConstraints = fixed(second_words, scene.layout_mode_overlay(), 100, 100)
    second_constraints.values[21] = 3
    second_constraints.values[23] = 100
    let second_layout: scene.LayoutRef = scene.draft_layout_constraints(arena, second_constraints)
    let second: scene.NodeRef = scene.draft_node_resolved(arena, scene.key(3, 3), root, scene.text_none(), scene.paint_none(), second_layout, scene.interaction_none(), scene.state_none(), scene.motion_none(), scene.asset_none(), 0, scene.text_none(), scene.text_none(), 0, false)
    if scene.node_ref_is_none(first) || scene.node_ref_is_none(second) || scene.commit_scene(arena) != scene.error_ok():
        return 2
    let resolved: scene.ResolvedScene = scene.resolved_scene(arena)
    var entries: []i32 = core.make_i32(80)
    var keys: []i32 = core.make_i32(16)
    var dirty: []i32 = core.make_i32(8)
    var measures: []i32 = core.make_i32(1)
    var cache: scene.LayoutCache = scene.layout_cache_init(entries, keys, dirty)
    if scene.layout_cache_bind(cache, arena, resolved) != scene.error_ok() || scene.layout_cache_compute(cache, arena, resolved, 1000, 100, scene.intrinsic_measurements(measures, 0)) != scene.error_ok():
        return 3
    let first_box: scene.LayoutBox = scene.layout_box_for_key(cache, scene.key(2, 2))
    let second_box: scene.LayoutBox = scene.layout_box_for_key(cache, scene.key(3, 3))
    if first_box.x != 0 || first_box.width != 300 || second_box.x != 300 || second_box.width != 700:
        return 4
    return 42
`)

func TestSurfaceSceneFlexGrowUsesBasisAndDeterministicRemainder(t *testing.T) {
	t.Parallel()
	stdout, exitCode := fixtureSceneFlexGrowUsesBasisAndDeterministicRemainder.run(t)
	if stdout != "" || exitCode != 42 {
		t.Fatalf("flex grow/basis layout mismatch: stdout=%q exit=%d", stdout, exitCode)
	}
}

var fixtureSceneWrapDistributesFlexAndJustifyWithinEachLine = sceneLayoutFixtures.register(
	`module app.main
import lib.core.scene as scene

func box(values: inout []i32, mode: Int, width: Int, height: Int, grow: Int, basis: Int, align_items: Int, justify: Int, wrap: Int) -> scene.LayoutConstraints
uses mem:
    return scene.layout_constraints(values, mode, 0, 0, scene.layout_size_fixed(), scene.layout_size_fixed(), width, height,
        0, 0, 0, 0, 10, 20, 0, 0, 0, 0, 0, 0, 0, 0, grow, 0, basis,
        align_items, scene.layout_align_start(), justify, wrap,
        scene.layout_overflow_clip(), scene.layout_overflow_clip(), 0, 0, 0, 1, 1, 0, 0, 1, 1, scene.layout_dock_none(), 0, 0, 0)

func main() -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(2048)
    var bytes: []u8 = core.make_u8(64)
    var root_words: []i32 = core.make_i32(scene.layout_constraints_word_count())
    var first_words: []i32 = core.make_i32(scene.layout_constraints_word_count())
    var second_words: []i32 = core.make_i32(scene.layout_constraints_word_count())
    var third_words: []i32 = core.make_i32(scene.layout_constraints_word_count())
    var arena: scene.SceneArena = scene.arena_init_for_window(words, bytes, 95)
    if scene.begin_scene(arena) != scene.error_ok():
        return 1
    let root_layout: scene.LayoutRef = scene.draft_layout_constraints(arena, box(root_words, scene.layout_mode_row(), 250, 250, 0, 0, scene.layout_align_center(), scene.layout_justify_center(), scene.layout_wrap_enabled()))
    let root: scene.NodeRef = scene.draft_node_resolved(arena, scene.key(1, 1), scene.ref_none(), scene.text_none(), scene.paint_none(), root_layout, scene.interaction_none(), scene.state_none(), scene.motion_none(), scene.asset_none(), 0, scene.text_none(), scene.text_none(), 0, false)
    let first_layout: scene.LayoutRef = scene.draft_layout_constraints(arena, box(first_words, scene.layout_mode_overlay(), 100, 50, 1, 100, scene.layout_align_start(), scene.layout_justify_start(), scene.layout_wrap_none()))
    let first: scene.NodeRef = scene.draft_node_resolved(arena, scene.key(2, 2), root, scene.text_none(), scene.paint_none(), first_layout, scene.interaction_none(), scene.state_none(), scene.motion_none(), scene.asset_none(), 0, scene.text_none(), scene.text_none(), 0, false)
    let second_layout: scene.LayoutRef = scene.draft_layout_constraints(arena, box(second_words, scene.layout_mode_overlay(), 100, 80, 3, 100, scene.layout_align_start(), scene.layout_justify_start(), scene.layout_wrap_none()))
    let second: scene.NodeRef = scene.draft_node_resolved(arena, scene.key(3, 3), root, scene.text_none(), scene.paint_none(), second_layout, scene.interaction_none(), scene.state_none(), scene.motion_none(), scene.asset_none(), 0, scene.text_none(), scene.text_none(), 0, false)
    let third_layout: scene.LayoutRef = scene.draft_layout_constraints(arena, box(third_words, scene.layout_mode_overlay(), 100, 40, 0, 100, scene.layout_align_start(), scene.layout_justify_start(), scene.layout_wrap_none()))
    let third: scene.NodeRef = scene.draft_node_resolved(arena, scene.key(4, 4), root, scene.text_none(), scene.paint_none(), third_layout, scene.interaction_none(), scene.state_none(), scene.motion_none(), scene.asset_none(), 0, scene.text_none(), scene.text_none(), 0, false)
    if scene.node_ref_is_none(first) || scene.node_ref_is_none(second) || scene.node_ref_is_none(third) || scene.commit_scene(arena) != scene.error_ok():
        return 2
    let resolved: scene.ResolvedScene = scene.resolved_scene(arena)
    var entries: []i32 = core.make_i32(100)
    var keys: []i32 = core.make_i32(16)
    var dirty: []i32 = core.make_i32(8)
    var measures: []i32 = core.make_i32(1)
    var cache: scene.LayoutCache = scene.layout_cache_init(entries, keys, dirty)
    if scene.layout_cache_bind(cache, arena, resolved) != scene.error_ok():
        return 3
    if scene.layout_cache_compute(cache, arena, resolved, 250, 250, scene.intrinsic_measurements(measures, 0)) != scene.error_ok():
        return 4
    let first_box: scene.LayoutBox = scene.layout_box_for_key(cache, scene.key(2, 2))
    let second_box: scene.LayoutBox = scene.layout_box_for_key(cache, scene.key(3, 3))
    let third_box: scene.LayoutBox = scene.layout_box_for_key(cache, scene.key(4, 4))
    if first_box.x != 0 || first_box.y != 15 || first_box.width != 110 || second_box.x != 120 || second_box.y != 0 || second_box.width != 130:
        return 5
    if third_box.x != 75 || third_box.y != 100 || third_box.width != 100:
        return 6
    return 42
`)

func TestSurfaceSceneWrapDistributesFlexAndJustifyWithinEachLine(t *testing.T) {
	t.Parallel()
	stdout, exitCode := fixtureSceneWrapDistributesFlexAndJustifyWithinEachLine.run(t)
	if stdout != "" || exitCode != 42 {
		t.Fatalf("wrapped flex/justify line layout mismatch: stdout=%q exit=%d", stdout, exitCode)
	}
}

var fixtureSceneColumnWrapShrinksOversizedLineBeforePlacement = sceneLayoutFixtures.register(
	`module app.main
import lib.core.scene as scene

func box(values: inout []i32, mode: Int, width: Int, height: Int, shrink: Int, basis: Int, justify: Int, wrap: Int) -> scene.LayoutConstraints
uses mem:
    return scene.layout_constraints(values, mode, 0, 0, scene.layout_size_fixed(), scene.layout_size_fixed(), width, height,
        0, 0, 0, 0, 10, 20, 0, 0, 0, 0, 0, 0, 0, 0, 0, shrink, basis,
        scene.layout_align_start(), scene.layout_align_start(), justify, wrap,
        scene.layout_overflow_clip(), scene.layout_overflow_clip(), 0, 0, 0, 1, 1, 0, 0, 1, 1, scene.layout_dock_none(), 0, 0, 0)

func main() -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(2048)
    var bytes: []u8 = core.make_u8(64)
    var root_words: []i32 = core.make_i32(scene.layout_constraints_word_count())
    var first_words: []i32 = core.make_i32(scene.layout_constraints_word_count())
    var second_words: []i32 = core.make_i32(scene.layout_constraints_word_count())
    var arena: scene.SceneArena = scene.arena_init_for_window(words, bytes, 96)
    if scene.begin_scene(arena) != scene.error_ok():
        return 1
    let root_layout: scene.LayoutRef = scene.draft_layout_constraints(arena, box(root_words, scene.layout_mode_column(), 250, 250, 0, 0, scene.layout_justify_center(), scene.layout_wrap_enabled()))
    let root: scene.NodeRef = scene.draft_node_resolved(arena, scene.key(1, 1), scene.ref_none(), scene.text_none(), scene.paint_none(), root_layout, scene.interaction_none(), scene.state_none(), scene.motion_none(), scene.asset_none(), 0, scene.text_none(), scene.text_none(), 0, false)
    let first_layout: scene.LayoutRef = scene.draft_layout_constraints(arena, box(first_words, scene.layout_mode_overlay(), 50, 300, 1, 300, scene.layout_justify_start(), scene.layout_wrap_none()))
    let first: scene.NodeRef = scene.draft_node_resolved(arena, scene.key(2, 2), root, scene.text_none(), scene.paint_none(), first_layout, scene.interaction_none(), scene.state_none(), scene.motion_none(), scene.asset_none(), 0, scene.text_none(), scene.text_none(), 0, false)
    let second_layout: scene.LayoutRef = scene.draft_layout_constraints(arena, box(second_words, scene.layout_mode_overlay(), 80, 100, 0, 100, scene.layout_justify_start(), scene.layout_wrap_none()))
    let second: scene.NodeRef = scene.draft_node_resolved(arena, scene.key(3, 3), root, scene.text_none(), scene.paint_none(), second_layout, scene.interaction_none(), scene.state_none(), scene.motion_none(), scene.asset_none(), 0, scene.text_none(), scene.text_none(), 0, false)
    if scene.node_ref_is_none(first) || scene.node_ref_is_none(second) || scene.commit_scene(arena) != scene.error_ok():
        return 2
    let resolved: scene.ResolvedScene = scene.resolved_scene(arena)
    var entries: []i32 = core.make_i32(80)
    var keys: []i32 = core.make_i32(16)
    var dirty: []i32 = core.make_i32(8)
    var measures: []i32 = core.make_i32(1)
    var cache: scene.LayoutCache = scene.layout_cache_init(entries, keys, dirty)
    if scene.layout_cache_bind(cache, arena, resolved) != scene.error_ok() || scene.layout_cache_compute(cache, arena, resolved, 250, 250, scene.intrinsic_measurements(measures, 0)) != scene.error_ok():
        return 3
    let first_box: scene.LayoutBox = scene.layout_box_for_key(cache, scene.key(2, 2))
    let second_box: scene.LayoutBox = scene.layout_box_for_key(cache, scene.key(3, 3))
    if first_box.x != 0 || first_box.y != 0 || first_box.height != 250:
        return 4
    if second_box.x != 70 || second_box.y != 75 || second_box.height != 100:
        return 5
    return 42
`)

func TestSurfaceSceneColumnWrapShrinksOversizedLineBeforePlacement(t *testing.T) {
	t.Parallel()
	stdout, exitCode := fixtureSceneColumnWrapShrinksOversizedLineBeforePlacement.run(t)
	if stdout != "" || exitCode != 42 {
		t.Fatalf("column wrap shrink line layout mismatch: stdout=%q exit=%d", stdout, exitCode)
	}
}
