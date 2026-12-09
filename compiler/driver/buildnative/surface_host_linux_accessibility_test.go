package buildnative

import "testing"

func TestSurfaceHostV2LinuxMapsCanonicalRolesToATSPI(t *testing.T) {
	compileAndRunSurfaceHostHarness(t, "accessibility-roles", `
#include <stdint.h>
#include "native/surface_host_v2_linux_x64.c"

int main(void) {
    static const uint32_t expected[] = {0, 75, 63, 110, 65, 38, 99, 43, 79, 11, 33, 16, 42, 54, 64, 55, 31, 2};
    uint32_t role;
    for (role = 0; role < (uint32_t)(sizeof(expected) / sizeof(expected[0])); role++) {
        if (host_atspi_role(role) != expected[role]) return (int32_t)role + 1;
    }
    if (host_atspi_role(18) != 67 || host_atspi_role(75) != 67) return 30;
    return 0;
}
`)
}

func TestSurfaceHostV2LinuxSerializesATSPIFocusAndWindowSignals(t *testing.T) {
	compileAndRunSurfaceHostHarness(t, "accessibility-signals", `
#include <stdint.h>
#include <sys/socket.h>
#include <unistd.h>
#undef AF_UNIX
#undef SOCK_STREAM
#undef SOCK_CLOEXEC
#include "native/surface_host_v2_linux_x64.c"

static void put(uint8_t *bytes, int32_t offset, uint32_t value) {
    host_put_u32(bytes + offset, value);
}

int main(void) {
    uint8_t packet[224] = {0};
    uint8_t message[HOST_WIRE_BYTES] = {0};
    host_dbus_frame frame = {0};
    host_window window = {0};
    int sockets[2];
    const uint8_t *root = packet + 32;
    const uint8_t *editor = packet + 128;
    const uint8_t *body;
    if (socketpair(AF_UNIX, SOCK_STREAM, 0, sockets) != 0) return 1;
    host_atspi_registry_name[0] = ':'; host_atspi_registry_name[1] = '1'; host_atspi_registry_name[2] = '.'; host_atspi_registry_name[3] = '3'; host_atspi_registry_name[4] = 0;
    if (host_atspi_observable_sender(":1.3") || !host_atspi_observable_sender(":1.4")) return 14;
    put(packet, 0, HOST_ACCESSIBILITY_MAGIC); put(packet, 4, 2); put(packet, 8, 1); put(packet, 12, 2);
    put(packet, 16, 24); put(packet, 20, 224); put(packet, 24, 0); put(packet, 28, 224);
    put(packet, 32, 1); put(packet, 36, 1); put(packet, 40, (uint32_t)-1); put(packet, 44, (uint32_t)-1); put(packet, 48, 1);
    put(packet, 128, 7); put(packet, 132, 1); put(packet, 136, 1); put(packet, 140, 1); put(packet, 144, 8); put(packet, 148, 32);
    window.accessibility_bytes = packet; window.accessibility_length = sizeof(packet); window.accessibility_nodes = 2;
    host_atspi_fd = sockets[0];
    if (host_atspi_emit_event(&window, root, 0, "org.a11y.atspi.Event.Window", "Activate", "", 0) != TETRA_OK) return 2;
    if (host_dbus_read_frame(sockets[1], message, sizeof(message), &frame) != TETRA_OK) return 3;
    if (frame.type != 4 || !host_bytes_equal(frame.path, "/org/a11y/atspi/accessible/root", 32) ||
        !host_bytes_equal(frame.interface, "org.a11y.atspi.Event.Window", 28) || !host_bytes_equal(frame.member, "Activate", 8) || frame.body_length != 32) return 4;
    body = message + frame.body_offset;
    if (host_u32(body) != 0 || host_u32(body + 8) != 0 || host_u32(body + 12) != 0 ||
        body[16] != 1 || body[17] != 's' || body[18] != 0 || host_u32(body + 20) != 0 || host_u32(body + 28) != 0) return 5;
    if (host_atspi_emit_event(&window, editor, 1, "org.a11y.atspi.Event.Object", "StateChanged", "focused", 1) != TETRA_OK) return 6;
    if (host_dbus_read_frame(sockets[1], message, sizeof(message), &frame) != TETRA_OK) return 7;
    if (frame.type != 4) return 8;
    if (!host_bytes_equal(frame.path, "/org/a11y/atspi/accessible/k00000007_00000001", 45)) return 10;
    if (!host_bytes_equal(frame.interface, "org.a11y.atspi.Event.Object", 28)) return 11;
    if (!host_bytes_equal(frame.member, "StateChanged", 12)) return 12;
    if (frame.body_length != 40) return 13;
    body = message + frame.body_offset;
    if (host_u32(body) != 7 || !host_bytes_equal((const char *)(body + 4), "focused", 7) || host_u32(body + 12) != 1 ||
        host_u32(body + 16) != 0 || body[20] != 1 || body[21] != 's' || body[22] != 0 || host_u32(body + 24) != 0 ||
        host_u32(body + 32) != 0 || host_u32(body + 36) != 0) return 9;
    close(sockets[0]); close(sockets[1]); host_atspi_fd = -1;
    return 0;
}
`)
}

