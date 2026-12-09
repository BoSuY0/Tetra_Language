package compiler_test

import "testing"

func TestSurfaceHeadlessV2UsesCanonicalDamageRendererAndEpochWindows(t *testing.T) {
	t.Parallel()
	src := `module app.main
import lib.core.scene as scene
import lib.core.surface_frame as frame
import lib.core.surface_renderer as cpu
import lib.core.surface_host_v2 as packet
import lib.core.surface_headless_v2 as headless

func main() -> Int
uses alloc, mem:
    var windows: []i32 = core.make_i32(40)
    var pixels: []u8 = core.make_u8(2080)
    var scratch: []u8 = core.make_u8(64)
    var clips: []i32 = core.make_i32(34)
    var host: headless.Host = headless.init(windows, pixels, scratch, clips)
    var first_spec: []i32 = core.make_i32(8)
    first_spec[0] = 130
    first_spec[1] = 2
    first_spec[2] = 0
    first_spec[3] = 1040
    first_spec[4] = 0
    first_spec[5] = 32
    first_spec[6] = 0
    first_spec[7] = 17
    var second_spec: []i32 = core.make_i32(8)
    second_spec[0] = 130
    second_spec[1] = 2
    second_spec[2] = 1040
    second_spec[3] = 1040
    second_spec[4] = 32
    second_spec[5] = 32
    second_spec[6] = 17
    second_spec[7] = 17
    var first_handle: Int = headless.window_create(host, first_spec)
    let second_handle: Int = headless.window_create(host, second_spec)
    if first_handle <= 0 || second_handle <= 0 || first_handle == second_handle:
        return 1

    var words: []i32 = core.make_i32(96)
    var spans: []i32 = core.make_i32(8)
    var list: scene.DisplayList = scene.display_list_init(words, spans)
    if scene.display_list_begin(list, 80) != scene.error_ok() || scene.display_list_append(list, scene.display_op_fill_rect(), scene.ref_none(), 0, 0, 8320, 128, 0, 0, 255, 255) != scene.error_ok() || scene.display_list_commit(list) != scene.error_ok():
        return 2
    var tile_words: []i32 = core.make_i32(16)
    var plan: frame.FramePlan = frame.init(tile_words)
    if frame.begin(plan, 80, 130, 2, 64) != scene.error_ok() || frame.mark_tile(plan, 1, 0) != scene.error_ok() || frame.commit(plan, 80, 130, 2, 64) != scene.error_ok():
        return 3
    let display_required: Int = packet.display_section_required_bytes(list)
    let damage_required: Int = packet.damage_section_required_bytes(plan)
    var display: []u8 = core.make_u8(display_required)
    var damage: []u8 = core.make_u8(damage_required)
    var empty: []u8 = core.make_u8(0)
    var empty_words: []i32 = core.make_i32(0)
    var empty_bytes: []u8 = core.make_u8(0)
    let resources: cpu.FrameResources = cpu.frame_resources(empty_words, empty_bytes, 0, empty_words, empty_bytes, 0)
    let resource_required: Int = packet.resource_section_required_bytes(resources, 80)
    var resource_section: []u8 = core.make_u8(resource_required)
    var hashes: []i32 = core.make_i32(24)
    if packet.write_display_section(display, list) != display_required || packet.write_resource_section(resource_section, resources, 80) != resource_required || packet.write_damage_section(damage, plan) != damage_required:
        return 4
    let host_packet_required: Int = packet.packet_required_bytes(display, resource_section, damage, empty, empty)
    var host_packet: []u8 = core.make_u8(host_packet_required)
    if packet.write_packet(host_packet, first_handle, 80, 8320, 128, 64, 80, display, resource_section, damage, empty, empty, hashes) != host_packet_required:
        return 5
    var index: Int = 0
    while index < pixels.len:
        pixels[index] = 77
        index = index + 1
    if headless.present_damage(host, first_handle, list, resources, plan, host_packet) != scene.error_ok():
        return 6
    if pixels[3] != 77 || pixels[259] != 255 || pixels[779] != 255 || pixels[1039] != 77 || pixels[1043] != 77 || headless.present_count(host, first_handle) != 1 || headless.present_count(host, second_handle) != 0:
        return 7
    let serialized_tile: Int = packet.packet_section_offset(host_packet, packet.section_damage()) + packet.section_header_bytes()
    host_packet[serialized_tile] = 0
    if headless.present_damage(host, first_handle, list, resources, plan, host_packet) != scene.error_state() || headless.present_count(host, first_handle) != 1:
        return 8
    host_packet[serialized_tile] = 1
    // A packet owned by another window must fail before touching its pixels.
    if headless.present_damage(host, second_handle, list, resources, plan, host_packet) != scene.error_state() || pixels[1043] != 77:
        return 9
    let stale: Int = first_handle
    if headless.window_destroy(host, first_handle) != scene.error_ok():
        return 10
    first_handle = headless.window_create(host, first_spec)
    if first_handle <= 0 || first_handle == stale || headless.present_count(host, stale) != -1:
        return 10
    // Idle headless wait returns no event and does not allocate/present/wake.
    var event_words: []i32 = core.make_i32(8)
    if headless.wait_events(host, event_words, 10000) != scene.error_ok() || packet.validate_event_packet(event_words) != scene.error_ok() || packet.event_packet_count(event_words) != 0 || headless.worker_wakeups(host) != 0:
        return 11
    return 42
`
	stdout, exitCode := buildAndRunSurfaceSceneOnArena(t, src)
	if stdout != "" || exitCode != 42 {
		t.Fatalf("deterministic headless Host ABI v2 mismatch: stdout=%q exit=%d", stdout, exitCode)
	}
}
