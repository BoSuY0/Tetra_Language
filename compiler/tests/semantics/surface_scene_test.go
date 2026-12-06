package compiler_test

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	compiler "tetra_language/compiler"
	"tetra_language/compiler/internal/testkit"
)

// Only batched fixture executables outlive their individual tests.
var surfaceBatchRoot string

func TestMain(m *testing.M) {
	root, err := os.MkdirTemp("", "tetra-surface-scene-tests-")
	if err != nil {
		fmt.Fprintf(os.Stderr, "create Surface scene test root: %v\n", err)
		os.Exit(1)
	}
	surfaceBatchRoot = root
	exitCode := m.Run()
	if err := os.RemoveAll(root); err != nil {
		fmt.Fprintf(os.Stderr, "remove Surface scene test root %s: %v\n", root, err)
		if exitCode == 0 {
			exitCode = 1
		}
	}
	os.Exit(exitCode)
}

func buildAndRunSurfaceScene(t *testing.T, src string) (string, int) {
	t.Helper()
	return buildAndRunSurfaceSceneWithAllocator(t, src, compiler.MemoryRuntimeAuto)
}

func buildAndRunSurfaceSceneOnArena(t *testing.T, src string) (string, int) {
	t.Helper()
	return buildAndRunSurfaceSceneWithAllocator(t, src, compiler.MemoryRuntimeLegacy)
}

func buildAndRunSurfaceSceneWithAllocator(
	t *testing.T, src string, policy compiler.MemoryRuntimePolicy,
) (string, int) {
	t.Helper()
	root := t.TempDir()
	session := compiler.NewIncrementalBuildSession()
	testkit.WriteFiles(t, root, map[string]string{"app/main.t4": src})
	entry := filepath.Join(root, "app", "main.t4")
	out := filepath.Join(root, "surface-scene")
	if _, err := session.BuildFileWithStatsOpt(
		entry,
		out,
		"linux-x64",
		compiler.BuildOptions{
			DependencyRoots:     []compiler.ModuleRoot{{Root: testkit.RepoRoot(t)}},
			Jobs:                1,
			MemoryRuntimePolicy: policy,
		},
	); err != nil {
		t.Fatalf("build Surface scene runtime program: %v", err)
	}
	return runBinary(t, out)
}

func TestSurfaceSceneBuildsOptionalRecordAndNodeOffsetIndex(t *testing.T) {
	t.Parallel()
	src := `module app.main
import lib.core.scene as scene

func main() -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(512)
    var bytes: []u8 = core.make_u8(64)
    var arena: scene.SceneArena = scene.arena_init_for_window(words, bytes, 42)
    if scene.begin_scene(arena) != scene.error_ok():
        return 1
    let root: scene.NodeRef = scene.draft_node(arena, scene.key(7, 1), scene.ref_none(), scene.text_none(), scene.paint_none(), 1, scene.text_none(), scene.text_none(), 0, false)
    if scene.node_ref_is_none(root) || scene.commit_scene(arena) != scene.error_ok():
        return 2
    let resolved: scene.ResolvedScene = scene.resolved_scene(arena)
    if !scene.resolved_scene_has_record_index(arena, resolved):
        return 3
    let indexed: scene.NodeRef = scene.resolved_node_at(arena, resolved, 0)
    if indexed.slot != root.slot || indexed.epoch != root.epoch || scene.resolved_record_tag_at(arena, resolved, indexed.slot) != scene.tag_node():
        return 4
    if scene.resolved_record_tag_at(arena, resolved, indexed.slot + 1) != 0:
        return 5
    return 42
`
	stdout, exitCode := buildAndRunSurfaceScene(t, src)
	if stdout != "" || exitCode != 42 {
		t.Fatalf("Surface scene record/node offset index mismatch: stdout=%q exit=%d", stdout, exitCode)
	}
}

func TestSurfaceSceneLosslessTextPaintA11yCompilesAndRuns(t *testing.T) {
	t.Parallel()
	src := `module app.main
import lib.core.scene as scene

func main() -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(512)
    var bytes: []u8 = core.make_u8(512)
    var arena: scene.SceneArena = scene.arena_init_for_window(words, bytes, 2)
    if scene.begin_scene(arena) != scene.error_ok():
        return 1

    let title: scene.TextRef = scene.draft_text(arena, "Привіт, Surface 👋")
    let label: scene.TextRef = scene.draft_text(arena, "Відкрити командну палітру")
    let description: scene.TextRef = scene.draft_text(arena, "Показує доступні команди")
    let layer: scene.PaintLayer = scene.paint_layer(3, 17, 34, 51, 238, 14, 2, 19, 4, 7)
    let paint: scene.PaintRef = scene.draft_paint(arena, layer)
    let root: scene.NodeRef = scene.draft_node(
        arena,
        scene.key(41, 99),
        scene.ref_none(),
        title,
        paint,
        7,
        label,
        description,
        13,
        false
    )
    if scene.commit_scene(arena) != scene.error_ok():
        return 2

    let committed_paint: scene.PaintRef = scene.node_paint(arena, root)
    let committed_layer: scene.PaintLayer = scene.paint_layer_at(arena, committed_paint, 0)
    let text_ok: Bool = scene.text_equals(arena, scene.node_text(arena, root), "Привіт, Surface 👋")
    let label_ok: Bool = scene.text_equals(arena, scene.node_a11y_label(arena, root), "Відкрити командну палітру")
    let description_ok: Bool = scene.text_equals(arena, scene.node_a11y_description(arena, root), "Показує доступні команди")
    let paint_ok: Bool = committed_layer.kind == 3 && committed_layer.r == 17 &&
        committed_layer.g == 34 && committed_layer.b == 51 && committed_layer.a == 238 &&
        committed_layer.radius == 14 && committed_layer.width == 2 &&
        committed_layer.blur == 19 && committed_layer.offset_x == 4 &&
        committed_layer.offset_y == 7
    let a11y_ok: Bool = scene.node_a11y_role(arena, root) == 7 &&
        scene.node_a11y_actions(arena, root) == 13 &&
        !scene.node_a11y_hidden(arena, root)
    if scene.ref_valid(arena, root) && text_ok && label_ok && description_ok && paint_ok && a11y_ok:
        return 42
    return 3
`

	stdout, exitCode := buildAndRunSurfaceScene(t, src)
	if stdout != "" {
		t.Fatalf("stdout mismatch: %q", stdout)
	}
	if exitCode != 42 {
		t.Fatalf("exit code mismatch: %d", exitCode)
	}
}

