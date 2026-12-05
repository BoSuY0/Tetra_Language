package compiler_test

import "testing"

func TestSurfaceBlockDraftsCanonicalResolvedSceneNode(t *testing.T) {
	t.Parallel()
	src := `module app.main
import lib.core.block as block
import lib.core.scene as scene

func main() -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(1024)
    var bytes: []u8 = core.make_u8(256)
    var arena: scene.SceneArena = scene.arena_init_for_window(words, bytes, 29)
    if scene.begin_scene(arena) != scene.error_ok():
        return 1

    let content: scene.TextRef = scene.draft_text(arena, "Привіт, Block")
    let label: scene.TextRef = scene.draft_text(arena, "Канонічний вузол")
    let paint: scene.PaintRef = scene.draft_paint(arena, scene.paint_layer(3, 17, 34, 51, 238, 14, 2, 19, 4, 7))
    let layout: scene.LayoutRef = scene.draft_layout(arena, scene.layout_props(2, 64, 128, 320, 96, 160, 48, 640, 192, 5))
    let interaction: scene.InteractionRef = scene.draft_interaction(arena, scene.interaction_props(41, 42, 43, 44, 2, 9, 3, 1, 2, 3))
    let state: scene.StateRef = scene.draft_state(arena, scene.state_props(7, 11, 13, 17, 1, 0, 0, 1))
    let motion: scene.MotionRef = scene.draft_motion(arena, scene.motion_props(180, 20, 4, 3, 8, 9, 64, 64, 220, 255))
    var asset_hash: []i32 = core.make_i32(8)
    asset_hash[0] = 101
    asset_hash[1] = 202
    asset_hash[2] = 303
    asset_hash[3] = 404
    asset_hash[4] = 505
    asset_hash[5] = 606
    asset_hash[6] = 707
    asset_hash[7] = 808
    let asset: scene.AssetRef = scene.draft_asset(arena, scene.asset_props(2, asset_hash, 32, 32, 5, 4096, 7))
    let accessibility: scene.AccessibilityRef = scene.draft_accessibility(arena, 7, label, scene.text_none(), scene.text_none(), scene.key_none(), scene.key_none(), 13, false, 2, 3)
    let root: block.Block = block.draft(arena, scene.key(41, 99), scene.ref_none(), content, paint, layout, interaction, state, motion, asset, accessibility)
    let drafted: scene.NodeRef = block.node_ref(root)
    if scene.node_ref_is_none(drafted):
        return 2
    if scene.commit_scene(arena) != scene.error_ok():
        return 3

    let resolved: scene.ResolvedScene = scene.resolved_scene(arena)
    let committed: scene.NodeRef = block.node_ref(root)
    let key: scene.Key = scene.node_key(arena, committed)
    let committed_layout: scene.LayoutRef = scene.node_layout(arena, committed)
    let committed_interaction: scene.InteractionRef = scene.node_interaction(arena, committed)
    let committed_state: scene.StateRef = scene.node_state(arena, committed)
    let committed_motion: scene.MotionRef = scene.node_motion(arena, committed)
    let committed_asset: scene.AssetRef = scene.node_asset(arena, committed)
    let committed_accessibility: scene.AccessibilityRef = scene.node_accessibility(arena, committed)
    let exact: Bool = key.hi == 41 && key.lo == 99 &&
        scene.text_equals(arena, scene.node_text(arena, committed), "Привіт, Block") &&
        committed_layout.slot == layout.slot &&
        committed_interaction.slot == interaction.slot &&
        committed_state.slot == state.slot &&
        committed_motion.slot == motion.slot &&
        committed_asset.slot == asset.slot &&
        committed_accessibility.slot == accessibility.slot &&
        scene.node_a11y_role(arena, committed) == 7 &&
        scene.node_a11y_actions(arena, committed) == 13
    if block.resolved_valid(arena, resolved, root) && exact:
        return 42
    return 4
`

	stdout, exitCode := buildAndRunSurfaceScene(t, src)
	if stdout != "" || exitCode != 42 {
		t.Fatalf("canonical Block scene mismatch: stdout=%q exit=%d", stdout, exitCode)
	}
}
