package buildnative

import "testing"

func TestSurfaceHostV2LinuxFrameCallbackBecomesCanonicalEvent(t *testing.T) {
	compileAndRunSurfaceHostHarness(t, "frame-callback", `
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
    if (socketpair(AF_UNIX, SOCK_STREAM, 0, sockets) != 0) return 1;
    window.fd = sockets[1];
    window.epoch = 5;
    window.frame_callback = 56;
    send_word(sockets[0], 56);
    send_word(sockets[0], (12u << 16));
    send_word(sockets[0], 777);
    if (host_handle_message(&window, 3, &event) != 1) return 2;
    if (event.kind != 17 || event.window != 324 || event.timestamp != 777 || window.frame_callback != 0) return 3;
    close(sockets[0]);
    close(sockets[1]);
    return 0;
}
`)
}
