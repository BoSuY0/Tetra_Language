package compiler_test

import "testing"

func TestSurfaceHostV2PublishesCorrelatedPresentationMetricsContract(t *testing.T) {
	t.Parallel()
	src := `module app.main
import lib.core.surface_host_runtime_v2 as runtime

func main() -> Int:
    if runtime.metrics_window() != 0 || runtime.metrics_presentation() != 1 || runtime.metrics_correlated_presentation() != 2:
        return 1
    if runtime.window_metrics_word_count() != 12 || runtime.presentation_metrics_word_count() != 10 || runtime.correlated_presentation_metrics_word_count() != 18:
        return 2
    return 42
`
	stdout, exitCode := buildAndRunSurfaceSceneOnArena(t, src)
	if stdout != "" || exitCode != 42 {
		t.Fatalf("Host ABI v2 correlated presentation contract mismatch: stdout=%q exit=%d", stdout, exitCode)
	}
}

func TestSurfaceHostV2ConfiguredWindowCreateFailsBeforeHostMutation(t *testing.T) {
	t.Parallel()
	src := `module app.main
import lib.core.scene as scene
import lib.core.surface_host_runtime_v2 as runtime

func main() -> Int
uses alloc, mem, surface:
    var short_spec: []i32 = core.make_i32(8)
    var handle: []i32 = core.make_i32(1)
    short_spec[0] = 77
    handle[0] = 91
    if runtime.window_create_configured(short_spec, handle, 800 * 64, 600 * 64, 80, 0, 0, "Тетра") != scene.error_capacity():
        return 1
    if short_spec[0] != 77 || handle[0] != 91:
        return 2
    var exact_spec: []i32 = core.make_i32(12)
    if runtime.window_create_configured(exact_spec, handle, 0, 600 * 64, 80, 0, 0, "Тетра") != scene.error_invalid():
        return 3
    if exact_spec[0] != 0 || handle[0] != 91:
        return 4
    if runtime.cancel_frame(1, 1) != scene.error_state():
        return 5
    return 42
`
	stdout, exitCode := buildAndRunSurfaceSceneOnArena(t, src)
	if stdout != "" || exitCode != 42 {
		t.Fatalf("configured Host ABI v2 window create mutated invalid input: stdout=%q exit=%d", stdout, exitCode)
	}
}

func TestSurfaceHostV2BuildsCanonicalWindowSpecWithUTF8Title(t *testing.T) {
	t.Parallel()
	src := `module app.main
import lib.core.scene as scene
import lib.core.surface_host_v2 as host

func main() -> Int
uses alloc, mem:
    let required: Int = host.window_spec_required_words("Тетра")
    if required != 12:
        return 1
    var short: []i32 = core.make_i32(required - 1)
    short[0] = 77
    if host.write_window_spec(short, 800 * 64, 600 * 64, 80, 0, 0, "Тетра") != scene.error_capacity() || short[0] != 77:
        return 2
    var spec: []i32 = core.make_i32(required)
    if host.write_window_spec(spec, 800 * 64, 600 * 64, 80, 0, 0, "Тетра") != scene.error_ok():
        return 3
    if spec[0] != 2 || spec[1] != 800 * 64 || spec[2] != 600 * 64 || spec[3] != 80 || spec[4] != 0 || spec[5] != 0 || spec[6] != 10 || spec[7] != 0:
        return 4
    if host.window_spec_title_byte(spec, 0) != 208 || host.window_spec_title_byte(spec, 1) != 162 || host.window_spec_title_byte(spec, 8) != 208 || host.window_spec_title_byte(spec, 9) != 176:
        return 5
    if host.validate_window_spec(spec) != scene.error_ok():
        return 6
    spec[7] = 1
    if host.validate_window_spec(spec) != scene.error_invalid():
        return 7
    spec[7] = 0
    spec[11] = spec[11] + 65536
    if host.validate_window_spec(spec) != scene.error_invalid():
        return 8
    spec[11] = spec[11] - 65536
    spec[8] = -1
    if host.validate_window_spec(spec) != scene.error_invalid():
        return 9
    var invalid_utf8: []i32 = core.make_i32(9)
    invalid_utf8[0] = 2
    invalid_utf8[1] = 800 * 64
    invalid_utf8[2] = 600 * 64
    invalid_utf8[3] = 80
    invalid_utf8[6] = 2
    invalid_utf8[8] = 8386
    if host.validate_window_spec(invalid_utf8) != scene.error_invalid():
        return 10
    return 42
`
	stdout, exitCode := buildAndRunSurfaceSceneOnArena(t, src)
	if stdout != "" || exitCode != 42 {
		t.Fatalf("Host ABI v2 window spec mismatch: stdout=%q exit=%d", stdout, exitCode)
	}
}

