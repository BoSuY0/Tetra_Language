package compiler_test

import "testing"

func TestSurfaceMorph2ThemeDensityStateAndReducedMotionSceneMatrix(t *testing.T) {
	t.Parallel()
	src := `module app.main
import lib.core.morph as morph
import lib.core.scene as scene

func main() -> Int
uses alloc, mem:
    var arena_words: []i32 = core.make_i32(65536)
    var arena_bytes: []u8 = core.make_u8(1024)
    var token_words: []i32 = core.make_i32(morph.precision_token_word_count())
    var arena: scene.SceneArena = scene.arena_init_for_window(arena_words, arena_bytes, 98)
    let tokens: morph.TokenTable = morph.precision_token_table(token_words)
    if scene.begin_scene(arena) != scene.error_ok():
        return 1
    let label: scene.TextRef = scene.draft_text(arena, "Дія")
    var root_words: []i32 = core.make_i32(scene.layout_constraints_word_count())
    let root_context: morph.TokenContext = morph.token_context(morph.theme_light_id(), morph.contrast_standard_id(), morph.density_normal_id(), 0, morph.state_default_id())
    let root_constraints: scene.LayoutConstraints = morph.recipe_layout(tokens, root_context, morph.recipe_kind_shell(), 800 * 64, 600 * 64, root_words)
    let root_layout: scene.LayoutRef = scene.draft_layout_constraints(arena, root_constraints)
    let root_spec: morph.MorphRecipeSpec = morph.MorphRecipeSpec(key: scene.key(1, 1), parent: scene.ref_none(), content: label, layout: root_layout, kind: morph.recipe_kind_shell(), action: 0, state: morph.state_default_id(), width: 800 * 64, height: 600 * 64, flags: 0)
    let root: scene.NodeRef = morph.recipe_draft(arena, tokens, root_context, root_spec)
    if scene.node_ref_is_none(root):
        return 2
    var theme: Int = morph.theme_light_id()
    while theme <= morph.theme_graphite_id():
        var contrast: Int = morph.contrast_standard_id()
        while contrast <= morph.contrast_high_id():
            var density: Int = morph.density_compact_id()
            while density <= morph.density_comfortable_id():
                var state: Int = morph.state_default_id()
                while state <= morph.state_loading_id():
                    var layout_words: []i32 = core.make_i32(scene.layout_constraints_word_count())
                    let context: morph.TokenContext = morph.token_context(theme, contrast, density, 0, state)
                    let constraints: scene.LayoutConstraints = morph.recipe_layout(tokens, context, morph.recipe_kind_button(), 120 * 64, 0, layout_words)
                    let layout: scene.LayoutRef = scene.draft_layout_constraints(arena, constraints)
                    let key_hi: Int = theme * 100 + contrast * 10 + density
                    let spec: morph.MorphRecipeSpec = morph.MorphRecipeSpec(key: scene.key(key_hi, state + 1), parent: root, content: label, layout: layout, kind: morph.recipe_kind_button(), action: 77, state: state, width: 120 * 64, height: 0, flags: 0)
                    if scene.node_ref_is_none(morph.recipe_draft(arena, tokens, context, spec)):
                        return 3
                    state = state + 1
                density = density + 1
            contrast = contrast + 1
        theme = theme + 1
    var reduced_words: []i32 = core.make_i32(scene.layout_constraints_word_count())
    let reduced_context: morph.TokenContext = morph.token_context(morph.theme_graphite_id(), morph.contrast_standard_id(), morph.density_normal_id(), 0, morph.state_hover_id())
    let reduced_constraints: scene.LayoutConstraints = morph.recipe_layout(tokens, reduced_context, morph.recipe_kind_button(), 120 * 64, 0, reduced_words)
    let reduced_layout: scene.LayoutRef = scene.draft_layout_constraints(arena, reduced_constraints)
    let reduced_spec: morph.MorphRecipeSpec = morph.MorphRecipeSpec(key: scene.key(999, 1), parent: root, content: label, layout: reduced_layout, kind: morph.recipe_kind_button(), action: 77, state: morph.state_hover_id(), width: 120 * 64, height: 0, flags: morph.recipe_flag_reduced_motion())
    if scene.node_ref_is_none(morph.recipe_draft(arena, tokens, reduced_context, reduced_spec)):
        return 4
    if scene.commit_scene(arena) != scene.error_ok() || scene.scene_node_count(arena) != 98:
        return 5

    var index: Int = 1
    theme = morph.theme_light_id()
    while theme <= morph.theme_graphite_id():
        var verify_contrast: Int = morph.contrast_standard_id()
        while verify_contrast <= morph.contrast_high_id():
            var verify_density: Int = morph.density_compact_id()
            while verify_density <= morph.density_comfortable_id():
                var verify_state: Int = morph.state_default_id()
                while verify_state <= morph.state_loading_id():
                    let node: scene.NodeRef = scene.node_at(arena, index)
                    let paint_ref: scene.PaintRef = scene.node_paint(arena, node)
                    let paint: scene.PaintLayer = scene.paint_layer_at(arena, paint_ref, 0)
                    let shadow: scene.ShadowProps = scene.paint_shadow(arena, paint_ref)
                    let interaction: scene.InteractionProps = scene.interaction_at(arena, scene.node_interaction(arena, node))
                    let semantic_state: scene.StateProps = scene.state_at(arena, scene.node_state(arena, node))
                    let motion: scene.MotionProps = scene.motion_at(arena, scene.node_motion(arena, node))
                    var copied: []i32 = core.make_i32(scene.layout_constraints_word_count())
                    if scene.copy_layout_constraints(arena, scene.node_layout(arena, node), copied) != scene.layout_constraints_word_count():
                        return 6
                    var expected_height: Int = 28 * 64
                    if verify_density == morph.density_normal_id():
                        expected_height = 32 * 64
                    if verify_density == morph.density_comfortable_id():
                        expected_height = 40 * 64
                    if copied[6] != expected_height || motion.duration_ms != 160:
                        return 7
                    if verify_state == morph.state_disabled_id():
                        if interaction.pointer_action != 0 || paint.a != 127:
                            return 8
                    else if verify_state == morph.state_loading_id():
                        if interaction.pointer_action != 0 || semantic_state.loading != 1:
                            return 17
                    else if interaction.pointer_action != 77:
                        return 9
                    if verify_contrast == morph.contrast_high_id():
                        let wrong_focus: Bool = paint.r != 255 || paint.g != 255 || paint.b != 0
                        if verify_state == morph.state_focus_id() && wrong_focus:
                            return 10
                        let accent_state: Bool = verify_state == morph.state_pressed_id() || verify_state == morph.state_selected_id()
                        let wrong_high_accent: Bool = paint.r != 255 || paint.g != 230 || paint.b != 0
                        if accent_state && wrong_high_accent:
                            return 110 + verify_state
                        let wrong_high_error: Bool = paint.r != 255 || paint.g != 255 || paint.b != 255
                        if verify_state == morph.state_error_id() && wrong_high_error:
                            return 116
                        let wrong_black: Bool = paint.r != 0 || paint.g != 0 || paint.b != 0
                        if verify_state == morph.state_default_id() && wrong_black:
                            return 12
                        if verify_state == morph.state_loading_id() && wrong_black:
                            return 18
                    else:
                        let wrong_pressed: Bool = paint.r != 64 || paint.g != 99 || paint.b != 238
                        let standard_accent_state: Bool = verify_state == morph.state_pressed_id() || verify_state == morph.state_selected_id()
                        if standard_accent_state && wrong_pressed:
                            return 13
                        var wrong_error: Bool = paint.r != 196 || paint.g != 48 || paint.b != 64
                        if theme == morph.theme_graphite_id():
                            wrong_error = paint.r != 198 || paint.g != 40 || paint.b != 40
                        if verify_state == morph.state_error_id() && wrong_error:
                            return 14
                        var wrong_loading: Bool = paint.r != 224 || paint.g != 229 || paint.b != 244
                        if theme == morph.theme_graphite_id():
                            wrong_loading = paint.r != 33 || paint.g != 43 || paint.b != 76
                        if verify_state == morph.state_loading_id() && wrong_loading:
                            return 19
                        let wrong_dark: Bool = paint.r != 31 || paint.g != 36 || paint.b != 47
                        if theme == morph.theme_graphite_id() && verify_state == morph.state_default_id() && wrong_dark:
                            return 15
                    let wrong_focus_shadow: Bool = shadow.spread != 2 * 64 || shadow.opacity != 255
                    if verify_state == morph.state_focus_id() && wrong_focus_shadow:
                        return 20
                    index = index + 1
                    verify_state = verify_state + 1
                verify_density = verify_density + 1
            verify_contrast = verify_contrast + 1
        theme = theme + 1
    let reduced_node: scene.NodeRef = scene.node_at(arena, index)
    let reduced_motion: scene.MotionProps = scene.motion_at(arena, scene.node_motion(arena, reduced_node))
    if reduced_motion.duration_ms != 0:
        return 16
    return 42
`
	stdout, exitCode := buildAndRunSurfaceScene(t, src)
	if stdout != "" || exitCode != 42 {
		t.Fatalf("Morph 2 visual state matrix mismatch: stdout=%q exit=%d", stdout, exitCode)
	}
}