func TestSurfaceHostV2LinuxSynchronizesCompositorAndCanonicalAccessibilityFocus(t *testing.T) {
	compileAndRunSurfaceHostHarness(t, "accessibility-focus-sync", `
#include <stdint.h>
#include <sys/socket.h>
#include <unistd.h>
#undef AF_UNIX
#undef SOCK_STREAM
#undef SOCK_CLOEXEC
#include "native/surface_host_v2_linux_x64.c"

static void put(uint8_t *bytes, int32_t offset, uint32_t value) { host_put_u32(bytes + offset, value); }

static int32_t read_event(int32_t fd, const char *path, const char *interface, const char *member, const char *detail, int32_t enabled) {
    uint8_t message[HOST_WIRE_BYTES] = {0};
    host_dbus_frame frame = {0};
    const uint8_t *body;
    int32_t detail_length = host_cstr_len(detail, 64);
    if (host_dbus_read_frame(fd, message, sizeof(message), &frame) != TETRA_OK || frame.type != 4) return 0;
    if (!host_bytes_equal(frame.path, path, host_cstr_len(path, 96)) ||
        !host_bytes_equal(frame.interface, interface, host_cstr_len(interface, 96)) ||
        !host_bytes_equal(frame.member, member, host_cstr_len(member, 64))) return 0;
    body = message + frame.body_offset;
    if ((int32_t)host_u32(body) != detail_length || !host_bytes_equal((const char *)(body + 4), detail, detail_length)) return 0;
    if ((int32_t)host_u32(body + host_align(5 + detail_length, 4)) != enabled) return 0;
    return 1;
}

int main(void) {
    uint8_t packet[320] = {0};
    uint8_t state[16] = {0};
    host_window window = {0};
    const uint8_t *root = packet + 32;
    int sockets[2];
    int32_t state_length;
    if (socketpair(AF_UNIX, SOCK_STREAM, 0, sockets) != 0) return 1;
    put(packet, 0, HOST_ACCESSIBILITY_MAGIC); put(packet, 4, 2); put(packet, 8, 1); put(packet, 12, 3);
    put(packet, 16, 24); put(packet, 20, 320); put(packet, 24, 0); put(packet, 28, 320);
    put(packet, 32, 1); put(packet, 36, 1); put(packet, 40, (uint32_t)-1); put(packet, 44, (uint32_t)-1); put(packet, 48, 1);
    put(packet, 128, 7); put(packet, 132, 1); put(packet, 136, 1); put(packet, 140, 1); put(packet, 144, 8); put(packet, 148, 32);
    put(packet, 224, 10); put(packet, 228, 1); put(packet, 232, 1); put(packet, 236, 1); put(packet, 240, 7); put(packet, 244, 0);
    window.accessibility_bytes = packet; window.accessibility_length = sizeof(packet); window.accessibility_nodes = 3;
    host_atspi_fd = sockets[0]; host_atspi_embedded = 1;
    host_atspi_registry_name[0] = ':'; host_atspi_registry_name[1] = '1'; host_atspi_registry_name[2] = '.'; host_atspi_registry_name[3] = '3'; host_atspi_registry_name[4] = 0;
    window.keyboard_focused = 1;
    if (host_atspi_observe_sender(&window, ":1.3") != TETRA_OK) return 2;
    if (recv(sockets[1], state, sizeof(state), MSG_DONTWAIT) >= 0) return 12;
    if (host_atspi_observe_sender(&window, ":1.4") != TETRA_OK) return 13;
    if (!read_event(sockets[1], "/org/a11y/atspi/accessible/root", "org.a11y.atspi.Event.Window", "Activate", "", 0)) return 3;
    if (!read_event(sockets[1], "/org/a11y/atspi/accessible/k00000007_00000001", "org.a11y.atspi.Event.Object", "StateChanged", "focused", 1)) return 4;
    state_length = host_atspi_append_state(state, sizeof(state), &window, root, 0);
    if (state_length != 12 || (host_u32(state + 4) & (1u << 1)) == 0u) return 5;
    put(packet, 148, 0); put(packet, 244, 32);
    if (host_atspi_sync_accessibility_focus(&window) != TETRA_OK) return 6;
    if (!read_event(sockets[1], "/org/a11y/atspi/accessible/k00000007_00000001", "org.a11y.atspi.Event.Object", "StateChanged", "focused", 0)) return 7;
    if (!read_event(sockets[1], "/org/a11y/atspi/accessible/k0000000a_00000001", "org.a11y.atspi.Event.Object", "StateChanged", "focused", 1)) return 8;
    window.keyboard_focused = 0;
    if (host_atspi_sync_accessibility_focus(&window) != TETRA_OK) return 9;
    if (!read_event(sockets[1], "/org/a11y/atspi/accessible/k0000000a_00000001", "org.a11y.atspi.Event.Object", "StateChanged", "focused", 0)) return 10;
    if (!read_event(sockets[1], "/org/a11y/atspi/accessible/root", "org.a11y.atspi.Event.Window", "Deactivate", "", 0)) return 11;
    close(sockets[0]); close(sockets[1]); host_atspi_fd = -1; host_atspi_embedded = 0;
    return 0;
}
`)
}

