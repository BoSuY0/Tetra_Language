package compiler_test

import "testing"

func TestSurfaceSceneFramePacketWriterIsCurrentGenerationOnlyAndFailClosed(t *testing.T) {
	t.Parallel()
	src := `module app.main
import lib.core.scene as scene

func build(arena: inout scene.SceneArena, key_hi: Int, value: borrow String) -> Int
uses mem:
    if scene.begin_scene(arena) != scene.error_ok():
        return 1
    let content: scene.TextRef = scene.draft_text(arena, value)
    let layout: scene.LayoutRef = scene.draft_layout(arena, scene.layout_props(1, 0, 0, 6400, 3200, 0, 0, 6400, 3200, 0))
    let node: scene.NodeRef = scene.draft_node_resolved(arena, scene.key(key_hi, 1), scene.ref_none(), content, scene.paint_none(), layout, scene.interaction_none(), scene.state_none(), scene.motion_none(), scene.asset_none(), 6, content, scene.text_none(), 0, false)
    if scene.node_ref_is_none(node):
        return 2
    return scene.commit_scene(arena)

func main() -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(1024)
    var text_bytes: []u8 = core.make_u8(512)
    var arena: scene.SceneArena = scene.arena_init_for_window(words, text_bytes, 91)
    if build(arena, 1, "first") != scene.error_ok():
        return 1
    let first: scene.ResolvedScene = scene.resolved_scene(arena)
    let required: Int = scene.frame_packet_required_bytes(arena, first)
    if required <= scene.frame_packet_header_bytes():
        return 2

    var too_small: []u8 = core.make_u8(required - 1)
    too_small[0] = 77
    if scene.write_frame_packet(arena, first, 6400, 3200, 64, too_small) != -scene.error_capacity() || too_small[0] != 77:
        return 3
    var invalid_metrics: []u8 = core.make_u8(required)
    invalid_metrics[0] = 88
    if scene.write_frame_packet(arena, first, 0, 3200, 64, invalid_metrics) != -scene.error_invalid() || invalid_metrics[0] != 88:
        return 4

    var packet: []u8 = core.make_u8(required)
    if scene.write_frame_packet(arena, first, 6400, 3200, 64, packet) != required:
        return 5
    if packet[0] != 84 || packet[1] != 70 || packet[2] != 83 || packet[3] != 50:
        return 6

    if build(arena, 2, "second") != scene.error_ok():
        return 7
    if !scene.resolved_scene_valid(arena, first):
        return 8
    if scene.frame_packet_required_bytes(arena, first) != -scene.error_state():
        return 9
    let second: scene.ResolvedScene = scene.resolved_scene(arena)
    if scene.frame_packet_required_bytes(arena, second) <= 0:
        return 10

    let active_text_start: Int = scene.active_text_base(arena)
    arena.text[active_text_start] = 255
    if scene.frame_packet_required_bytes(arena, second) != -scene.error_invalid_utf8():
        return 11
    return 42
`

	stdout, exitCode := buildAndRunSurfaceScene(t, src)
	if stdout != "" || exitCode != 42 {
		t.Fatalf("frame packet writer contract mismatch: stdout=%q exit=%d", stdout, exitCode)
	}
}