func TestSurfaceHostV2FramePacketUsesValidatedCallerOwnedSections(t *testing.T) {
	t.Parallel()
	src := `module app.main
import lib.core.scene as scene
import lib.core.surface_host_v2 as host

func main() -> Int
uses alloc, mem:
    var display: []u8 = core.make_u8(3)
    display[0] = 11
    display[1] = 12
    display[2] = 13
    var resources: []u8 = core.make_u8(5)
    resources[0] = 21
    resources[4] = 25
    var damage: []u8 = core.make_u8(8)
    damage[0] = 31
    damage[7] = 38
    var metrics: []u8 = core.make_u8(4)
    metrics[0] = 41
    metrics[3] = 44
    var accessibility: []u8 = core.make_u8(2)
    accessibility[0] = 51
    accessibility[1] = 52
    var hashes: []i32 = core.make_i32(24)
    var hash_index: Int = 0
    while hash_index < hashes.len:
        hashes[hash_index] = 1000 + hash_index
        hash_index = hash_index + 1

    let required: Int = host.packet_required_bytes(display, resources, damage, metrics, accessibility)
    if required != 296:
        return 1
    var short_packet: []u8 = core.make_u8(required - 1)
    short_packet[0] = 77
    if host.write_packet(short_packet, 9, 70, 8192, 5120, 80, 71, display, resources, damage, metrics, accessibility, hashes) != -scene.error_capacity() || short_packet[0] != 77:
        return 2

    var packet: []u8 = core.make_u8(required)
    if host.write_packet(packet, 9, 70, 8192, 5120, 80, 71, display, resources, damage, metrics, accessibility, hashes) != required:
        return 3
    if host.validate_packet(packet) != scene.error_ok() || packet[0] != 84 || packet[1] != 83 || packet[2] != 72 || packet[3] != 50:
        return 4
    if host.packet_section_offset(packet, host.section_display_list()) != 256 || host.packet_section_length(packet, host.section_display_list()) != 3:
        return 5
    if host.packet_section_offset(packet, host.section_resources()) != 264 || host.packet_section_offset(packet, host.section_damage()) != 272 || host.packet_section_offset(packet, host.section_metrics()) != 280 || host.packet_section_offset(packet, host.section_accessibility()) != 288:
        return 6
    if packet[256] != 11 || packet[258] != 13 || packet[264] != 21 || packet[268] != 25 || packet[272] != 31 || packet[279] != 38 || packet[280] != 41 || packet[283] != 44 || packet[288] != 51 || packet[289] != 52:
        return 7
    if host.packet_hash_word(packet, host.hash_scene(), 0) != 1000 || host.packet_hash_word(packet, host.hash_display_list(), 7) != 1015 || host.packet_hash_word(packet, host.hash_frame(), 7) != 1023:
        return 8

    // Corrupt the first section offset. Validation must reject the packet
    // instead of accepting overlap with the fixed header.
    packet[52] = 0
    packet[53] = 0
    packet[54] = 0
    packet[55] = 0
    if host.validate_packet(packet) != scene.error_invalid():
        return 9
    return 42
`
	stdout, exitCode := buildAndRunSurfaceSceneOnArena(t, src)
	if stdout != "" || exitCode != 42 {
		t.Fatalf("Host ABI v2 FramePacket section contract mismatch: stdout=%q exit=%d", stdout, exitCode)
	}
}