func TestSurfaceSceneRollbackAndFailedCommitPreserveActiveGeneration(t *testing.T) {
	t.Parallel()
	src := `module app.main
import lib.core.scene as scene

func main() -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(512)
    var bytes: []u8 = core.make_u8(256)
    var arena: scene.SceneArena = scene.arena_init_for_window(words, bytes, 3)
    if scene.begin_scene(arena) != scene.error_ok():
        return 1
    let first_text: scene.TextRef = scene.draft_text(arena, "active")
    let first: scene.NodeRef = scene.draft_node(arena, scene.key(1, 1), scene.ref_none(), first_text, scene.paint_none(), 0, scene.text_none(), scene.text_none(), 0, false)
    if scene.commit_scene(arena) != scene.error_ok():
        return 2

    if scene.begin_scene(arena) != scene.error_ok():
        return 3
    let rolled_text: scene.TextRef = scene.draft_text(arena, "rolled back")
    let rolled: scene.NodeRef = scene.draft_node(arena, scene.key(2, 2), scene.ref_none(), rolled_text, scene.paint_none(), 0, scene.text_none(), scene.text_none(), 0, false)
    if scene.rollback_scene(arena) != scene.error_ok():
        return 4
    if !scene.ref_valid(arena, first) || scene.ref_valid(arena, rolled) || !scene.text_equals(arena, scene.node_text(arena, first), "active"):
        return 5

    if scene.begin_scene(arena) != scene.error_ok():
        return 6
    let replacement_text: scene.TextRef = scene.draft_text(arena, "replacement")
    let replacement: scene.NodeRef = scene.draft_node(arena, scene.key(3, 3), scene.ref_none(), replacement_text, scene.paint_none(), 0, scene.text_none(), scene.text_none(), 0, false)
    let duplicate: scene.NodeRef = scene.draft_node(arena, scene.key(3, 3), scene.ref_none(), replacement_text, scene.paint_none(), 0, scene.text_none(), scene.text_none(), 0, false)
    if !scene.node_ref_is_none(duplicate):
        return 7
    if scene.commit_scene(arena) != scene.error_duplicate_key():
        return 8
    if !scene.ref_valid(arena, first) || scene.ref_valid(arena, replacement) || !scene.text_equals(arena, scene.node_text(arena, first), "active"):
        return 9
    if scene.begin_scene(arena) != scene.error_ok():
        return 10
    let fresh_text: scene.TextRef = scene.draft_text(arena, "fresh")
    let fresh: scene.NodeRef = scene.draft_node(arena, scene.key(4, 4), scene.ref_none(), fresh_text, scene.paint_none(), 0, scene.text_none(), scene.text_none(), 0, false)
    if scene.commit_scene(arena) != scene.error_ok():
        return 11
    if scene.ref_valid(arena, rolled) || scene.ref_valid(arena, replacement) || !scene.ref_valid(arena, fresh):
        return 12
    return 42
`

	stdout, exitCode := buildAndRunSurfaceScene(t, src)
	if stdout != "" || exitCode != 42 {
		t.Fatalf("rollback/atomicity mismatch: stdout=%q exit=%d", stdout, exitCode)
	}
}

func TestSurfaceSceneRejectsStaleAndCrossWindowParents(t *testing.T) {
	t.Parallel()
	src := `module app.main
import lib.core.scene as scene

func main() -> Int
uses alloc, mem:
    var words_a: []i32 = core.make_i32(512)
    var bytes_a: []u8 = core.make_u8(128)
    var window_a: scene.SceneArena = scene.arena_init_for_window(words_a, bytes_a, 17)
    if scene.begin_scene(window_a) != scene.error_ok():
        return 1
    let parent_a: scene.NodeRef = scene.draft_node(window_a, scene.key(1, 1), scene.ref_none(), scene.text_none(), scene.paint_none(), 0, scene.text_none(), scene.text_none(), 0, false)
    if scene.commit_scene(window_a) != scene.error_ok():
        return 2

    if scene.begin_scene(window_a) != scene.error_ok():
        return 3
    let stale_child: scene.NodeRef = scene.draft_node(window_a, scene.key(2, 2), parent_a, scene.text_none(), scene.paint_none(), 0, scene.text_none(), scene.text_none(), 0, false)
    if !scene.node_ref_is_none(stale_child) || scene.commit_scene(window_a) != scene.error_invalid_parent():
        return 4

    var words_b: []i32 = core.make_i32(512)
    var bytes_b: []u8 = core.make_u8(128)
    var window_b: scene.SceneArena = scene.arena_init_for_window(words_b, bytes_b, 18)
    if scene.begin_scene(window_b) != scene.error_ok():
        return 5
    let local_b: scene.NodeRef = scene.draft_node(window_b, scene.key(8, 8), scene.ref_none(), scene.text_none(), scene.paint_none(), 0, scene.text_none(), scene.text_none(), 0, false)
    let cross_window: scene.NodeRef = scene.draft_node(window_b, scene.key(9, 9), parent_a, scene.text_none(), scene.paint_none(), 0, scene.text_none(), scene.text_none(), 0, false)
    if scene.node_ref_is_none(local_b) || !scene.node_ref_is_none(cross_window):
        return 6
    if scene.commit_scene(window_b) != scene.error_invalid_parent():
        return 7
    return 42
`

	stdout, exitCode := buildAndRunSurfaceScene(t, src)
	if stdout != "" || exitCode != 42 {
		t.Fatalf("reference isolation mismatch: stdout=%q exit=%d", stdout, exitCode)
	}
}

