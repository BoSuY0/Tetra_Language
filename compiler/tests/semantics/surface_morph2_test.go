package compiler_test

import "testing"

func TestSurfaceMorph2TypedTokenResolutionOrderAndPrecisionConstants(t *testing.T) {
	t.Parallel()
	src := `module app.main
import lib.core.morph as morph

func main() -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(160)
    var table: morph.TokenTable = morph.token_table(words)
    let first: morph.TokenID = morph.TokenID(value: 900)
    let second: morph.TokenID = morph.TokenID(value: 901)
    if morph.token_table_add(table, first, morph.token_stage_base(), 0, morph.token_length_value(1)) != morph.token_status_ok():
        return 1
    if morph.token_table_add(table, first, morph.token_stage_theme(), morph.theme_graphite_id(), morph.token_length_value(2)) != morph.token_status_ok():
        return 2
    if morph.token_table_add(table, first, morph.token_stage_contrast(), morph.contrast_high_id(), morph.token_length_value(3)) != morph.token_status_ok():
        return 3
    if morph.token_table_add(table, first, morph.token_stage_density(), morph.density_compact_id(), morph.token_length_value(4)) != morph.token_status_ok():
        return 4
    if morph.token_table_add(table, first, morph.token_stage_variant(), 7, morph.token_length_value(5)) != morph.token_status_ok():
        return 5
    if morph.token_table_add(table, first, morph.token_stage_state(), morph.state_pressed_id(), morph.token_length_value(6)) != morph.token_status_ok():
        return 6
    if morph.token_table_add(table, first, morph.token_stage_local(), 0, morph.token_length_value(7)) != morph.token_status_ok():
        return 7
    if morph.token_table_add(table, first, morph.token_stage_local(), 0, morph.token_length_value(8)) != morph.token_status_duplicate():
        return 8
    let _base: Int = morph.token_table_add(table, second, morph.token_stage_base(), 0, morph.token_length_value(10))
    let _theme: Int = morph.token_table_add(table, second, morph.token_stage_theme(), morph.theme_graphite_id(), morph.token_length_value(20))
    let _state: Int = morph.token_table_add(table, second, morph.token_stage_state(), morph.state_pressed_id(), morph.token_length_value(60))
    if morph.token_table_seal(table) != morph.token_status_ok():
        return 9
    let context: morph.TokenContext = morph.token_context(morph.theme_graphite_id(), morph.contrast_high_id(), morph.density_compact_id(), 7, morph.state_pressed_id())
    let local: morph.TokenResolveResult = morph.token_resolve(table, first, context)
    let state: morph.TokenResolveResult = morph.token_resolve(table, second, context)
    if local.status != morph.token_status_ok() || local.stage != morph.token_stage_local() || local.value.a != 7:
        return 10
    if state.status != morph.token_status_ok() || state.stage != morph.token_stage_state() || state.value.a != 60:
        return 11

    var precision_words: []i32 = core.make_i32(morph.precision_token_word_count())
    let precision: morph.TokenTable = morph.precision_token_table(precision_words)
    let high_dark: morph.TokenContext = morph.token_context(morph.theme_graphite_id(), morph.contrast_high_id(), morph.density_normal_id(), 0, morph.state_default_id())
    let canvas: morph.TokenResolveResult = morph.token_resolve(precision, morph.token_id_surface_canvas(), high_dark)
    let control: morph.TokenResolveResult = morph.token_resolve(precision, morph.token_id_control_height(), high_dark)
    let radius_none: morph.TokenResolveResult = morph.token_resolve(precision, morph.token_id_radius_none(), high_dark)
    let radius_small: morph.TokenResolveResult = morph.token_resolve(precision, morph.token_id_radius_small(), high_dark)
    let radius_medium: morph.TokenResolveResult = morph.token_resolve(precision, morph.token_id_radius_medium(), high_dark)
    let radius_large: morph.TokenResolveResult = morph.token_resolve(precision, morph.token_id_radius_large(), high_dark)
    let motion_fast: morph.TokenResolveResult = morph.token_resolve(precision, morph.token_id_motion_fast(), high_dark)
    let motion_normal: morph.TokenResolveResult = morph.token_resolve(precision, morph.token_id_motion_normal(), high_dark)
    let motion_slow: morph.TokenResolveResult = morph.token_resolve(precision, morph.token_id_motion_slow(), high_dark)
    if canvas.stage != morph.token_stage_contrast() || canvas.value.a != 0 || canvas.value.d != 255:
        return 12
    if control.value.a != 32 * 64 || radius_none.value.a != 0 || radius_small.value.a != 6 * 64 || radius_medium.value.a != 10 * 64 || radius_large.value.a != 14 * 64:
        return 13
    if motion_fast.value.a != 90 || motion_normal.value.a != 160 || motion_slow.value.a != 240:
        return 14
    return 42
`
	stdout, exitCode := buildAndRunSurfaceScene(t, src)
	if stdout != "" || exitCode != 42 {
		t.Fatalf("Morph 2 typed token resolution mismatch: stdout=%q exit=%d", stdout, exitCode)
	}
}