func TestSurfaceHostV2SerializesCanonicalDisplayListAndDamagePlan(t *testing.T) {
	t.Parallel()
	src := `module app.main
import lib.core.scene as scene
import lib.core.surface_frame as frame
import lib.core.surface_host_v2 as host
import lib.core.surface_renderer as cpu

func main() -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(128)
    var spans: []i32 = core.make_i32(16)
    var list: scene.DisplayList = scene.display_list_init(words, spans)
    if scene.display_list_begin(list, 72) != scene.error_ok() || scene.display_list_append(list, scene.display_op_fill_rect(), scene.ref_none(), 64, 128, 192, 256, 1, 2, 3, 255) != scene.error_ok() || scene.display_list_append_span(list, scene.key(7, 8), 0, 1, 9, 10) != scene.error_ok() || scene.display_list_commit(list) != scene.error_ok():
        return 1
    var tile_words: []i32 = core.make_i32(16)
    var plan: frame.FramePlan = frame.init(tile_words)
    if frame.begin(plan, 72, 130, 70, 64) != scene.error_ok() || frame.mark_tile(plan, 1, 0) != scene.error_ok() || frame.mark_tile(plan, 2, 1) != scene.error_ok() || frame.commit(plan, 72, 130, 70, 64) != scene.error_ok():
        return 2
    let display_required: Int = host.display_section_required_bytes(list)
    let damage_required: Int = host.damage_section_required_bytes(plan)
    if display_required <= 24 || damage_required != 40:
        return 3
    var display: []u8 = core.make_u8(display_required)
    var damage: []u8 = core.make_u8(damage_required)
    if host.write_display_section(display, list) != display_required || host.write_damage_section(damage, plan) != damage_required:
        return 4
    if host.validate_display_section(display) != scene.error_ok() || host.validate_damage_section(damage) != scene.error_ok():
        return 5
    if host.section_generation(display) != 72 || host.section_generation(damage) != 72 || host.damage_tile_count(damage) != 2 || host.damage_tile_x(damage, 0) != 1 || host.damage_tile_y(damage, 0) != 0 || host.damage_tile_x(damage, 1) != 2 || host.damage_tile_y(damage, 1) != 1:
        return 6
    var metrics: []u8 = core.make_u8(host.metrics_section_required_bytes())
    if host.write_metrics_section(metrics, 72, 7, 7000, 3000, 4, 12000, 900, 17, 0) != metrics.len:
        return 7
    var empty: []u8 = core.make_u8(0)
    var empty_words: []i32 = core.make_i32(0)
    let frame_resources: cpu.FrameResources = cpu.frame_resources(empty_words, empty, 0, empty_words, empty, 0)
    let resource_required: Int = host.resource_section_required_bytes(frame_resources, 72)
    var resource_section: []u8 = core.make_u8(resource_required)
    if host.write_resource_section(resource_section, frame_resources, 72) != resource_required:
        return 8
    var hashes: []i32 = core.make_i32(24)
    let packet_required: Int = host.packet_required_bytes(display, resource_section, damage, metrics, empty)
    var packet: []u8 = core.make_u8(packet_required)
    if host.write_packet(packet, 17, 72, 8320, 4480, 64, 72, display, resource_section, damage, metrics, empty, hashes) != packet_required || host.validate_canonical_packet(packet) != scene.error_ok():
        return 9
    let metrics_offset: Int = host.packet_section_offset(packet, host.section_metrics())
    packet[metrics_offset + 8] = 73
    if host.validate_canonical_packet(packet) != scene.error_state():
        return 10
    packet[metrics_offset + 8] = 72
    let resources_offset: Int = host.packet_section_offset(packet, host.section_resources())
    packet[resources_offset + 8] = 73
    if host.validate_canonical_packet(packet) != scene.error_state():
        return 11
    packet[resources_offset + 8] = 72
    let empty_resource_packet_required: Int = host.packet_required_bytes(display, empty, damage, metrics, empty)
    var empty_resource_packet: []u8 = core.make_u8(empty_resource_packet_required)
    if host.write_packet(empty_resource_packet, 17, 72, 8320, 4480, 64, 72, display, empty, damage, metrics, empty, hashes) != empty_resource_packet_required || host.validate_canonical_packet(empty_resource_packet) != scene.error_invalid():
        return 12
    // Corrupt the committed DisplayList word count; parser must reject it.
    display[12] = 255
    display[13] = 255
    display[14] = 255
    display[15] = 127
    if host.validate_display_section(display) != scene.error_invalid():
        return 13
    return 42
`
	stdout, exitCode := buildAndRunSurfaceSceneOnArena(t, src)
	if stdout != "" || exitCode != 42 {
		t.Fatalf("Host ABI v2 canonical DisplayList/damage serialization mismatch: stdout=%q exit=%d", stdout, exitCode)
	}
}