func TestSurfaceSceneCapacityFailureIsAtomic(t *testing.T) {
	t.Parallel()
	src := `module app.main
import lib.core.scene as scene

func main() -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(80)
    var bytes: []u8 = core.make_u8(32)
    var arena: scene.SceneArena = scene.arena_init_for_window(words, bytes, 4)
    if scene.begin_scene(arena) != scene.error_ok():
        return 1
    let active_text: scene.TextRef = scene.draft_text(arena, "kept")
    let active: scene.NodeRef = scene.draft_node(arena, scene.key(1, 1), scene.ref_none(), active_text, scene.paint_none(), 0, scene.text_none(), scene.text_none(), 0, false)
    if scene.commit_scene(arena) != scene.error_ok():
        return 2

    if scene.begin_scene(arena) != scene.error_ok():
        return 3
    let too_large: scene.TextRef = scene.draft_text(arena, "this text exceeds one bank")
    if !scene.text_ref_is_none(too_large):
        return 4
    if scene.commit_scene(arena) != scene.error_capacity():
        return 5
    if !scene.ref_valid(arena, active) || !scene.text_equals(arena, scene.node_text(arena, active), "kept"):
        return 6
    return 42
`

	stdout, exitCode := buildAndRunSurfaceScene(t, src)
	if stdout != "" || exitCode != 42 {
		t.Fatalf("capacity atomicity mismatch: stdout=%q exit=%d", stdout, exitCode)
	}
}