func TestSurfaceHostV2LinuxRetainsValidatedCanonicalAccessibilityGeneration(t *testing.T) {
	compileAndRunSurfaceHostHarness(t, "accessibility", `
#include <stdint.h>
#include "native/surface_host_v2_linux_x64.c"

static void put(uint8_t *bytes, int32_t offset, uint32_t value) {
    host_put_u32(bytes + offset, value);
}

int main(void) {
    uint8_t payload[160] = {0};
    const uint8_t name[] = {0xd0,0x97,0xd1,0x96,0xd0,0xb1,0xd1,0x80,0xd0,0xb0,0xd1,0x82,0xd0,0xb8};
    int32_t index, handle = 65;
    host_windows[0].active = 1;
    host_windows[0].epoch = 1;
    host_windows[0].fd = -1;
    put(payload, 0, HOST_ACCESSIBILITY_MAGIC); put(payload, 4, 2); put(payload, 8, 7); put(payload, 12, 1);
    put(payload, 16, 24); put(payload, 20, 128); put(payload, 24, sizeof(name)); put(payload, 28, 128 + sizeof(name));
    put(payload, 32, 1); put(payload, 36, 1); put(payload, 40, (uint32_t)-1); put(payload, 44, (uint32_t)-1);
    put(payload, 48, 7); put(payload, 52, 0); put(payload, 56, 91); put(payload, 60, 0); put(payload, 64, sizeof(name));
    put(payload, 68, (uint32_t)-1); put(payload, 72, 0); put(payload, 76, (uint32_t)-1); put(payload, 80, 0);
    put(payload, 84, 0); put(payload, 88, 0); put(payload, 92, 120 * 64); put(payload, 96, 32 * 64);
    put(payload, 100, (uint32_t)-1); put(payload, 104, (uint32_t)-1); put(payload, 108, (uint32_t)-1); put(payload, 112, (uint32_t)-1);
    put(payload, 116, 0); put(payload, 120, 0); put(payload, 124, 0);
    for (index = 0; index < (int32_t)sizeof(name); index++) payload[128 + index] = name[index];
    if (__tetra_surface_host_v2_accessibility(handle, 7, payload, 128 + sizeof(name)) != TETRA_OK) return 1;
    if (host_windows[0].accessibility_generation != 7 || host_windows[0].accessibility_nodes != 1 || host_windows[0].accessibility_length != 128 + (int32_t)sizeof(name)) return 2;
    if (host_windows[0].accessibility_bytes[128] != 0xd0 || host_windows[0].accessibility_bytes[141] != 0xb8) return 3;
    payload[0] = 0;
    if (__tetra_surface_host_v2_accessibility(handle, 8, payload, 128 + sizeof(name)) != TETRA_INVALID || host_windows[0].accessibility_generation != 7) return 4;
    payload[0] = (uint8_t)HOST_ACCESSIBILITY_MAGIC;
    if (__tetra_surface_host_v2_accessibility(handle, 7, payload, 128 + sizeof(name)) != TETRA_INVALID) return 5;
    host_clear_accessibility(&host_windows[0]);
    if (host_windows[0].accessibility_bytes || host_windows[0].accessibility_generation != 0) return 6;
    return 0;
}
`)
}