func TestSurfaceHostV2SerializesGenerationBoundFrameResources(t *testing.T) {
	t.Parallel()
	src := `module app.main
import lib.core.scene as scene
import lib.core.surface_host_v2 as host
import lib.core.surface_renderer as cpu

func main() -> Int
uses alloc, mem:
    var glyph_entries: []i32 = core.make_i32(cpu.glyph_entry_stride())
    glyph_entries[0] = 3
    glyph_entries[1] = 41
    glyph_entries[2] = 16 * 64
    glyph_entries[3] = 1
    glyph_entries[4] = 1
    glyph_entries[5] = 1
    glyph_entries[8] = 0
    glyph_entries[9] = 1
    glyph_entries[10] = 72
    var glyph_pixels: []u8 = core.make_u8(1)
    glyph_pixels[0] = 231

    var image_entries: []i32 = core.make_i32(cpu.image_entry_stride())
    var hash_index: Int = 0
    while hash_index < 8:
        image_entries[hash_index] = 100 + hash_index
        hash_index = hash_index + 1
    image_entries[8] = 72
    image_entries[9] = 1
    image_entries[10] = 1
    image_entries[11] = 4
    image_entries[12] = 0
    image_entries[13] = 4
    image_entries[14] = cpu.image_format_bgra8_premultiplied()
    var image_pixels: []u8 = core.make_u8(4)
    image_pixels[0] = 7
    image_pixels[1] = 8
    image_pixels[2] = 9
    image_pixels[3] = 255

    let resources: cpu.FrameResources = cpu.frame_resources(glyph_entries, glyph_pixels, 1, image_entries, image_pixels, 1)
    let required: Int = host.resource_section_required_bytes(resources, 72)
    if required != 149:
        return 1
    var short: []u8 = core.make_u8(required - 1)
    short[0] = 77
    if host.write_resource_section(short, resources, 72) != -scene.error_capacity() || short[0] != 77:
        return 2
    var encoded: []u8 = core.make_u8(required)
    if host.write_resource_section(encoded, resources, 72) != required || host.validate_resource_section(encoded) != scene.error_ok():
        return 3
    if host.resource_section_generation(encoded) != 72 || host.resource_section_glyph_count(encoded) != 1 || host.resource_section_image_count(encoded) != 1 || host.resource_section_glyph_bytes(encoded) != 1 || host.resource_section_image_bytes(encoded) != 4:
        return 4
    if encoded[40 + 44 + 60] != 231 || encoded[40 + 44 + 60 + 1] != 7 || encoded[required - 1] != 255:
        return 5
    encoded[8] = 73
    if host.validate_resource_section(encoded) != scene.error_state():
        return 6
    return 42
`
	stdout, exitCode := buildAndRunSurfaceSceneOnArena(t, src)
	if stdout != "" || exitCode != 42 {
		t.Fatalf("Host ABI v2 resource section mismatch: stdout=%q exit=%d", stdout, exitCode)
	}
}

func TestSurfaceHostV2SerializesCanonicalRuntimeMetrics(t *testing.T) {
	t.Parallel()
	src := `module app.main
import lib.core.scene as scene
import lib.core.surface_host_v2 as host

func main() -> Int
uses alloc, mem:
    let required: Int = host.metrics_section_required_bytes()
    if required != 48:
        return 1
    var short: []u8 = core.make_u8(required - 1)
    short[0] = 77
    if host.write_metrics_section(short, 91, 7, 4200, 1700, 4, 8192, 700, 33, 2) != -scene.error_capacity() || short[0] != 77:
        return 2
    var metrics: []u8 = core.make_u8(required)
    if host.write_metrics_section(metrics, 91, 7, 4200, 1700, 4, 8192, 700, 33, 2) != required:
        return 3
    if host.validate_metrics_section(metrics) != scene.error_ok() || host.metrics_generation(metrics) != 91 || host.metrics_frame_build_us(metrics) != 4200 || host.metrics_raster_us(metrics) != 1700 || host.metrics_allocation_count(metrics) != 4 || host.metrics_allocated_bytes(metrics) != 8192 || host.metrics_input_timestamp_ms(metrics) != 700 || host.metrics_input_serial(metrics) != 33 || host.metrics_worker_wakeups(metrics) != 2:
        return 4
    metrics[44] = 1
    if host.validate_metrics_section(metrics) != scene.error_invalid():
        return 5
    metrics[44] = 0
    metrics[12] = 0
    if host.validate_metrics_section(metrics) != scene.error_invalid():
        return 6
    metrics[12] = 7
    metrics[8] = 92
    if host.metrics_generation(metrics) != 92:
        return 7
    return 42
`
	stdout, exitCode := buildAndRunSurfaceSceneOnArena(t, src)
	if stdout != "" || exitCode != 42 {
		t.Fatalf("Host ABI v2 canonical metrics serialization mismatch: stdout=%q exit=%d", stdout, exitCode)
	}
}