func TestSurfaceSceneResolvedRecordsRoundTripAndSerializeDeterministically(t *testing.T) {
	t.Parallel()
	src := `module app.main
import lib.core.scene as scene

func build_scene(arena: inout scene.SceneArena) -> scene.NodeRef
uses alloc, mem:
    if scene.begin_scene(arena) != scene.error_ok():
        return scene.ref_none()
    let content: scene.TextRef = scene.draft_text(arena, "Привіт, Surface 👋")
    let label: scene.TextRef = scene.draft_text(arena, "Канонічна кнопка")
    let description: scene.TextRef = scene.draft_text(arena, "Точний lossless запис")
    let value: scene.TextRef = scene.draft_text(arena, "Увімкнено")
    let language: scene.TextRef = scene.draft_text(arena, "uk-UA")
    let base_text_style: scene.TextStyleProps = scene.text_style_props(3, 18 * 64, 650, 100, 1, 287454207, 2, 24 * 64, 1, language, 5, 9)
    let text_style: scene.TextStyleRef = scene.draft_text_style(arena, scene.text_style_scale_16_16(base_text_style, 2 * 65536))
    let paint: scene.PaintRef = scene.draft_paint_style(arena, scene.paint_layer(4, 11, 22, 33, 244, 14, 3, 17, -4, 9), scene.corner_radii(6, 10, 14, 18), scene.gradient_props(2, 0, 0, 6400, 3200, 287454020, 0, 1432778632, 65536, 1), scene.shadow_props(16909060, 5, 7, 19, 3, 2, 224))
    let layout: scene.LayoutRef = scene.draft_layout(arena, scene.layout_props(3, 64, 128, 2048, 512, 320, 192, 4096, 2048, 37))
    let interaction: scene.InteractionRef = scene.draft_interaction(arena, scene.interaction_props(101, 102, 103, 104, 7, 29, 5, 2, 3, 4))
    let state: scene.StateRef = scene.draft_state(arena, scene.state_props(12, 91, 1234, 5678, 1, 0, 1, 0))
    let motion: scene.MotionRef = scene.draft_motion(arena, scene.motion_props(180, 20, 6, 13, -32, 48, 64, 72, 0, 255))
    var asset_hash: []i32 = core.make_i32(8)
    asset_hash[0] = 1985229328
    asset_hash[1] = 19088743
    asset_hash[2] = 305419896
    asset_hash[3] = 591751049
    asset_hash[4] = 878082202
    asset_hash[5] = 1164413355
    asset_hash[6] = 1450744508
    asset_hash[7] = 1737075661
    let asset: scene.AssetRef = scene.draft_asset(arena, scene.asset_props(3, asset_hash, 96, 96, 5, 8192, 2))
    asset_hash[0] = 0
    asset_hash[7] = 0
    let label_node: scene.NodeRef = scene.draft_node(arena, scene.key(111, 222), scene.ref_none(), label, scene.paint_none(), 2, label, scene.text_none(), 0, false)
    let accessibility: scene.AccessibilityRef = scene.draft_accessibility(arena, 7, label, description, value, scene.key(111, 222), scene.key(111, 222), 31, false, 4, 9)
    let node: scene.NodeRef = scene.draft_node_styled_accessible(arena, scene.key(79225, 149120), label_node, content, paint, layout, interaction, state, motion, asset, text_style, accessibility)
    if scene.commit_scene(arena) != scene.error_ok():
        return scene.ref_none()
    return node

func main() -> Int
uses alloc, mem:
    var words_a: []i32 = core.make_i32(2048)
    var text_a: []u8 = core.make_u8(1024)
    var arena_a: scene.SceneArena = scene.arena_init_for_window(words_a, text_a, 23)
    let node_a: scene.NodeRef = build_scene(arena_a)
    if !scene.ref_valid(arena_a, node_a):
        return 1

    let layout: scene.LayoutProps = scene.layout_at(arena_a, scene.node_layout(arena_a, node_a))
    let interaction: scene.InteractionProps = scene.interaction_at(arena_a, scene.node_interaction(arena_a, node_a))
    let state: scene.StateProps = scene.state_at(arena_a, scene.node_state(arena_a, node_a))
    let motion: scene.MotionProps = scene.motion_at(arena_a, scene.node_motion(arena_a, node_a))
    let text_style: scene.TextStyleProps = scene.text_style_at(arena_a, scene.node_text_style(arena_a, node_a))
    var asset_hash: []i32 = core.make_i32(8)
    let asset: scene.AssetProps = scene.asset_at(arena_a, scene.node_asset(arena_a, node_a), asset_hash)
    let paint_ref: scene.PaintRef = scene.node_paint(arena_a, node_a)
    let radii: scene.CornerRadii = scene.paint_corner_radii(arena_a, paint_ref)
    let gradient: scene.GradientProps = scene.paint_gradient(arena_a, paint_ref)
    let shadow: scene.ShadowProps = scene.paint_shadow(arena_a, paint_ref)
    let labelled_by: scene.Key = scene.node_a11y_labelled_by(arena_a, node_a)
    let described_by: scene.Key = scene.node_a11y_described_by(arena_a, node_a)
    let layout_ok: Bool = layout.mode == 3 && layout.x == 64 && layout.y == 128 && layout.w == 2048 && layout.h == 512 && layout.min_w == 320 && layout.min_h == 192 && layout.max_w == 4096 && layout.max_h == 2048 && layout.flags == 37
    let interaction_ok: Bool = interaction.pointer_action == 101 && interaction.key_action == 102 && interaction.text_action == 103 && interaction.submit_action == 104 && interaction.cursor == 7 && interaction.flags == 29 && interaction.tab_index == 5 && interaction.capture == 2 && interaction.propagation == 3 && interaction.default_handling == 4
    let state_ok: Bool = state.variant == 12 && state.flags == 91 && state.revision_hi == 1234 && state.revision_lo == 5678 && state.selected == 1 && state.disabled == 0 && state.error == 1 && state.loading == 0
    let motion_ok: Bool = motion.duration_ms == 180 && motion.delay_ms == 20 && motion.easing == 6 && motion.flags == 13 && motion.translate_x == -32 && motion.translate_y == 48 && motion.scale_x == 64 && motion.scale_y == 72 && motion.opacity_from == 0 && motion.opacity_to == 255
    let text_style_ok: Bool = text_style.font_stack == 3 && text_style.size_26_6 == 36 * 64 && text_style.weight == 650 && text_style.stretch == 100 && text_style.slant == 1 && text_style.color_rgba == 287454207 && text_style.letter_spacing_26_6 == 4 && text_style.line_height_26_6 == 48 * 64 && text_style.direction == 1 && scene.text_equals(arena_a, text_style.language, "uk-UA") && text_style.feature_bits == 5 && text_style.flags == 9
    let asset_ok: Bool = asset.kind == 3 && scene.asset_hash_word(asset, 0) == 1985229328 && scene.asset_hash_word(asset, 1) == 19088743 && scene.asset_hash_word(asset, 2) == 305419896 && scene.asset_hash_word(asset, 3) == 591751049 && scene.asset_hash_word(asset, 4) == 878082202 && scene.asset_hash_word(asset, 5) == 1164413355 && scene.asset_hash_word(asset, 6) == 1450744508 && scene.asset_hash_word(asset, 7) == 1737075661 && asset.width == 96 && asset.height == 96 && asset.flags == 5 && asset.byte_len == 8192 && asset.content_type == 2
    let radii_ok: Bool = radii.top_left == 6 && radii.top_right == 10 && radii.bottom_right == 14 && radii.bottom_left == 18
    let gradient_ok: Bool = gradient.kind == 2 && gradient.x0 == 0 && gradient.y0 == 0 && gradient.x1 == 6400 && gradient.y1 == 3200 && gradient.stop0_rgba == 287454020 && gradient.stop0_pos == 0 && gradient.stop1_rgba == 1432778632 && gradient.stop1_pos == 65536 && gradient.spread == 1
    let shadow_ok: Bool = shadow.rgba == 16909060 && shadow.offset_x == 5 && shadow.offset_y == 7 && shadow.blur == 19 && shadow.spread == 3 && shadow.flags == 2 && shadow.opacity == 224
    let a11y_ok: Bool = scene.node_a11y_role(arena_a, node_a) == 7 && scene.text_equals(arena_a, scene.node_a11y_value(arena_a, node_a), "Увімкнено") && labelled_by.hi == 111 && labelled_by.lo == 222 && described_by.hi == 111 && described_by.lo == 222 && scene.node_a11y_actions(arena_a, node_a) == 31 && scene.node_a11y_focus_order(arena_a, node_a) == 4 && scene.node_a11y_reading_order(arena_a, node_a) == 9
    if !layout_ok || !interaction_ok || !state_ok || !motion_ok || !text_style_ok || !asset_ok || !radii_ok || !gradient_ok || !shadow_ok || !a11y_ok:
        return 2

    var words_b: []i32 = core.make_i32(2048)
    var text_b: []u8 = core.make_u8(1024)
    var arena_b: scene.SceneArena = scene.arena_init_for_window(words_b, text_b, 24)
    let node_b: scene.NodeRef = build_scene(arena_b)
    if !scene.ref_valid(arena_b, node_b):
        return 3

    var serialized_words_a: []i32 = core.make_i32(1024)
    var serialized_words_b: []i32 = core.make_i32(1024)
    var serialized_text_a: []u8 = core.make_u8(512)
    var serialized_text_b: []u8 = core.make_u8(512)
    let word_count_a: Int = scene.copy_canonical_words(arena_a, serialized_words_a)
    let word_count_b: Int = scene.copy_canonical_words(arena_b, serialized_words_b)
    let text_count_a: Int = scene.copy_active_text(arena_a, serialized_text_a)
    let text_count_b: Int = scene.copy_active_text(arena_b, serialized_text_b)
    if word_count_a <= 0 || word_count_a != word_count_b || text_count_a <= 0 || text_count_a != text_count_b:
        return 4
    var index: Int = 0
    while index < word_count_a:
        if serialized_words_a[index] != serialized_words_b[index]:
            return 5
        index = index + 1
    index = 0
    while index < text_count_a:
        if serialized_text_a[index] != serialized_text_b[index]:
            return 6
        index = index + 1
    if !scene.text_equals(arena_a, scene.node_text(arena_a, node_a), "Привіт, Surface 👋"):
        return 7
    return 42
`

	stdout, exitCode := buildAndRunSurfaceScene(t, src)
	if stdout != "" || exitCode != 42 {
		t.Fatalf("resolved scene round-trip mismatch: stdout=%q exit=%d", stdout, exitCode)
	}
}

