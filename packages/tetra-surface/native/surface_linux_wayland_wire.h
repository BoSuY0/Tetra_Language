#ifndef TETRA_SURFACE_LINUX_WAYLAND_WIRE_H
#define TETRA_SURFACE_LINUX_WAYLAND_WIRE_H

#include <wayland-client-core.h>

// Use the existing in-tree protocol tables. The authenticated object imports
// calls, so the inline Wayland API must refer to local interface data.
#define wl_display_interface protocol_wl_display
#define wl_registry_interface protocol_wl_registry
#define wl_callback_interface protocol_wl_callback
#define wl_compositor_interface protocol_wl_compositor
#define wl_shm_pool_interface protocol_wl_shm_pool
#define wl_shm_interface protocol_wl_shm
#define wl_buffer_interface protocol_wl_buffer
#define wl_data_offer_interface protocol_wl_data_offer
#define wl_data_source_interface protocol_wl_data_source
#define wl_data_device_interface protocol_wl_data_device
#define wl_data_device_manager_interface protocol_wl_data_device_manager
#define wl_shell_interface protocol_wl_shell
#define wl_shell_surface_interface protocol_wl_shell_surface
#define wl_surface_interface protocol_wl_surface
#define wl_seat_interface protocol_wl_seat
#define wl_pointer_interface protocol_wl_pointer
#define wl_keyboard_interface protocol_wl_keyboard
#define wl_touch_interface protocol_wl_touch
#define wl_output_interface protocol_wl_output
#define wl_region_interface protocol_wl_region
#define wl_subcompositor_interface protocol_wl_subcompositor
#define wl_subsurface_interface protocol_wl_subsurface
#define wl_fixes_interface protocol_wl_fixes

typedef struct {
    const struct wl_interface *interface;
    uint64_t request_destructors, event_destructors;
} SurfaceWaylandInterface;
#include "surface_wayland_protocols.inc"
#include <wayland-client-protocol.h>

static inline struct wl_proxy *surface_proxy(void *object) { return object; }

#define SURFACE_WL_CALL(o, op, ...)                                                                \
    wl_proxy_marshal_flags(surface_proxy(o), op, NULL, wl_proxy_get_version(surface_proxy(o)), 0,  \
                           __VA_ARGS__)
#define SURFACE_WL_NEW(o, op, iface, ...)                                                          \
    wl_proxy_marshal_flags(surface_proxy(o), op, &protocol_##iface,                                \
                           wl_proxy_get_version(surface_proxy(o)), 0, NULL, __VA_ARGS__)
#define SURFACE_WL_LISTEN(o, list, data)                                                           \
    wl_proxy_add_listener(surface_proxy(o), (void (**)(void)) & (list), data)

static inline void surface_wl_destroy(struct wl_proxy *proxy) {
    if (proxy)
        wl_proxy_marshal_flags(proxy, 0, NULL, wl_proxy_get_version(proxy),
                               WL_MARSHAL_FLAG_DESTROY);
}

#endif
