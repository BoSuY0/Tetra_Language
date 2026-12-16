#ifndef TETRA_SURFACE_LINUX_WINDOW_H
#define TETRA_SURFACE_LINUX_WINDOW_H

#include "surface_linux.h"

#define SURFACE_TEXT_LIMIT (4u * 1024u * 1024u)
#define SURFACE_EVENTS 256

typedef struct {
    int32_t words[SURFACE_EVENT_WORDS];
    uint8_t *text;
} SurfaceEvent;

typedef struct SurfaceWindow SurfaceWindow;
typedef struct {
    void (*close)(SurfaceWindow *);
    int (*poll)(SurfaceWindow *, int);
    int (*cursor)(SurfaceWindow *, int);
    int (*copy)(SurfaceWindow *, const uint8_t *, size_t);
    int (*paste)(SurfaceWindow *);
    int (*ime)(SurfaceWindow *, bool, const uint8_t *, size_t, int, int, const int32_t *);
} SurfaceWindowOps;

struct SurfaceWindow {
    const SurfaceWindowOps *ops;
    void *state;
    void *display;
    void *wayland_surface;
    void *wayland_shm;
    unsigned long x11_window;
    SurfaceEvent events[SURFACE_EVENTS];
    size_t text_bytes;
    unsigned first, count;
    int backend, width, height, pixel_width, pixel_height, scale, refresh;
    bool closed, overflow;
};

bool surface_wayland_window(SurfaceWindow *, const char *);
bool surface_x11_window(SurfaceWindow *, const char *);
void surface_window_close(SurfaceWindow *);
void surface_window_size(SurfaceWindow *, int, int, int, int);
bool surface_window_event(SurfaceWindow *, int, int, int, int, int, const void *, size_t);
int surface_window_next(SurfaceWindow *, int32_t *, uint8_t *, size_t);
void surface_window_drop_uris(SurfaceWindow *, const uint8_t *, size_t);
bool surface_utf8(const uint8_t *, size_t);
bool surface_utf8_boundary(const uint8_t *, size_t, int);

#endif