func TestSurfaceHostV2EventPacketPreservesKeyTextCompositionAndWindowIdentity(t *testing.T) {
	t.Parallel()
	src := `module app.main
import lib.core.scene as scene
import lib.core.surface_host_v2 as host

func main() -> Int
uses alloc, mem:
    let required: Int = host.event_packet_required_words(4, 4)
    if required != 58:
        return 1
    var too_small: []i32 = core.make_i32(required - 1)
    too_small[0] = 77
    if host.event_packet_begin(too_small, 4, 4, 99) != scene.error_capacity() || too_small[0] != 77:
        return 2
    var packet: []i32 = core.make_i32(required)
    if host.event_packet_begin(packet, 4, 4, 99) != scene.error_ok():
        return 3
    if host.event_packet_set_record(packet, 0, host.event_close(), 17, 0, 0, 0, 0, 10, 0, 0, 0, 1) != scene.error_ok():
        return 4
    if host.event_packet_set_record(packet, 1, host.event_key_down(), 17, 65, 0, 0, 2, 11, 0, 0, 0, 2) != scene.error_ok():
        return 5
    if host.event_packet_set_record(packet, 2, host.event_text(), 17, 0, 0, 0, 0, 12, 0, 0, 4, 3) != scene.error_ok():
        return 6
    if host.event_packet_set_record(packet, 3, host.event_composition_commit(), 17, 0, 0, 0, 0, 13, 0, 0, 4, 4) != scene.error_ok():
        return 7
    // UTF-8 for "Пр" is D0 9F D1 80.
    if host.event_packet_set_text_byte(packet, 0, 208) != scene.error_ok() || host.event_packet_set_text_byte(packet, 1, 159) != scene.error_ok() || host.event_packet_set_text_byte(packet, 2, 209) != scene.error_ok() || host.event_packet_set_text_byte(packet, 3, 128) != scene.error_ok():
        return 8
    if host.validate_event_packet(packet) != scene.error_ok() || host.event_packet_count(packet) != 4 || host.event_packet_sequence(packet) != 99:
        return 9
    if host.event_packet_kind(packet, 0) != host.event_close() || host.event_packet_window(packet, 1) != 17 || host.event_packet_kind(packet, 2) != host.event_text() || host.event_packet_kind(packet, 3) != host.event_composition_commit() || host.event_packet_text_byte(packet, 0) != 208 || host.event_packet_text_byte(packet, 3) != 128:
        return 10
    // Text ranges are byte offsets into the packet-owned UTF-8 tail.
    if host.event_packet_text_start(packet, 2) != 0 || host.event_packet_text_len(packet, 2) != 4 || host.event_packet_text_start(packet, 3) != 0 || host.event_packet_text_len(packet, 3) != 4:
        return 11
    var queued_events: []i32 = core.make_i32(48)
    var queued_text: []u8 = core.make_u8(16)
    var route: []i32 = core.make_i32(24)
    var state: []i32 = core.make_i32(scene.event_runtime_state_len())
    var runtime: scene.EventRuntime = scene.event_runtime_init(queued_events, queued_text, route, state)
    if scene.event_runtime_reset(runtime) != scene.error_ok() || host.drain_event_packet(runtime, packet) != scene.error_ok():
        return 12
    let close_event: scene.UiEvent = scene.event_at(runtime, 0)
    let key_event: scene.UiEvent = scene.event_at(runtime, 1)
    if scene.event_count(runtime) != 4 || close_event.kind != scene.event_kind_close() || key_event.kind != scene.event_kind_key_down() || !scene.event_text_equals(runtime, 2, "Пр") || !scene.event_text_equals(runtime, 3, "Пр"):
        return 13
    if scene.event_last_input_timestamp(runtime) != 13 || scene.event_last_input_serial(runtime) != 4:
        return 20
    if scene.event_clear_input_correlation(runtime) != scene.error_ok() || scene.event_last_input_timestamp(runtime) != 0 || scene.event_last_input_serial(runtime) != 0:
        return 21
    if host.event_packet_set_text_byte(packet, 0, 255) != scene.error_ok() || host.drain_event_packet(runtime, packet) != scene.error_invalid_utf8() || scene.event_count(runtime) != 4:
        return 14
    if host.event_packet_set_text_byte(packet, 0, 208) != scene.error_ok():
        return 15
    var motion_packet: []i32 = core.make_i32(host.event_packet_required_words(3, 0))
    if host.event_packet_begin(motion_packet, 3, 0, 100) != scene.error_ok() || host.event_packet_set_record(motion_packet, 0, host.event_pointer_move(), 17, 1, 10, 11, 0, 14, 0, 0, 0, 5) != scene.error_ok() || host.event_packet_set_record(motion_packet, 1, host.event_pointer_move(), 17, 1, 20, 21, 0, 15, 0, 0, 0, 6) != scene.error_ok() || host.event_packet_set_record(motion_packet, 2, host.event_close(), 17, 0, 0, 0, 0, 16, 0, 0, 0, 7) != scene.error_ok():
        return 16
    if scene.event_runtime_reset(runtime) != scene.error_ok() || host.drain_event_packet(runtime, motion_packet) != scene.error_ok():
        return 17
    let coalesced_move: scene.UiEvent = scene.event_at(runtime, 0)
    let preserved_close: scene.UiEvent = scene.event_at(runtime, 1)
    if scene.event_count(runtime) != 2 || coalesced_move.kind != scene.event_kind_pointer_move() || coalesced_move.x != 20 || coalesced_move.y != 21 || preserved_close.kind != scene.event_kind_close():
        return 18
    packet[host.event_packet_header_words() + 2 * host.event_record_words() + 10] = 5
    if host.validate_event_packet(packet) != scene.error_invalid():
        return 19
    return 42
`
	stdout, exitCode := buildAndRunSurfaceSceneOnArena(t, src)
	if stdout != "" || exitCode != 42 {
		t.Fatalf("Host ABI v2 event packet contract mismatch: stdout=%q exit=%d", stdout, exitCode)
	}
}

