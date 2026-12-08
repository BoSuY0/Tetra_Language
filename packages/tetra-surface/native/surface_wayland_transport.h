#ifndef TETRA_SURFACE_WAYLAND_TRANSPORT_H
#define TETRA_SURFACE_WAYLAND_TRANSPORT_H

#include <stdbool.h>
#include <stddef.h>
#include <stdint.h>

typedef struct SurfaceWayland SurfaceWayland;
struct wl_display;
struct wl_surface;

// The transport takes ownership of fd, including on failure.
SurfaceWayland *surface_wayland_connect(int fd);
void surface_wayland_close(SurfaceWayland *connection);
struct wl_display *surface_wayland_display(const SurfaceWayland *connection);
struct wl_surface *surface_wayland_surface(SurfaceWayland *connection, uint32_t object);

// Match the host's wire-message interface. fd is -1 for a request without a descriptor.
bool surface_wayland_send(SurfaceWayland *connection, uint32_t object, uint16_t opcode,
    const uint8_t *payload, size_t bytes, int fd);

// Dispatch events that libwayland already read. Return 1 if a message is ready,
// 0 if there is no message, or -1 on connection failure.
int surface_wayland_pending(SurfaceWayland *connection);
// Return the same status as pending. The caller owns any fd returned with a message.
int surface_wayland_receive(SurfaceWayland *connection, bool blocking, uint32_t *object,
    uint16_t *opcode, uint8_t *payload, size_t capacity, size_t *bytes, int *fd);

#endif
