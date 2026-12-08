#ifndef TETRA_SURFACE_VULKAN_WAYLAND_H
#define TETRA_SURFACE_VULKAN_WAYLAND_H

#include <stdbool.h>
#include <stdint.h>

struct wl_display;
struct wl_surface;
typedef struct SurfaceCanvas SurfaceCanvas;

// Use the window's existing display and surface. The host keeps ownership of both.
SurfaceCanvas *surface_vulkan_wayland_open(struct wl_display *display,
    struct wl_surface *surface, uint32_t width, uint32_t height);
void surface_vulkan_wayland_close(SurfaceCanvas *canvas);

// Run before_present immediately before the first queue present for this frame.
// The host can register a frame callback and send Wayland state before Vulkan commits.
int32_t surface_vulkan_wayland_present(SurfaceCanvas *canvas, uint32_t width, uint32_t height,
    const int32_t *spec, int32_t words, bool (*before_present)(void *), void *context);

#endif