func TestSurfaceMorph2RecipeDraftsCanonicalInteractiveSceneNode(t *testing.T) {
	t.Parallel()
	src := `module app.main
import lib.core.morph as morph
import lib.core.scene as scene

func main() -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(4096)
    var bytes: []u8 = core.make_u8(256)
    var token_words: []i32 = core.make_i32(morph.precision_token_word_count())
    var layout_words: []i32 = core.make_i32(scene.layout_constraints_word_count())
    var arena: scene.SceneArena = scene.arena_init_for_window(words, bytes, 95)
    let tokens: morph.TokenTable = morph.precision_token_table(token_words)
    let context: morph.TokenContext = morph.token_context_scaled(morph.theme_graphite_id(), morph.contrast_standard_id(), morph.density_normal_id(), 0, morph.state_pressed_id(), 2 * 65536)
    if scene.begin_scene(arena) != scene.error_ok():
        return 1
    let label: scene.TextRef = scene.draft_text(arena, "Зібрати проєкт")
    let constraints: scene.LayoutConstraints = morph.recipe_layout(tokens, context, morph.recipe_kind_button(), 320 * 64, 0, layout_words)
    let layout: scene.LayoutRef = scene.draft_layout_constraints(arena, constraints)
    let spec: morph.MorphRecipeSpec = morph.MorphRecipeSpec(key: scene.key(7, 9), parent: scene.ref_none(), content: label, layout: layout, kind: morph.recipe_kind_button(), action: 77, state: morph.state_pressed_id(), width: 320 * 64, height: 0, flags: 0)
    let node: scene.NodeRef = morph.recipe_draft(arena, tokens, context, spec)
    let shell_spec: morph.MorphRecipeSpec = morph.MorphRecipeSpec(key: scene.key(8, 9), parent: node, content: label, layout: layout, kind: morph.recipe_kind_shell(), action: 0, state: morph.state_default_id(), width: 320 * 64, height: 0, flags: 0)
    let shell: scene.NodeRef = morph.recipe_draft(arena, tokens, context, shell_spec)
    let tab_spec: morph.MorphRecipeSpec = morph.MorphRecipeSpec(key: scene.key(9, 9), parent: shell, content: label, layout: layout, kind: morph.recipe_kind_tabs(), action: 77, state: morph.state_selected_id(), width: 320 * 64, height: 0, flags: 0)
    let tab: scene.NodeRef = morph.recipe_draft(arena, tokens, context, tab_spec)
    if scene.node_ref_is_none(node):
        return 2
    if scene.node_ref_is_none(shell):
        return 20
    if scene.node_ref_is_none(tab):
        return 22
    if scene.commit_scene(arena) != scene.error_ok():
        return 21
    let interaction: scene.InteractionProps = scene.interaction_at(arena, scene.node_interaction(arena, node))
    let state: scene.StateProps = scene.state_at(arena, scene.node_state(arena, node))
    let motion: scene.MotionProps = scene.motion_at(arena, scene.node_motion(arena, node))
    let text_style: scene.TextStyleProps = scene.text_style_at(arena, scene.node_text_style(arena, node))
    let paint: scene.PaintLayer = scene.paint_layer_at(arena, scene.node_paint(arena, node), 0)
    let shell_paint: scene.PaintLayer = scene.paint_layer_at(arena, scene.node_paint(arena, shell), 0)
    let tab_paint: scene.PaintLayer = scene.paint_layer_at(arena, scene.node_paint(arena, tab), 0)
    var copied_layout: []i32 = core.make_i32(scene.layout_constraints_word_count())
    if scene.copy_layout_constraints(arena, scene.node_layout(arena, node), copied_layout) != scene.layout_constraints_word_count():
        return 3
    if interaction.pointer_action != 77 || interaction.key_action != 77 || interaction.submit_action != 77:
        return 4
    if state.variant != morph.state_pressed_id() || motion.duration_ms != 160:
        return 5
    if text_style.font_stack != 1 || text_style.size_26_6 != 28 * 64 || text_style.line_height_26_6 != 40 * 64 || text_style.weight != 400 || text_style.color_rgba != scene.display_pack_rgba(238, 241, 247, 255):
        return 9
    if paint.r != 64 || paint.g != 99 || paint.b != 238 || paint.a != 255 || paint.radius != 6 * 64:
        return 6
    if shell_paint.radius != 0:
        return 10
    if tab_paint.r != 31 || tab_paint.g != 39 || tab_paint.b != 63 || tab_paint.radius != 6 * 64:
        return 11
    if copied_layout[3] != scene.layout_size_fixed() || copied_layout[5] != 320 * 64 || copied_layout[6] != 48 * 64:
        return 7
    if scene.node_a11y_role(arena, node) != 7 || scene.node_a11y_actions(arena, node) != 77 || !scene.text_equals(arena, scene.node_a11y_label(arena, node), "Зібрати проєкт"):
        return 8
    return 42
`
	stdout, exitCode := buildAndRunSurfaceScene(t, src)
	if stdout != "" || exitCode != 42 {
		t.Fatalf("Morph 2 canonical recipe mismatch: stdout=%q exit=%d", stdout, exitCode)
	}
}