func TestSurfaceHostV2DrainsLifecycleEventsWithoutCollidingWithSubmit(t *testing.T) {
	t.Parallel()
	src := `module app.main
import lib.core.scene as scene
import lib.core.surface_host_v2 as host

func main() -> Int
uses alloc, mem:
    var packet: []i32 = core.make_i32(host.event_packet_required_words(2, 0))
    if host.event_packet_begin(packet, 2, 0, 101) != scene.error_ok():
        return 1
    if host.event_packet_set_record(packet, 0, host.event_resize(), 17, 0, 640 * 64, 480 * 64, 0, 20, 0, 0, 0, 1) != scene.error_ok():
        return 2
    if host.event_packet_set_record(packet, 1, host.event_focus(), 17, 0, 0, 0, 0, 21, 0, 0, 0, 2) != scene.error_ok():
        return 3
    var queued_events: []i32 = core.make_i32(32)
    var queued_text: []u8 = core.make_u8(1)
    var route: []i32 = core.make_i32(24)
    var state: []i32 = core.make_i32(scene.event_runtime_state_len())
    var runtime: scene.EventRuntime = scene.event_runtime_init(queued_events, queued_text, route, state)
    if scene.event_runtime_reset(runtime) != scene.error_ok() || host.drain_event_packet(runtime, packet) != scene.error_ok():
        return 4
    let resize: scene.UiEvent = scene.event_at(runtime, 0)
    let focus: scene.UiEvent = scene.event_at(runtime, 1)
    if resize.kind != scene.event_kind_resize() || resize.x != 640 * 64 || resize.y != 480 * 64 || focus.kind != scene.event_kind_focus():
        return 5
    if host.event_accessibility_action() != scene.event_kind_accessibility_action() || scene.event_kind_submit() != 20 || scene.event_kind_submit() == scene.event_kind_resize():
        return 6
    return 42
`
	stdout, exitCode := buildAndRunSurfaceSceneOnArena(t, src)
	if stdout != "" || exitCode != 42 {
		t.Fatalf("Host ABI v2 lifecycle event drain mismatch: stdout=%q exit=%d", stdout, exitCode)
	}
}
