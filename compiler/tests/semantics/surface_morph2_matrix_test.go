package compiler_test

import "testing"

func TestSurfaceMorph2AllProductionRecipeKindsHaveComponentSemantics(t *testing.T) {
	t.Parallel()
	src := `module app.main
import lib.core.morph as morph
import lib.core.scene as scene

func main() -> Int
uses alloc, mem:
    var arena_words: []i32 = core.make_i32(32768)
    var arena_bytes: []u8 = core.make_u8(512)
    var token_words: []i32 = core.make_i32(morph.precision_token_word_count())
    var arena: scene.SceneArena = scene.arena_init_for_window(arena_words, arena_bytes, 97)
    let tokens: morph.TokenTable = morph.precision_token_table(token_words)
    let context: morph.TokenContext = morph.token_context(morph.theme_graphite_id(), morph.contrast_standard_id(), morph.density_normal_id(), 0, morph.state_default_id())
    if scene.begin_scene(arena) != scene.error_ok():
        return 1
    let label: scene.TextRef = scene.draft_text(arena, "Компонент")
    var kind: Int = morph.recipe_kind_shell()
    var root: scene.NodeRef = scene.ref_none()
    while kind <= morph.recipe_kind_loading():
        var layout_words: []i32 = core.make_i32(scene.layout_constraints_word_count())
        let constraints: scene.LayoutConstraints = morph.recipe_layout(tokens, context, kind, 320 * 64, 0, layout_words)
        let layout: scene.LayoutRef = scene.draft_layout_constraints(arena, constraints)
        let spec: morph.MorphRecipeSpec = morph.MorphRecipeSpec(key: scene.key(20, kind), parent: root, content: label, layout: layout, kind: kind, action: 91, state: morph.state_default_id(), width: 320 * 64, height: 0, flags: 0)
        let drafted: scene.NodeRef = morph.recipe_draft(arena, tokens, context, spec)
        if scene.node_ref_is_none(drafted):
            return 2
        if kind == morph.recipe_kind_shell():
            root = drafted
        kind = kind + 1
    let committed: Int = scene.commit_scene(arena)
    if committed != scene.error_ok():
        return 30 + committed
    if scene.scene_node_count(arena) != 20:
        return 100 + scene.scene_node_count(arena)

    var index: Int = 0
    while index < scene.scene_node_count(arena):
        let node: scene.NodeRef = scene.node_at(arena, index)
        let node_kind: Int = index + morph.recipe_kind_shell()
        let interaction: scene.InteractionProps = scene.interaction_at(arena, scene.node_interaction(arena, node))
        var copied_layout: []i32 = core.make_i32(scene.layout_constraints_word_count())
        if scene.copy_layout_constraints(arena, scene.node_layout(arena, node), copied_layout) != scene.layout_constraints_word_count():
            return 4
        var expected_action: Int = 0
        if morph.recipe_accepts_action(node_kind):
            expected_action = 91
        if interaction.pointer_action != expected_action || interaction.submit_action != expected_action:
            return 5
        if copied_layout[0] != morph.recipe_layout_mode(node_kind):
            return 6
        if scene.node_a11y_role(arena, node) != morph.recipe_role(node_kind) || scene.node_a11y_role(arena, node) <= 0:
            return 7
        index = index + 1
    return 42
`
	stdout, exitCode := buildAndRunSurfaceScene(t, src)
	if stdout != "" || exitCode != 42 {
		t.Fatalf("Morph 2 component semantics matrix mismatch: stdout=%q exit=%d", stdout, exitCode)
	}
}
