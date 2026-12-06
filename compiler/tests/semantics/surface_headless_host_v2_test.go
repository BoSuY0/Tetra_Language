package compiler_test

import "testing"

func TestSurfaceHeadlessHostV2ConsumesPacketAndCanonicalDamageRenderer(t *testing.T) {
	t.Parallel()
	src := `module app.main
import lib.core.scene as scene
import lib.core.surface_frame as frame
import lib.core.surface_renderer as cpu
import lib.core.surface_host_v2 as packet
import lib.core.surface_headless_host_v2 as headless

func main() -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(96)
    var spans: []i32 = core.make_i32(8)
    var list: scene.DisplayList = scene.display_list_init(words, spans)
    if scene.display_list_begin(list, 80) != scene.error_ok() || scene.display_list_append(list, scene.display_op_fill_rect(), scene.ref_none(), 0, 0, 8320, 128, 255, 255, 255, 255) != scene.error_ok() || scene.display_list_commit(list) != scene.error_ok():
        return 1
    var tile_words: []i32 = core.make_i32(16)
    var plan: frame.FramePlan = frame.init(tile_words)
    if frame.begin(plan, 80, 130, 2, 64) != scene.error_ok() || frame.mark_tile(plan, 1, 0) != scene.error_ok() || frame.commit(plan, 80, 130, 2, 64) != scene.error_ok():
        return 2
    let display_len: Int = packet.display_section_required_bytes(list)
    let damage_len: Int = packet.damage_section_required_bytes(plan)
    var display: []u8 = core.make_u8(display_len)
    var damage: []u8 = core.make_u8(damage_len)
    if packet.write_display_section(display, list) != display_len || packet.write_damage_section(damage, plan) != damage_len:
        return 3
    var resources_section: []u8 = core.make_u8(0)
    var metrics: []u8 = core.make_u8(0)
    var accessibility: []u8 = core.make_u8(0)
    var hashes: []i32 = core.make_i32(24)
    var hash_index: Int = 0
    while hash_index < hashes.len:
        hashes[hash_index] = 2000 + hash_index
        hash_index = hash_index + 1
    let packet_len: Int = packet.packet_required_bytes(display, resources_section, damage, metrics, accessibility)
    var frame_packet: []u8 = core.make_u8(packet_len)
    if packet.write_packet(frame_packet, 1, 80, 8320, 128, 64, 80, display, resources_section, damage, metrics, accessibility, hashes) != packet_len:
        return 4

    var pixels: []u8 = core.make_u8(1040)
    var scratch: []u8 = core.make_u8(0)
    var clips: []i32 = core.make_i32(17)
    var empty_words: []i32 = core.make_i32(0)
    var empty_bytes: []u8 = core.make_u8(0)
    let resources: cpu.FrameResources = cpu.frame_resources(empty_words, empty_bytes, 0, empty_words, empty_bytes, 0)
    var target: cpu.CpuSurface = cpu.init(pixels, scratch, clips, 130, 2, 520)
    var fill_index: Int = 0
    while fill_index < pixels.len:
        pixels[fill_index] = 77
        fill_index = fill_index + 1
    if headless.present(target, list, resources, plan, frame_packet) != scene.error_ok():
        return 5
    if pixels[3] != 77 || pixels[259] != 255 || pixels[779] != 255 || pixels[515] != 77:
        return 6
    // Packet generation must own both serialized sections and live leases.
    frame_packet[24] = 81
    if headless.present(target, list, resources, plan, frame_packet) != scene.error_state():
        return 7
    return 42
`
	stdout, exitCode := buildAndRunSurfaceSceneOnArena(t, src)
	if stdout != "" || exitCode != 42 {
		t.Fatalf("headless Host ABI v2 direct pipeline mismatch: stdout=%q exit=%d", stdout, exitCode)
	}
}