func TestSurfaceSceneUsesOneTopologyForLookupHitTestAndAccessibility(t *testing.T) {
	t.Parallel()
	src := `module app.main
import lib.core.scene as scene

func fixed_box(values: inout []i32, mode: Int, x: Int, y: Int, width: Int, height: Int) -> scene.LayoutConstraints
uses mem:
    return scene.layout_constraints(
        values, mode, x, y,
        scene.layout_size_fixed(), scene.layout_size_fixed(), width, height,
        0, 0, 0, 0, 0, 0,
        0, 0, 0, 0, 0, 0, 0, 0,
        0, 0, 0,
        scene.layout_align_start(), scene.layout_align_start(), scene.layout_justify_start(), scene.layout_wrap_none(),
        scene.layout_overflow_clip(), scene.layout_overflow_clip(),
        0, 0, 0, 1, 1, 0, 0, 1, 1,
        scene.layout_dock_none(), 0, 0, 0
    )

func main() -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(2048)
    var bytes: []u8 = core.make_u8(512)
    var root_words: []i32 = core.make_i32(scene.layout_constraints_word_count())
    var first_words: []i32 = core.make_i32(scene.layout_constraints_word_count())
    var top_words: []i32 = core.make_i32(scene.layout_constraints_word_count())
    var arena: scene.SceneArena = scene.arena_init_for_window(words, bytes, 31)
    if scene.begin_scene(arena) != scene.error_ok():
        return 1

    let root_layout: scene.LayoutRef = scene.draft_layout_constraints(arena, fixed_box(root_words, scene.layout_mode_overlay(), 0, 0, 6400, 6400))
    let root: scene.NodeRef = scene.draft_node_resolved(arena, scene.key(1, 10), scene.ref_none(), scene.text_none(), scene.paint_none(), root_layout, scene.interaction_none(), scene.state_none(), scene.motion_none(), scene.asset_none(), 6, scene.text_none(), scene.text_none(), 0, false)
    let first_label: scene.TextRef = scene.draft_text(arena, "Перший")
    let first_layout: scene.LayoutRef = scene.draft_layout_constraints(arena, fixed_box(first_words, scene.layout_mode_absolute(), 640, 640, 3840, 3840))
    let first: scene.NodeRef = scene.draft_node_resolved(arena, scene.key(2, 20), root, first_label, scene.paint_none(), first_layout, scene.interaction_none(), scene.state_none(), scene.motion_none(), scene.asset_none(), 1, first_label, scene.text_none(), 1, false)
    let top_label: scene.TextRef = scene.draft_text(arena, "Верхній")
    let top_layout: scene.LayoutRef = scene.draft_layout_constraints(arena, fixed_box(top_words, scene.layout_mode_absolute(), 1280, 1280, 2560, 2560))
    let top: scene.NodeRef = scene.draft_node_resolved(arena, scene.key(3, 30), root, top_label, scene.paint_none(), top_layout, scene.interaction_none(), scene.state_none(), scene.motion_none(), scene.asset_none(), 1, top_label, scene.text_none(), 1, false)
    if scene.commit_scene(arena) != scene.error_ok():
        return 2

    if scene.scene_node_count(arena) != 3:
        return 3
    let resolved: scene.ResolvedScene = scene.resolved_scene(arena)
    if scene.resolved_scene_epoch(resolved) <= 0 || scene.resolved_node_count(arena, resolved) != 3 || !scene.resolved_ref_valid(arena, resolved, top):
        return 8
    let found: scene.NodeRef = scene.find_key(arena, scene.key(3, 30))
    var layout_entries: []i32 = core.make_i32(60)
    var layout_index: []i32 = core.make_i32(16)
    var layout_dirty: []i32 = core.make_i32(8)
    var measure_words: []i32 = core.make_i32(4)
    var cache: scene.LayoutCache = scene.layout_cache_init(layout_entries, layout_index, layout_dirty)
    let intrinsic: scene.IntrinsicMeasurements = scene.intrinsic_measurements(measure_words, 0)
    if scene.layout_cache_bind(cache, arena, resolved) != scene.error_ok() || scene.layout_cache_compute(cache, arena, resolved, 6400, 6400, intrinsic) != scene.error_ok():
        return 16
    let hit: scene.NodeRef = scene.layout_hit_test(arena, resolved, cache, 1600, 1600)
    let parent: scene.NodeRef = scene.node_parent(arena, hit)
    let found_key: scene.Key = scene.node_key(arena, found)
    let hit_key: scene.Key = scene.node_key(arena, hit)
    let parent_key: scene.Key = scene.node_key(arena, parent)
    let first_key: scene.Key = scene.node_key(arena, scene.node_at(arena, 1))
    if found_key.hi != 3 || found_key.lo != 30 || hit_key.hi != 3 || hit_key.lo != 30:
        return 4
    if parent_key.hi != 1 || parent_key.lo != 10 || first_key.hi != 2 || first_key.lo != 20:
        return 5
    if !scene.text_equals(arena, scene.node_a11y_label(arena, hit), "Верхній") || scene.node_a11y_role(arena, hit) != 1:
        return 6
    if !scene.ref_valid(arena, first) || !scene.ref_valid(arena, top):
        return 7
    let forged: scene.ResolvedScene = scene.ResolvedScene(epoch: resolved.epoch, bank: 2, words_len: resolved.words_len)
    if scene.resolved_scene_valid(arena, forged) || scene.resolved_ref_valid(arena, forged, top):
        return 9
    if scene.begin_scene(arena) != scene.error_ok():
        return 10
    let second: scene.NodeRef = scene.draft_node(arena, scene.key(4, 40), scene.ref_none(), scene.text_none(), scene.paint_none(), 0, scene.text_none(), scene.text_none(), 0, false)
    if scene.commit_scene(arena) != scene.error_ok() || !scene.ref_valid(arena, second):
        return 11
    if !scene.resolved_scene_valid(arena, resolved) || !scene.resolved_ref_valid(arena, resolved, top):
        return 12
    if scene.begin_scene(arena) != scene.error_ok():
        return 13
    let third: scene.NodeRef = scene.draft_node(arena, scene.key(5, 50), scene.ref_none(), scene.text_none(), scene.paint_none(), 0, scene.text_none(), scene.text_none(), 0, false)
    if scene.commit_scene(arena) != scene.error_ok() || !scene.ref_valid(arena, third):
        return 14
    if scene.resolved_scene_valid(arena, resolved) || scene.resolved_ref_valid(arena, resolved, top):
        return 15
    return 42
`

	stdout, exitCode := buildAndRunSurfaceScene(t, src)
	if stdout != "" || exitCode != 42 {
		t.Fatalf("scene topology mismatch: stdout=%q exit=%d", stdout, exitCode)
	}
}

