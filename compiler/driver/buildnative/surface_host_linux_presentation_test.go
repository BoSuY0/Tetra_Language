package buildnative

import "testing"

func TestSurfaceHostV2LinuxRequestsAndRetainsPresentationFeedback(t *testing.T) {
	compileAndRunSurfaceHostHarness(t, "presentation-feedback", `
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
    uint8_t request[16];
    uint8_t global[28] = {0};
    uint32_t object, header, surface, feedback;
    int32_t metrics[10] = {0}, correlated[18] = {0};
    host_runtime_metrics captured = {0};
    int32_t index;
    if (socketpair(AF_UNIX, SOCK_STREAM, 0, sockets) != 0) return 1;
    window.fd = sockets[1];
    window.epoch = 5;
    window.next_id = 56;
    host_put_u32(global, 9);
    host_put_u32(global + 4, 16);
    for (index = 0; index < 15; index++) global[8 + index] = (uint8_t)"wp_presentation"[index];
    host_put_u32(global + 24, 2);
    if (host_parse_global(&window, global, 28) != TETRA_OK || window.presentation_name != 9 || window.presentation_version != 2) return 14;
    window.presentation = 42;
    window.surface = 41;
    if (host_request_presentation_feedback(&window) != TETRA_OK || window.presentation_feedback[0] != 56 || window.presentation_feedback_count != 1) return 2;
    captured.valid = 1;
    captured.generation = 91;
    captured.flags = 5;
    captured.frame_build_micros = 4000;
    captured.raster_micros = 3000;
    captured.input_timestamp_ms = 345678000;
    captured.input_serial = 77;
    captured.worker_wakeups = 2;
    host_bind_presentation_metrics(&window, captured);
    if (read(sockets[0], request, sizeof(request)) != (int)sizeof(request)) return 3;
    object = host_u32(request);
    header = host_u32(request + 4);
    surface = host_u32(request + 8);
    feedback = host_u32(request + 12);
    if (object != 42 || (header & 0xffffu) != 1 || (header >> 16) != 16 || surface != 41 || feedback != 56) return 4;
    if (host_request_presentation_feedback(&window) != TETRA_OK || window.presentation_feedback[1] != 57 || window.presentation_feedback_count != 2) return 11;
    if (read(sockets[0], request, sizeof(request)) != (int)sizeof(request) || host_u32(request + 12) != 57) return 12;
    if (host_request_presentation_feedback(&window) != TETRA_OK || window.next_id != 58 || window.presentation_feedback_count != 2) return 13;

    send_word(sockets[0], 42);
    send_word(sockets[0], (12u << 16));
    send_word(sockets[0], 7);
    if (host_handle_message(&window, 3, &event) != 0 || window.presentation_clock_id != 7) return 5;

    send_word(sockets[0], 56);
    send_word(sockets[0], (36u << 16) | 1u);
    send_word(sockets[0], 1);
    send_word(sockets[0], 2);
    send_word(sockets[0], 345678901);
    send_word(sockets[0], 16666666);
    send_word(sockets[0], 3);
    send_word(sockets[0], 4);
    send_word(sockets[0], 7);
    if (host_handle_message(&window, 3, &event) != 0) return 6;
    if (window.presentation_feedback[0] != 0 || window.presentation_feedback[1] != 57 || window.presentation_feedback_count != 1 || window.presentation_sec_hi != 1 || window.presentation_sec_lo != 2 ||
        window.presentation_nsec != 345678901 || window.presentation_refresh_nsec != 16666666 ||
        window.presentation_seq_hi != 3 || window.presentation_seq_lo != 4 || window.presentation_flags != 7 ||
        !window.last_presented_metrics.valid || window.last_presented_metrics.generation != 91) return 7;
    send_word(sockets[0], 57);
    send_word(sockets[0], (36u << 16) | 1u);
    send_word(sockets[0], 8);
    send_word(sockets[0], 9);
    send_word(sockets[0], 1000000000u);
    send_word(sockets[0], 16666666);
    send_word(sockets[0], 10);
    send_word(sockets[0], 11);
    send_word(sockets[0], 7);
    if (host_handle_message(&window, 3, &event) != -TETRA_INVALID || window.presentation_feedback[1] != 57 ||
        window.presentation_feedback_count != 1 || window.presentation_sec_hi != 1 || window.presentation_nsec != 345678901) return 15;
    host_windows[0] = window;
    host_windows[0].active = 1;
    if (__tetra_surface_host_v2_metrics(321, 1, metrics, 10) != TETRA_OK || metrics[0] != 2 || metrics[1] != 7 ||
        metrics[2] != 1 || metrics[3] != 2 || metrics[4] != 345678901 || metrics[5] != 16666666 ||
        metrics[6] != 3 || metrics[7] != 4 || metrics[8] != 7 || metrics[9] != 0) return 8;
    if (__tetra_surface_host_v2_metrics(321, 2, correlated, 18) != TETRA_OK || correlated[0] != 2 || correlated[1] != 1 ||
        correlated[2] != 91 || correlated[3] != 5 || correlated[4] != 4000 || correlated[5] != 3000 ||
        correlated[6] != 0 || correlated[7] != 0 || correlated[8] != 345678000 || correlated[9] != 77 ||
        correlated[10] != 2 || correlated[11] != 7 || correlated[12] != 1 || correlated[13] != 2 ||
        correlated[14] != 345678901 || correlated[15] != 3 || correlated[16] != 4 || correlated[17] != 7) return 16;
    if (__tetra_surface_host_v2_metrics(321, 1, metrics, 9) != TETRA_CAPACITY ||
        __tetra_surface_host_v2_metrics(321, 2, correlated, 17) != TETRA_CAPACITY ||
        __tetra_surface_host_v2_metrics(321, 3, correlated, 18) != TETRA_INVALID) return 9;

    send_word(sockets[0], 57);
    send_word(sockets[0], (8u << 16) | 2u);
    if (host_handle_message(&window, 3, &event) != 0 || window.presentation_feedback[1] != 0 || window.presentation_feedback_count != 0 || window.presentation_discarded != 1) return 10;
    close(sockets[0]);
    close(sockets[1]);
    return 0;
}
`)
}
