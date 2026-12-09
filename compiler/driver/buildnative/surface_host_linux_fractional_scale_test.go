package buildnative

import "testing"

func TestSurfaceHostV2LinuxFractionalScaleAndViewportWireContract(t *testing.T) {
	compileAndRunSurfaceHostHarness(t, "fractional-scale", `
#include <stdint.h>
#include <sys/socket.h>
#include <unistd.h>
#undef AF_UNIX
#undef SOCK_STREAM
#undef SOCK_CLOEXEC
#include "native/surface_host_v2_linux_x64.c"

static void send_word(int fd, uint32_t value) {
    uint8_t bytes[4];
    host_put_u32(bytes, value);
    if (write(fd, bytes, 4) != 4) _exit(90);
}

int main(void) {
    int sockets[2];
    host_window window = {0};
    host_event event = {0};
    uint8_t message[16] = {0};
    if (socketpair(AF_UNIX, SOCK_STREAM, 0, sockets) != 0) return 1;
    window.fd = sockets[1];
    window.epoch = 6;
    window.fractional_scale = 57;
    window.viewport = 58;
    window.logical_width_26_6 = 320 * 64;
    window.logical_height_26_6 = 200 * 64;
    window.scale_26_6 = 64;
    send_word(sockets[0], 57);
    send_word(sockets[0], (12u << 16));
    send_word(sockets[0], 150);
    if (host_handle_message(&window, 0, &event) != 1) return 2;
    if (event.kind != 14 || event.window != 385 || event.code != 150 || event.x != 80) return 3;
    if (window.scale_26_6 != 80 || window.physical_width != 400 || window.physical_height != 250) return 4;
    if (host_set_viewport_destination(&window) != TETRA_OK) return 5;
    if (read(sockets[0], message, 16) != 16) return 6;
    if (host_u32(message) != 58 || host_u32(message + 4) != ((16u << 16) | 2u)) return 7;
    if (host_u32(message + 8) != 320 || host_u32(message + 12) != 200) return 8;
    close(sockets[0]);
    close(sockets[1]);
    return 0;
}
`)
}