func TestSurfaceSceneLegacyHitTestIsExplicitlyNonclaim(t *testing.T) {
	t.Parallel()
	src := `module app.main
import lib.core.scene as scene

func main() -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(256)
    var bytes: []u8 = core.make_u8(32)
    var arena: scene.SceneArena = scene.arena_init_for_window(words, bytes, 82)
    if scene.begin_scene(arena) != scene.error_ok():
        return 1
    let layout: scene.LayoutRef = scene.draft_layout(arena, scene.layout_props(1, 0, 0, 640, 640, 0, 0, 640, 640, 0))
    let root: scene.NodeRef = scene.draft_node_resolved(arena, scene.key(1, 1), scene.ref_none(), scene.text_none(), scene.paint_none(), layout, scene.interaction_none(), scene.state_none(), scene.motion_none(), scene.asset_none(), 0, scene.text_none(), scene.text_none(), 0, false)
    if scene.node_ref_is_none(root) || scene.commit_scene(arena) != scene.error_ok():
        return 2
    let hit: scene.NodeRef = scene.legacy_hit_test_nonclaim(arena, 64, 64)
    let hit_key: scene.Key = scene.node_key(arena, hit)
    if hit_key.hi == 1 && hit_key.lo == 1:
        return 42
    return 3
`

	stdout, exitCode := buildAndRunSurfaceScene(t, src)
	if stdout != "" || exitCode != 42 {
		t.Fatalf("legacy hit-test boundary mismatch: stdout=%q exit=%d", stdout, exitCode)
	}
}

func TestSurfaceSceneRejectsInvalidUTF8WithoutReplacingActiveScene(t *testing.T) {
	t.Parallel()
	src := `module app.main
import lib.core.scene as scene

func main() -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(256)
    var text: []u8 = core.make_u8(128)
    var arena: scene.SceneArena = scene.arena_init_for_window(words, text, 5)
    if scene.begin_scene(arena) != scene.error_ok():
        return 1
    let valid_text: scene.TextRef = scene.draft_text(arena, "valid")
    let active: scene.NodeRef = scene.draft_node(arena, scene.key(1, 1), scene.ref_none(), valid_text, scene.paint_none(), 0, scene.text_none(), scene.text_none(), 0, false)
    if scene.commit_scene(arena) != scene.error_ok():
        return 2

    var invalid: []u8 = core.make_u8(2)
    invalid[0] = 195
    invalid[1] = 40
    if scene.begin_scene(arena) != scene.error_ok():
        return 3
    let rejected: scene.TextRef = scene.draft_text_bytes(arena, invalid)
    if !scene.text_ref_is_none(rejected) || scene.commit_scene(arena) != scene.error_invalid_utf8():
        return 4
    if !scene.ref_valid(arena, active) || !scene.text_equals(arena, scene.node_text(arena, active), "valid"):
        return 5
    if scene.text_equals(arena, scene.text_none(), "x"):
        return 6
    return 42
`

	stdout, exitCode := buildAndRunSurfaceScene(t, src)
	if stdout != "" || exitCode != 42 {
		t.Fatalf("invalid UTF-8 behavior mismatch: stdout=%q exit=%d", stdout, exitCode)
	}
}