func TestSurfaceMorph2AllComponentKindsUseSpecificLayoutPolicies(t *testing.T) {
	t.Parallel()
	src := `module app.main
import lib.core.morph as morph
import lib.core.scene as scene

func main() -> Int
uses alloc, mem:
    var token_words: []i32 = core.make_i32(morph.precision_token_word_count())
    var layout_words: []i32 = core.make_i32(scene.layout_constraints_word_count())
    let tokens: morph.TokenTable = morph.precision_token_table(token_words)
    let context: morph.TokenContext = morph.token_context(morph.theme_light_id(), morph.contrast_standard_id(), morph.density_normal_id(), 0, morph.state_default_id())
    var kind: Int = morph.recipe_kind_shell()
    while kind <= morph.recipe_kind_loading():
        let props: scene.LayoutConstraints = morph.recipe_layout(tokens, context, kind, 0, 0, layout_words)
        if !scene.layout_constraints_valid(props):
            return 1
        let mode: Int = scene.layout_constraints_value(props, 0)
        let height_kind: Int = scene.layout_constraints_value(props, 4)
        let height: Int = scene.layout_constraints_value(props, 6)
        let padding: Int = scene.layout_constraints_value(props, 13)
        let z: Int = scene.layout_constraints_value(props, 32)
        if kind == morph.recipe_kind_shell() && (mode != scene.layout_mode_column() || height_kind != scene.layout_size_fill() || padding != 0):
            return 2
        let panel_group: Bool = kind == morph.recipe_kind_panel() || kind == morph.recipe_kind_dialog()
        if panel_group && (mode != scene.layout_mode_column() || height_kind != scene.layout_size_fill()):
            return 3
        let bar_group: Bool = kind == morph.recipe_kind_toolbar() || kind == morph.recipe_kind_tabs()
        if bar_group && (mode != scene.layout_mode_row() || height != 32 * 64):
            return 4
        if kind == morph.recipe_kind_status() && (mode != scene.layout_mode_row() || height != 32 * 64):
            return 5
        if kind == morph.recipe_kind_rail() && (mode != scene.layout_mode_column() || scene.layout_constraints_value(props, 5) != 48 * 64 || height_kind != scene.layout_size_fill()):
            return 6
        let collection_group: Bool = kind == morph.recipe_kind_tree() || kind == morph.recipe_kind_table() || kind == morph.recipe_kind_list()
        if collection_group && (mode != scene.layout_mode_scroll() || scene.layout_constraints_value(props, 29) != scene.layout_overflow_scroll()):
            return 7
        if kind == morph.recipe_kind_menu() && (mode != scene.layout_mode_column() || height_kind != scene.layout_size_fit() || z != 30):
            return 8
        let transient_group: Bool = kind == morph.recipe_kind_tooltip() || kind == morph.recipe_kind_toast()
        if transient_group && (mode != scene.layout_mode_row() || height_kind != scene.layout_size_fit() || z != 40):
            return 9
        if kind == morph.recipe_kind_progress() && (height != 4 * 64 || padding != 0):
            return 10
        let field_group: Bool = kind == morph.recipe_kind_button() || kind == morph.recipe_kind_textbox() || kind == morph.recipe_kind_select()
        if field_group && height != 32 * 64:
            return 11
        kind = kind + 1
    return 42
`
	stdout, exitCode := buildAndRunSurfaceScene(t, src)
	if stdout != "" || exitCode != 42 {
		t.Fatalf("Morph 2 component layout policy mismatch: stdout=%q exit=%d", stdout, exitCode)
	}
}
