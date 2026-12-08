#include <stdint.h>
#include <stdio.h>
#include <string.h>

int32_t __tetra_surface_host_v2_window_create(const int32_t *, int32_t, int32_t *);
int32_t __tetra_surface_host_v2_window_destroy(int32_t);
int32_t __tetra_surface_host_v2_metrics(int32_t, int32_t, int32_t *, int32_t);
int32_t __tetra_surface_host_v2_wait_events(int32_t *, int32_t, int32_t *, int32_t);
int32_t __tetra_surface_host_v2_present_scene(int32_t, const uint8_t *, int32_t,
    const int32_t *, int32_t);
int32_t __tetra_surface_host_v2_acquire_frame(int32_t, int32_t, int32_t *, int32_t);
uintptr_t __tetra_surface_host_v2_frame_mapping(int32_t, int32_t);
int32_t __tetra_surface_host_v2_present_damage(int32_t, const uint8_t *, int32_t);

static void word(uint8_t *bytes, int index, uint32_t value) {
    memcpy(bytes + index * 4, &value, sizeof(value));
}

static void make_packet(uint8_t *packet, int32_t handle, const int32_t *window,
        int32_t generation) {
    static const uint32_t header[] = {
        843600724u, 2, 256, 416, 0, 0, 0, 0, 0, 0, 0, 5, 0,
        256, 76, 336, 0, 336, 32, 368, 48, 416, 0,
    };
    memcpy(packet, header, sizeof(header));
    word(packet, 5, (uint32_t)handle);
    word(packet, 6, (uint32_t)generation);
    word(packet, 7, (uint32_t)window[1]);
    word(packet, 8, (uint32_t)window[2]);
    word(packet, 9, (uint32_t)window[3]);
    word(packet, 10, (uint32_t)generation);
    word(packet + 256, 0, 843859028u);
    word(packet + 256, 1, 2);
    word(packet + 256, 2, (uint32_t)generation);
    word(packet + 256, 3, 11);
    word(packet + 256, 4, 2);
    word(packet + 280, 0, 1145850956u);
    word(packet + 280, 1, (uint32_t)generation);
    word(packet + 280, 2, 11);
    word(packet + 280, 7, 65536);
    word(packet + 280, 8, 65536);
    word(packet + 324, 0, 1145850956u);
    word(packet + 336, 0, 843924564u);
    word(packet + 336, 1, 2);
    word(packet + 336, 2, (uint32_t)generation);
    word(packet + 336, 3, 1);
    word(packet + 336, 4, 64);
    word(packet + 368, 0, 844383565u);
    word(packet + 368, 1, 2);
    word(packet + 368, 2, (uint32_t)generation);
}

static int wait_for_presented(int32_t handle, int32_t generation) {
    int32_t metrics[18];
    int32_t events[4096], required;
    for (int attempt = 0; attempt < 12; ++attempt) {
        if (__tetra_surface_host_v2_wait_events(events, 4096, &required, 250) != 0 ||
            __tetra_surface_host_v2_metrics(handle, 2, metrics, 18) != 0) return 0;
        if (metrics[1] == 1 && metrics[2] == generation) return 1;
    }
    return 0;
}

int main(void) {
    int32_t spec[10] = {2, 320 * 64, 200 * 64, 64, 0, 0, 5, 0,
        'T' | ('e' << 8) | ('t' << 16), 'r' | ('a' << 8)};
    int32_t handle = 0, metrics[12];
    uint8_t packet[416] = {0};
    if (__tetra_surface_host_v2_window_create(spec, 10, &handle) != 0) return 1;
    if (__tetra_surface_host_v2_metrics(handle, 0, metrics, 12) != 0) return 2;
    make_packet(packet, handle, metrics, 80);
    int32_t scene[14] = {metrics[4], metrics[5], 1, 1, 0, 0, metrics[4], metrics[5],
        (int32_t)UINT32_C(0xffc04080), 0, 0, 0, 0, 0};
    ++scene[0];
    if (__tetra_surface_host_v2_present_scene(handle, packet, 416, scene, 14) != 2) return 10;
    --scene[0];
    int32_t status = __tetra_surface_host_v2_present_scene(handle, packet, 416, scene, 14);
    if (status != 0) {
        fprintf(stderr, "Wayland swapchain status %d\n", status);
        return 3;
    }
    if (!wait_for_presented(handle, 80)) return 4;
    if (__tetra_surface_host_v2_metrics(handle, 0, metrics, 12) != 0 ||
            metrics[8] != 1 || metrics[9] != 0) return 5;

    // A CPU frame can replace the GPU frame on the same window.
    int32_t lease[6];
    if (__tetra_surface_host_v2_acquire_frame(handle, metrics[6] * metrics[5], lease, 6) != 0) {
        return 6;
    }
    uint32_t *pixels = (uint32_t *)__tetra_surface_host_v2_frame_mapping(handle, lease[0]);
    if (pixels == NULL) return 7;
    for (int32_t i = 0; i < lease[4] / 4; ++i) pixels[i] = UINT32_C(0xff1c8050);
    make_packet(packet, handle, metrics, 81);
    if (__tetra_surface_host_v2_present_damage(handle, packet, 416) != 0 ||
            !wait_for_presented(handle, 81)) return 8;
    if (__tetra_surface_host_v2_window_destroy(handle) != 0) return 9;
    puts("Wayland swapchain and CPU fallback presented on the same window");
    return 0;
}