func TestSurfaceSceneEpochOverflowFailsBeforeDraftMutation(t *testing.T) {
	t.Parallel()
	src := `module app.main
import lib.core.scene as scene

func main() -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(128)
    var bytes: []u8 = core.make_u8(64)
    var arena: scene.SceneArena = scene.arena_init_for_window(words, bytes, 1)
    arena.epoch = scene.epoch_window_stride() * 2 - 1
    if scene.begin_scene(arena) != scene.error_epoch_overflow():
        return 1
    if arena.draft_error != -1 || scene.scene_node_count(arena) != 0:
        return 2
    var invalid_words: []i32 = core.make_i32(128)
    var invalid_bytes: []u8 = core.make_u8(64)
    var invalid: scene.SceneArena = scene.arena_init_for_window(invalid_words, invalid_bytes, 0)
    if scene.begin_scene(invalid) != scene.error_invalid():
        return 3
    return 42
`

	stdout, exitCode := buildAndRunSurfaceScene(t, src)
	if stdout != "" || exitCode != 42 {
		t.Fatalf("epoch overflow mismatch: stdout=%q exit=%d", stdout, exitCode)
	}
}

func TestSurfaceApplicationAndWindowRuntimeOwnLifecycleAndTypedActions(t *testing.T) {
	t.Parallel()
	src := `module app.main
import lib.core.scene as scene

func main() -> Int
uses alloc, mem:
    var window_slots: []i32 = core.make_i32(4)
    var dispatcher: []i32 = core.make_i32(16)
    var caches: []i32 = core.make_i32(32)
    var app: scene.ApplicationRuntime = scene.application_init(window_slots, dispatcher, caches)
    if scene.application_register_window(app, 41) != scene.error_ok() || scene.application_register_window(app, 42) != scene.error_ok():
        return 1
    if scene.application_register_window(app, 41) != scene.error_duplicate_key() || scene.application_window_count(app) != 2:
        return 2
    if scene.application_dispatch(app, 42, scene.action_id(7, 9), 123) != scene.error_ok():
        return 3
    let queued: scene.QueuedAction = scene.application_action_at(app, 0)
    if queued.window_id != 42 || queued.action.hi != 7 || queued.action.lo != 9 || queued.payload != 123:
        return 4
    let batch_count: Int = scene.application_begin_action_batch(app)
    if batch_count != 1:
        return 8
    if scene.application_dispatch(app, 41, scene.action_id(8, 10), 456) != scene.error_ok():
        return 9
    if scene.application_finish_action_batch(app, batch_count) != scene.error_ok() || scene.application_action_count(app) != 1:
        return 11
    let reused: scene.QueuedAction = scene.application_action_at(app, 0)
    if reused.window_id != 41 || reused.action.hi != 8 || reused.action.lo != 10 || reused.payload != 456:
        return 10

    var words: []i32 = core.make_i32(256)
    var bytes: []u8 = core.make_u8(128)
    var window: scene.WindowRuntime = scene.window_init(words, bytes, 42)
    if scene.window_begin_scene(window) != scene.error_ok():
        return 5
    let content: scene.TextRef = scene.window_draft_text(window, "owned")
    let node: scene.NodeRef = scene.window_draft_node(window, scene.key(1, 2), scene.ref_none(), content, scene.paint_none(), 6, content, scene.text_none(), 0, false)
    if scene.window_commit_scene(window) != scene.error_ok():
        return 6
    if !scene.window_ref_valid(window, node) || scene.window_id(window) != 42 || scene.window_node_count(window) != 1:
        return 7
    return 42
`

	stdout, exitCode := buildAndRunSurfaceScene(t, src)
	if stdout != "" || exitCode != 42 {
		t.Fatalf("application/window runtime mismatch: stdout=%q exit=%d", stdout, exitCode)
	}
}

func TestSurfaceWindowRuntimeOwnsValidatedViewportAndTextScale(t *testing.T) {
	t.Parallel()
	src := `module app.main
import lib.core.scene as scene

func main() -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(512)
    var bytes: []u8 = core.make_u8(128)
    var window: scene.WindowRuntime = scene.window_init(words, bytes, 42)
    if scene.window_width_26_6(window) != 800 * 64 || scene.window_height_26_6(window) != 600 * 64 || scene.window_scale_26_6(window) != 64 || scene.window_text_scale_16_16(window) != 65536:
        return 1
    if scene.window_set_metrics(window, 320 * 64, 640 * 64, 80, 2 * 65536) != scene.error_ok():
        return 2
    let profile: scene.ResponsiveProfile = scene.window_responsive_profile(window)
    if scene.window_width_26_6(window) != 320 * 64 || scene.window_height_26_6(window) != 640 * 64 || scene.window_scale_26_6(window) != 80 || scene.window_text_scale_16_16(window) != 2 * 65536 || profile.kind != scene.layout_profile_compact() || profile.short_height:
        return 3
    if scene.window_set_metrics(window, 0, 640 * 64, 64, 65536) != scene.error_invalid() || scene.window_width_26_6(window) != 320 * 64:
        return 4
    if scene.window_set_metrics(window, 320 * 64, 640 * 64, 64, 4 * 65536 + 1) != scene.error_invalid() || scene.window_text_scale_16_16(window) != 2 * 65536:
        return 5
    let resize: scene.UiEvent = scene.ui_event(scene.event_kind_resize(), 42, 0, 720 * 64, 540 * 64, 0, 1, 0)
    let scale: scene.UiEvent = scene.ui_event(scene.event_kind_scale(), 42, 150, 80, 0, 0, 2, 0)
    if scene.window_apply_host_metrics(window, resize) != scene.error_ok() || scene.window_width_26_6(window) != 720 * 64 || scene.window_height_26_6(window) != 540 * 64:
        return 6
    if scene.window_apply_host_metrics(window, scale) != scene.error_ok() || scene.window_scale_26_6(window) != 80 || scene.window_text_scale_16_16(window) != 2 * 65536:
        return 7
    let foreign: scene.UiEvent = scene.ui_event(scene.event_kind_resize(), 43, 0, 800 * 64, 600 * 64, 0, 3, 0)
    if scene.window_apply_host_metrics(window, foreign) != scene.error_invalid() || scene.window_width_26_6(window) != 720 * 64:
        return 8
    return 42
`
	stdout, exitCode := buildAndRunSurfaceScene(t, src)
	if stdout != "" || exitCode != 42 {
		t.Fatalf("window metrics contract mismatch: stdout=%q exit=%d", stdout, exitCode)
	}
}

func TestSurfaceSceneCommitRevalidatesCorruptedKeysAndParents(t *testing.T) {
	t.Parallel()
	src := `module app.main
import lib.core.scene as scene

func main() -> Int
uses alloc, mem:
    var duplicate_words: []i32 = core.make_i32(512)
    var duplicate_text: []u8 = core.make_u8(128)
    var duplicate_arena: scene.SceneArena = scene.arena_init_for_window(duplicate_words, duplicate_text, 60)
    if scene.begin_scene(duplicate_arena) != scene.error_ok():
        return 1
    let duplicate_root: scene.NodeRef = scene.draft_node(duplicate_arena, scene.key(1, 1), scene.ref_none(), scene.text_none(), scene.paint_none(), 0, scene.text_none(), scene.text_none(), 0, false)
    let duplicate_child: scene.NodeRef = scene.draft_node(duplicate_arena, scene.key(2, 2), duplicate_root, scene.text_none(), scene.paint_none(), 0, scene.text_none(), scene.text_none(), 0, false)
    let _duplicate_hi: Int = scene.draft_put(duplicate_arena, duplicate_child.slot + 1, 1)
    let _duplicate_lo: Int = scene.draft_put(duplicate_arena, duplicate_child.slot + 2, 1)
    if scene.commit_scene(duplicate_arena) != scene.error_duplicate_key():
        return 2

    var parent_words: []i32 = core.make_i32(512)
    var parent_text: []u8 = core.make_u8(128)
    var parent_arena: scene.SceneArena = scene.arena_init_for_window(parent_words, parent_text, 61)
    if scene.begin_scene(parent_arena) != scene.error_ok():
        return 3
    let tag_payload: scene.PaintRef = scene.draft_paint(parent_arena, scene.paint_layer(scene.tag_node(), 0, 0, 0, 0, 0, 0, 0, 0, 0))
    let parent_root: scene.NodeRef = scene.draft_node(parent_arena, scene.key(3, 3), scene.ref_none(), scene.text_none(), scene.paint_none(), 0, scene.text_none(), scene.text_none(), 0, false)
    let corrupted_child: scene.NodeRef = scene.draft_node(parent_arena, scene.key(4, 4), parent_root, scene.text_none(), scene.paint_none(), 0, scene.text_none(), scene.text_none(), 0, false)
    let _parent_slot: Int = scene.draft_put(parent_arena, corrupted_child.slot + 3, tag_payload.slot + 2)
    let _parent_epoch: Int = scene.draft_put(parent_arena, corrupted_child.slot + 4, corrupted_child.epoch)
    if scene.commit_scene(parent_arena) != scene.error_invalid_parent():
        return 4
    var ref_words: []i32 = core.make_i32(512)
    var ref_text: []u8 = core.make_u8(128)
    var ref_arena: scene.SceneArena = scene.arena_init_for_window(ref_words, ref_text, 62)
    if scene.begin_scene(ref_arena) != scene.error_ok():
        return 5
    let text_tag_payload: scene.PaintRef = scene.draft_paint(ref_arena, scene.paint_layer(scene.tag_text(), 0, 0, 0, 0, 0, 0, 0, 0, 0))
    let corrupted_text_node: scene.NodeRef = scene.draft_node(ref_arena, scene.key(5, 5), scene.ref_none(), scene.text_none(), scene.paint_none(), 0, scene.text_none(), scene.text_none(), 0, false)
    let _content_slot: Int = scene.draft_put(ref_arena, corrupted_text_node.slot + 5, text_tag_payload.slot + 2)
    if scene.commit_scene(ref_arena) != scene.error_invalid():
        return 6
    return 42
`

	stdout, exitCode := buildAndRunSurfaceScene(t, src)
	if stdout != "" || exitCode != 42 {
		t.Fatalf("authoritative commit validation mismatch: stdout=%q exit=%d", stdout, exitCode)
	}
}
