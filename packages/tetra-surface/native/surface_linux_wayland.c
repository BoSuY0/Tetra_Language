#define _GNU_SOURCE
#include "surface_linux_window.h"
#include "surface_linux_wayland_wire.h"

#include <errno.h>
#include <fcntl.h>
#include <limits.h>
#include <locale.h>
#include <poll.h>
#include <signal.h>
#include <stdlib.h>
#include <string.h>
#include <sys/mman.h>
#include <unistd.h>
#include <wayland-cursor.h>
#include <xkbcommon/xkbcommon.h>
#include <xkbcommon/xkbcommon-compose.h>

enum { OUTPUTS = 16, OFFERS = 16, SENDS = 4 };
static const char mime_utf8[] = "text/plain;charset=utf-8";
static const char mime_text[] = "text/plain";
static const char mime_uri[] = "text/uri-list";

typedef struct Wayland Wayland;
typedef struct {
    Wayland *owner;
    struct wl_output *object;
    uint32_t name;
    int scale, refresh;
    bool entered;
} Output;

typedef struct {
    struct wl_data_offer *object;
    unsigned formats;
    uint32_t action;
} Offer;

typedef struct {
    int fd;
    uint8_t *data;
    size_t size, capacity, offset;
    uint64_t deadline;
} Transfer;

struct Wayland {
    SurfaceWindow *window;
    struct wl_display *display;
    struct wl_registry *registry;
    struct wl_compositor *compositor;
    struct wl_shm *shm;
    struct wl_surface *surface, *cursor_surface;
    struct wl_seat *seat;
    uint32_t seat_name;
    struct wl_pointer *pointer;
    struct wl_keyboard *keyboard;
    struct wl_data_device_manager *data_manager;
    struct wl_data_device *device;
    struct wl_data_source *source;
    struct wl_proxy *wm, *xdg, *toplevel, *viewporter, *viewport;
    struct wl_proxy *scale_manager, *fractional, *cursor_manager, *cursor, *ime_manager, *input;
    struct wl_cursor_theme *themes[17];
    struct xkb_context *xkb;
    struct xkb_keymap *map;
    struct xkb_state *keys;
    struct xkb_compose_state *compose;
    Output outputs[OUTPUTS];
    Offer offers[OFFERS], *selection, *drag, *drop;
    Transfer recv, sends[SENDS];
    uint8_t *copy;
    size_t copy_bytes;
    uint32_t serial, pointer_serial, repeat_key, ime_serial;
    uint64_t next_repeat;
    int32_t pointer_x, pointer_y, axis[2], wheel[2], discrete[2], axis_source;
    int cursor_shape, scale, configured_width, configured_height;
    int repeat_rate, repeat_delay;
    int cursor_byte, anchor, rect[4], preedit_begin, preedit_end;
    uint32_t delete_before, delete_after;
    size_t preedit_len, commit_len;
    char surrounding[4001], preedit[4001], commit[4001];
    bool configured, ime_focus, ime_enabled, ime_active, ime_dirty, ime_pending, preedit_showing;
};

static int32_t saturated_add(int32_t a, int32_t b) {
    int64_t sum = (int64_t)a + b;
    return sum > INT32_MAX ? INT32_MAX : sum < INT32_MIN ? INT32_MIN : (int32_t)sum;
}

static void update_cursor(Wayland *s) {
    if (!s->pointer_serial || !s->pointer) return;
    if (s->cursor_shape == SURFACE_CURSOR_NONE) {
        wl_pointer_set_cursor(s->pointer, s->pointer_serial, NULL, 0, 0);
        return;
    }
    static const uint32_t shapes[] = {1, 9, 4, 8, 13, 26, 27, 6};
    if (s->cursor) {
        SURFACE_WL_CALL(s->cursor, 1, s->pointer_serial, shapes[s->cursor_shape]);
        return;
    }
    if (!s->shm) return;
    static const char names[][24] = {
        "left_ptr",          "xterm", "hand2", "crosshair", "fleur", "sb_h_double_arrow",
        "sb_v_double_arrow", "watch",
    };
    int scale = (s->window->scale + 119) / 120;
    // A compositor can still use a buffer from the previous scale.
    if (!s->themes[scale]) s->themes[scale] = wl_cursor_theme_load(NULL, 24 * scale, s->shm);
    struct wl_cursor_theme *theme = s->themes[scale];
    if (!theme) return;
    struct wl_cursor *cursor = wl_cursor_theme_get_cursor(theme, names[s->cursor_shape]);
    if (!cursor) cursor = wl_cursor_theme_get_cursor(theme, "left_ptr");
    if (!cursor || !cursor->image_count) return;
    struct wl_cursor_image *image = cursor->images[0];
    struct wl_buffer *buffer = wl_cursor_image_get_buffer(image);
    if (!buffer) return;
    if (!s->cursor_surface) s->cursor_surface = wl_compositor_create_surface(s->compositor);
    if (!s->cursor_surface) return;
    if (wl_surface_get_version(s->cursor_surface) >= WL_SURFACE_SET_BUFFER_SCALE_SINCE_VERSION &&
        image->width % (unsigned)scale == 0 && image->height % (unsigned)scale == 0)
        wl_surface_set_buffer_scale(s->cursor_surface, scale);
    else
        scale = 1;
    wl_pointer_set_cursor(s->pointer, s->pointer_serial, s->cursor_surface,
                          (int32_t)image->hotspot_x / scale, (int32_t)image->hotspot_y / scale);
    wl_surface_attach(s->cursor_surface, buffer, 0, 0);
    wl_surface_damage(s->cursor_surface, 0, 0, INT32_MAX, INT32_MAX);
    wl_surface_commit(s->cursor_surface);
}

static void resize(Wayland *s) {
    int scale = 120, refresh = 0;
    for (unsigned i = 0; i < OUTPUTS; i++) {
        Output *o = &s->outputs[i];
        if (!o->entered) continue;
        if (o->scale * 120 > scale) scale = o->scale * 120;
        if (o->refresh > refresh) refresh = o->refresh;
    }
    if (s->scale > 0) scale = s->scale;
    if (!s->configured) return;
    int width = s->configured_width, height = s->configured_height;
    if (s->viewport) {
        SURFACE_WL_CALL(s->viewport, 2, width, height);
    } else if (wl_surface_get_version(s->surface) >= WL_SURFACE_SET_BUFFER_SCALE_SINCE_VERSION) {
        wl_surface_set_buffer_scale(s->surface, scale / 120);
    } else
        scale = 120;
    surface_window_size(s->window, width, height, scale, refresh);
    // A configure can occur before the surface enters the output.
    update_cursor(s);
}

static void output_geometry(void *data, struct wl_output *o, int32_t x, int32_t y, int32_t pw,
                            int32_t ph, int32_t subpixel, const char *make, const char *model,
                            int32_t transform) {
    (void)data;
    (void)o;
    (void)x;
    (void)y;
    (void)pw;
    (void)ph;
    (void)subpixel;
    (void)make;
    (void)model;
    (void)transform;
}
static void output_mode(void *data, struct wl_output *o, uint32_t flags, int32_t w, int32_t h,
                        int32_t refresh) {
    (void)o;
    (void)w;
    (void)h;
    Output *out = data;
    if (flags & WL_OUTPUT_MODE_CURRENT) out->refresh = refresh;
    if (wl_output_get_version(o) == 1) resize(out->owner);
}
static void output_done(void *data, struct wl_output *o) {
    (void)o;
    resize(((Output *)data)->owner);
}
static void output_scale(void *data, struct wl_output *o, int32_t scale) {
    (void)o;
    Output *out = data;
    if (scale > 0 && scale <= 16) out->scale = scale;
}
static const struct wl_output_listener output_listener = {
    .geometry = output_geometry,
    .mode = output_mode,
    .done = output_done,
    .scale = output_scale,
};

static void surface_output(Wayland *s, struct wl_output *o, bool entered) {
    for (unsigned i = 0; i < OUTPUTS; i++) {
        if (s->outputs[i].object != o) continue;
        s->outputs[i].entered = entered;
        resize(s);
        break;
    }
}
static void surface_enter(void *data, struct wl_surface *surface, struct wl_output *o) {
    (void)surface;
    surface_output(data, o, true);
}
static void surface_leave(void *data, struct wl_surface *surface, struct wl_output *o) {
    (void)surface;
    surface_output(data, o, false);
}
static const struct wl_surface_listener surface_listener = {
    .enter = surface_enter,
    .leave = surface_leave,
};

static void preferred_scale(void *data, struct wl_proxy *object, uint32_t scale) {
    (void)object;
    Wayland *s = data;
    if (scale > 0 && scale <= 1920) s->scale = (int)scale;
    resize(s);
}
static const struct {
    void (*preferred)(void *, struct wl_proxy *, uint32_t);
} scale_listener = {preferred_scale};

static void xdg_ping(void *data, struct wl_proxy *object, uint32_t serial) {
    (void)data;
    SURFACE_WL_CALL(object, 3, serial);
}
static void xdg_configure(void *data, struct wl_proxy *xdg, uint32_t serial) {
    Wayland *s = data;
    SURFACE_WL_CALL(xdg, 4, serial);
    s->configured = true;
    resize(s);
}
static void toplevel_configure(void *data, struct wl_proxy *object, int32_t w, int32_t h,
                               struct wl_array *states) {
    (void)object;
    (void)states;
    Wayland *s = data;
    if (w > 0 && w <= 65535) s->configured_width = w;
    if (h > 0 && h <= 65535) s->configured_height = h;
}
static void toplevel_close(void *data, struct wl_proxy *object) {
    (void)object;
    Wayland *s = data;
    s->window->closed = true;
    surface_window_event(s->window, SURFACE_CLOSE, 0, 0, 0, 0, NULL, 0);
}
static const struct {
    void (*ping)(void *, struct wl_proxy *, uint32_t);
} wm_listener = {xdg_ping}, xdg_listener = {xdg_configure};
static const struct {
    void (*configure)(void *, struct wl_proxy *, int32_t, int32_t, struct wl_array *);
    void (*close)(void *, struct wl_proxy *);
} toplevel_listener = {toplevel_configure, toplevel_close};

static void pointer_enter(void *data, struct wl_pointer *p, uint32_t serial,
                          struct wl_surface *surface, wl_fixed_t x, wl_fixed_t y) {
    (void)p;
    Wayland *s = data;
    if (surface != s->surface) return;
    s->pointer_serial = serial;
    s->pointer_x = x;
    s->pointer_y = y;
    update_cursor(s);
    surface_window_event(s->window, SURFACE_POINTER, x, y, 1, 0, NULL, 0);
}
static void pointer_leave(void *data, struct wl_pointer *p, uint32_t serial,
                          struct wl_surface *surface) {
    (void)p;
    (void)serial;
    (void)surface;
    Wayland *s = data;
    s->pointer_serial = 0;
    surface_window_event(s->window, SURFACE_POINTER, s->pointer_x, s->pointer_y, 0, 0, NULL, 0);
}
static void pointer_motion(void *data, struct wl_pointer *p, uint32_t time, wl_fixed_t x,
                           wl_fixed_t y) {
    (void)p;
    (void)time;
    Wayland *s = data;
    s->pointer_x = x;
    s->pointer_y = y;
    surface_window_event(s->window, SURFACE_POINTER, x, y, 1, 0, NULL, 0);
}
static void pointer_button(void *data, struct wl_pointer *p, uint32_t serial, uint32_t time,
                           uint32_t button, uint32_t state) {
    (void)p;
    (void)time;
    Wayland *s = data;
    s->serial = serial;
    surface_window_event(s->window, SURFACE_BUTTON, (int)button, (int)state, s->pointer_x,
                         s->pointer_y, NULL, 0);
}
static void pointer_frame(void *data, struct wl_pointer *p) {
    (void)p;
    Wayland *s = data;
    if (s->axis[0] || s->axis[1])
        surface_window_event(s->window, SURFACE_SCROLL, s->axis[1], s->axis[0],
                             SURFACE_SCROLL_PIXELS, s->axis_source, NULL, 0);
    int x = s->wheel[1] ? s->wheel[1] : s->discrete[1];
    int y = s->wheel[0] ? s->wheel[0] : s->discrete[0];
    if (x || y)
        surface_window_event(s->window, SURFACE_SCROLL, x, y, SURFACE_SCROLL_WHEEL, s->axis_source,
                             NULL, 0);
    s->axis[0] = s->axis[1] = s->wheel[0] = s->wheel[1] = s->discrete[0] = s->discrete[1] = 0;
    s->axis_source = -1;
}
static void pointer_axis(void *data, struct wl_pointer *p, uint32_t time, uint32_t axis,
                         wl_fixed_t value) {
    (void)time;
    Wayland *s = data;
    if (axis < 2) s->axis[axis] = saturated_add(s->axis[axis], value);
    if (wl_pointer_get_version(p) < WL_POINTER_FRAME_SINCE_VERSION) pointer_frame(data, p);
}
static void pointer_source(void *data, struct wl_pointer *p, uint32_t source) {
    (void)p;
    ((Wayland *)data)->axis_source = (int)source;
}
static void pointer_stop(void *data, struct wl_pointer *p, uint32_t time, uint32_t axis) {
    (void)data;
    (void)p;
    (void)time;
    (void)axis;
}
static void pointer_discrete(void *data, struct wl_pointer *p, uint32_t axis, int32_t value) {
    (void)p;
    Wayland *s = data;
    if (axis < 2 && value <= INT32_MAX / 120 && value >= INT32_MIN / 120)
        s->discrete[axis] = saturated_add(s->discrete[axis], value * 120);
}
#ifdef WL_POINTER_AXIS_VALUE120_SINCE_VERSION
static void pointer_wheel(void *data, struct wl_pointer *p, uint32_t axis, int32_t value) {
    (void)p;
    Wayland *s = data;
    if (axis < 2) s->wheel[axis] = saturated_add(s->wheel[axis], value);
}
#endif
static const struct wl_pointer_listener pointer_listener = {
    .enter = pointer_enter,
    .leave = pointer_leave,
    .motion = pointer_motion,
    .button = pointer_button,
    .axis = pointer_axis,
    .frame = pointer_frame,
    .axis_source = pointer_source,
    .axis_stop = pointer_stop,
    .axis_discrete = pointer_discrete,
#ifdef WL_POINTER_AXIS_VALUE120_SINCE_VERSION
    .axis_value120 = pointer_wheel,
#endif
};

static void keymap(void *data, struct wl_keyboard *kb, uint32_t format, int fd, uint32_t bytes) {
    (void)kb;
    Wayland *s = data;
    char *map = MAP_FAILED;
    if (format == WL_KEYBOARD_KEYMAP_FORMAT_XKB_V1 && bytes > 0 && bytes <= 4u * 1024u * 1024u)
        map = mmap(NULL, bytes, PROT_READ, MAP_PRIVATE, fd, 0);
    close(fd);
    if (map == MAP_FAILED) return;
    struct xkb_keymap *parsed =
        xkb_keymap_new_from_buffer(s->xkb, map, bytes - (map[bytes - 1] == 0),
                                   XKB_KEYMAP_FORMAT_TEXT_V1, XKB_KEYMAP_COMPILE_NO_FLAGS);
    munmap(map, bytes);
    if (!parsed) return;
    struct xkb_state *state = xkb_state_new(parsed);
    if (!state) {
        xkb_keymap_unref(parsed);
        return;
    }
    xkb_state_unref(s->keys);
    xkb_keymap_unref(s->map);
    s->keys = state;
    s->map = parsed;
    s->next_repeat = 0;
}

static void keyboard_enter(void *data, struct wl_keyboard *kb, uint32_t serial,
                           struct wl_surface *surface, struct wl_array *keys) {
    (void)kb;
    (void)serial;
    (void)keys;
    Wayland *s = data;
    if (surface == s->surface) surface_window_event(s->window, SURFACE_FOCUS, 1, 0, 0, 0, NULL, 0);
}
static void keyboard_leave(void *data, struct wl_keyboard *kb, uint32_t serial,
                           struct wl_surface *surface) {
    (void)kb;
    (void)serial;
    (void)surface;
    Wayland *s = data;
    s->next_repeat = 0;
    s->serial = 0;
    if (s->compose) xkb_compose_state_reset(s->compose);
    surface_window_event(s->window, SURFACE_FOCUS, 0, 0, 0, 0, NULL, 0);
}

static void emit_key(Wayland *s, uint32_t raw, int status) {
    if (raw > UINT32_MAX - 8) return;
    uint32_t key = raw + 8, sym = 0;
    int mods = 0;
    if (s->keys) {
        sym = xkb_state_key_get_one_sym(s->keys, key);
        static const char names[][8] = {
            XKB_MOD_NAME_SHIFT,
            XKB_MOD_NAME_CTRL,
            XKB_MOD_NAME_ALT,
            XKB_MOD_NAME_LOGO,
        };
        for (unsigned i = 0; i < 4; i++) {
            if (xkb_state_mod_name_is_active(s->keys, names[i], XKB_STATE_MODS_EFFECTIVE) > 0)
                mods |= 1 << i;
        }
    }
    surface_window_event(s->window, SURFACE_KEY, (int)raw, (int)sym, status, mods, NULL, 0);
    if (!s->keys || !status || (mods & 10)) return;
    char text[128];
    int length = 0;
    if (s->compose && status != 2) {
        xkb_compose_state_feed(s->compose, sym);
        enum xkb_compose_status state = xkb_compose_state_get_status(s->compose);
        if (state == XKB_COMPOSE_COMPOSING) return;
        if (state == XKB_COMPOSE_COMPOSED)
            length = xkb_compose_state_get_utf8(s->compose, text, sizeof(text));
        if (state == XKB_COMPOSE_COMPOSED || state == XKB_COMPOSE_CANCELLED)
            xkb_compose_state_reset(s->compose);
    }
    if (!length) length = xkb_state_key_get_utf8(s->keys, key, text, sizeof(text));
    if (length > 0 && (size_t)length < sizeof(text) && (uint8_t)text[0] >= 32 && text[0] != 127)
        surface_window_event(s->window, SURFACE_TEXT, 0, 0, 0, 0, text, (size_t)length);
}
static void keyboard_key(void *data, struct wl_keyboard *kb, uint32_t serial, uint32_t time,
                         uint32_t key, uint32_t state) {
    (void)kb;
    (void)time;
    Wayland *s = data;
    s->serial = serial;
    if (!state && key == s->repeat_key) s->next_repeat = 0;
    if (state && s->repeat_rate && s->map && key <= UINT32_MAX - 8 &&
        xkb_keymap_key_repeats(s->map, key + 8)) {
        s->repeat_key = key;
        s->next_repeat = surface_linux_now() + (uint64_t)s->repeat_delay * 1000000u;
    }
    emit_key(s, key, state != 0);
}
static void keyboard_modifiers(void *data, struct wl_keyboard *kb, uint32_t serial,
                               uint32_t depressed, uint32_t latched, uint32_t locked,
                               uint32_t layout) {
    (void)kb;
    (void)serial;
    Wayland *s = data;
    if (s->keys) xkb_state_update_mask(s->keys, depressed, latched, locked, 0, 0, layout);
}
static void keyboard_repeat(void *data, struct wl_keyboard *kb, int32_t rate, int32_t delay) {
    (void)kb;
    Wayland *s = data;
    s->repeat_rate = rate > 0 && rate <= 1000 ? rate : 0;
    s->repeat_delay = delay > 0 ? delay : 0;
    if (!s->repeat_rate) s->next_repeat = 0;
}
static const struct wl_keyboard_listener key_listener = {
    .keymap = keymap,
    .enter = keyboard_enter,
    .leave = keyboard_leave,
    .key = keyboard_key,
    .modifiers = keyboard_modifiers,
    .repeat_info = keyboard_repeat,
};

static void transfer_close(Transfer *t) {
    if (t->fd >= 0) close(t->fd);
    free(t->data);
    *t = (Transfer){.fd = -1};
}

static void discard_offer(Wayland *s, Offer *o) {
    if (!o || !o->object || o == s->selection || o == s->drag || o == s->drop) return;
    wl_data_offer_destroy(o->object);
    *o = (Offer){0};
}

static Offer *find_offer(Wayland *s, struct wl_data_offer *object) {
    if (object)
        for (unsigned i = 0; i < OFFERS; i++) {
            if (s->offers[i].object == object) return &s->offers[i];
        }
    return NULL;
}

static void offer_mime(void *data, struct wl_data_offer *o, const char *mime) {
    (void)o;
    Offer *offer = data;
    if (strcmp(mime, mime_utf8) == 0) offer->formats |= 1u;
    if (strcmp(mime, mime_text) == 0) offer->formats |= 2u;
    if (strcmp(mime, mime_uri) == 0) offer->formats |= 4u;
}
static void offer_actions(void *data, struct wl_data_offer *o, uint32_t actions) {
    (void)data;
    (void)o;
    (void)actions;
}
static void offer_action(void *data, struct wl_data_offer *o, uint32_t action) {
    (void)o;
    ((Offer *)data)->action = action;
}
static const struct wl_data_offer_listener offer_listener = {
    .offer = offer_mime,
    .source_actions = offer_actions,
    .action = offer_action,
};

static void data_offer(void *data, struct wl_data_device *device, struct wl_data_offer *o) {
    (void)device;
    Wayland *s = data;
    for (unsigned i = 0; i < OFFERS; i++) {
        Offer *offer = &s->offers[i];
        if (offer->object) continue;
        offer->object = o;
        wl_data_offer_add_listener(o, &offer_listener, offer);
        return;
    }
    wl_data_offer_destroy(o);
}
static void data_enter(void *data, struct wl_data_device *device, uint32_t serial,
                       struct wl_surface *surface, wl_fixed_t x, wl_fixed_t y,
                       struct wl_data_offer *object) {
    (void)device;
    (void)x;
    (void)y;
    Wayland *s = data;
    Offer *old = s->drag;
    s->drag = find_offer(s, object);
    discard_offer(s, old);
    if (!s->drag) return;
    bool accept = surface == s->surface && (s->drag->formats & 4u) != 0;
    wl_data_offer_accept(object, serial, accept ? mime_uri : NULL);
    if (wl_data_offer_get_version(object) >= WL_DATA_OFFER_SET_ACTIONS_SINCE_VERSION) {
        uint32_t action = accept ? WL_DATA_DEVICE_MANAGER_DND_ACTION_COPY : 0;
        wl_data_offer_set_actions(object, action, action);
    }
}
static void data_leave(void *data, struct wl_data_device *device) {
    (void)device;
    Wayland *s = data;
    Offer *old = s->drag;
    s->drag = NULL;
    discard_offer(s, old);
}
static void data_motion(void *data, struct wl_data_device *device, uint32_t time, wl_fixed_t x,
                        wl_fixed_t y) {
    (void)data;
    (void)device;
    (void)time;
    (void)x;
    (void)y;
}
static int start_receive(Wayland *s, Offer *o, const char *mime, bool drop) {
    if (s->recv.fd >= 0) return SURFACE_RETRY;
    int fd[2];
    if (pipe2(fd, O_CLOEXEC) != 0) return SURFACE_UNAVAILABLE;
    if (fcntl(fd[0], F_SETFL, O_NONBLOCK) != 0) {
        close(fd[0]);
        close(fd[1]);
        return SURFACE_UNAVAILABLE;
    }
    wl_data_offer_receive(o->object, mime, fd[1]);
    close(fd[1]);
    s->recv.fd = fd[0];
    s->recv.deadline = surface_linux_now() + 5000000000u;
    s->drop = drop ? o : NULL;
    return SURFACE_OK;
}
static void data_drop(void *data, struct wl_data_device *device) {
    (void)device;
    Wayland *s = data;
    Offer *o = s->drag;
    if (!o || !(o->formats & 4u) ||
        (wl_data_offer_get_version(o->object) >= WL_DATA_OFFER_SET_ACTIONS_SINCE_VERSION &&
         o->action != WL_DATA_DEVICE_MANAGER_DND_ACTION_COPY))
        return;
    if (start_receive(s, o, mime_uri, true) != SURFACE_OK)
        surface_window_event(s->window, SURFACE_TRANSFER_FAILED, SURFACE_DROP, 0, 0, 0, NULL, 0);
}
static void data_selection(void *data, struct wl_data_device *device, struct wl_data_offer *o) {
    (void)device;
    Wayland *s = data;
    Offer *old = s->selection;
    s->selection = find_offer(s, o);
    discard_offer(s, old);
}
static const struct wl_data_device_listener data_listener = {
    .data_offer = data_offer,
    .enter = data_enter,
    .leave = data_leave,
    .motion = data_motion,
    .drop = data_drop,
    .selection = data_selection,
};

static void source_target(void *data, struct wl_data_source *source, const char *mime) {
    (void)data;
    (void)source;
    (void)mime;
}
static void source_send(void *data, struct wl_data_source *source, const char *mime, int32_t fd) {
    Wayland *s = data;
    if (source == s->source && (strcmp(mime, mime_utf8) == 0 || strcmp(mime, mime_text) == 0) &&
        s->copy_bytes && fcntl(fd, F_SETFL, O_NONBLOCK) == 0) {
        for (unsigned i = 0; i < SENDS; i++) {
            Transfer *t = &s->sends[i];
            if (t->fd >= 0) continue;
            uint8_t *copy = malloc(s->copy_bytes);
            if (!copy) break;
            memcpy(copy, s->copy, s->copy_bytes);
            *t = (Transfer){.fd = fd,
                            .data = copy,
                            .size = s->copy_bytes,
                            .deadline = surface_linux_now() + 5000000000u};
            return;
        }
    }
    close(fd);
}
static void source_cancelled(void *data, struct wl_data_source *source) {
    Wayland *s = data;
    if (source == s->source) {
        s->source = NULL;
        free(s->copy);
        s->copy = NULL;
        s->copy_bytes = 0;
    }
    wl_data_source_destroy(source);
}
static const struct wl_data_source_listener source_listener = {
    .target = source_target,
    .send = source_send,
    .cancelled = source_cancelled,
};

static ssize_t write_transfer(int fd, const void *data, size_t len) {
    // The reader can close at any time. Block SIGPIPE only on this thread.
    sigset_t sig, old, pending;
    sigemptyset(&sig);
    sigaddset(&sig, SIGPIPE);
    if (pthread_sigmask(SIG_BLOCK, &sig, &old) != 0) return -1;
    bool was_pending = sigpending(&pending) == 0 && sigismember(&pending, SIGPIPE) > 0;
    ssize_t n = write(fd, data, len);
    int error = errno;
    if (n < 0 && error == EPIPE && !was_pending) {
        struct timespec timeout = {0};
        (void)sigtimedwait(&sig, NULL, &timeout);
    }
    pthread_sigmask(SIG_SETMASK, &old, NULL);
    errno = error;
    return n;
}

static void receive_finish(Wayland *s, bool success) {
    Offer *drop = s->drop;
    if (success && drop) {
        surface_window_drop_uris(s->window, s->recv.data, s->recv.size);
        if (wl_data_offer_get_version(drop->object) >= WL_DATA_OFFER_FINISH_SINCE_VERSION)
            wl_data_offer_finish(drop->object);
    } else if (success && surface_utf8(s->recv.data, s->recv.size)) {
        surface_window_event(s->window, SURFACE_CLIPBOARD, 0, 0, 0, 0, s->recv.data, s->recv.size);
    } else {
        surface_window_event(s->window, SURFACE_TRANSFER_FAILED,
                             drop ? SURFACE_DROP : SURFACE_CLIPBOARD, 0, 0, 0, NULL, 0);
    }
    transfer_close(&s->recv);
    s->drop = NULL;
    discard_offer(s, drop);
}

static void receive_data(Wayland *s) {
    Transfer *t = &s->recv;
    uint8_t bytes[8192];
    for (int i = 0; i < 32; i++) {
        ssize_t n = read(t->fd, bytes, sizeof(bytes));
        if (n < 0 && errno == EINTR) continue;
        if (n < 0 && errno == EAGAIN) return;
        if (n <= 0 || (size_t)n > SURFACE_TEXT_LIMIT - t->size) {
            receive_finish(s, n == 0);
            return;
        }
        size_t need = t->size + (size_t)n;
        if (need > t->capacity) {
            size_t cap = t->capacity ? t->capacity * 2u : sizeof(bytes);
            if (cap < need) cap = need;
            uint8_t *data = realloc(t->data, cap);
            if (!data) {
                receive_finish(s, false);
                return;
            }
            t->capacity = cap;
            t->data = data;
        }
        memcpy(t->data + t->size, bytes, (size_t)n);
        t->size = need;
        t->deadline = surface_linux_now() + 5000000000u;
    }
}

static int wayland_copy(SurfaceWindow *w, const uint8_t *text, size_t len) {
    Wayland *s = w->state;
    if (!s->device) return SURFACE_UNAVAILABLE;
    if (!s->serial) return SURFACE_RETRY;
    uint8_t *copy = len ? malloc(len) : NULL;
    if (len && !copy) return SURFACE_LIMIT;
    struct wl_data_source *source = wl_data_device_manager_create_data_source(s->data_manager);
    if (!source) {
        free(copy);
        return SURFACE_UNAVAILABLE;
    }
    if (len) memcpy(copy, text, len);
    if (s->source) wl_data_source_destroy(s->source);
    free(s->copy);
    s->copy = copy;
    s->copy_bytes = len;
    s->source = source;
    wl_data_source_add_listener(source, &source_listener, s);
    wl_data_source_offer(source, mime_utf8);
    wl_data_source_offer(source, mime_text);
    wl_data_device_set_selection(s->device, source, s->serial);
    return SURFACE_OK;
}

static int wayland_paste(SurfaceWindow *w) {
    Wayland *s = w->state;
    if (s->source) {
        return surface_window_event(w, SURFACE_CLIPBOARD, 0, 0, 0, 0, s->copy, s->copy_bytes)
                   ? SURFACE_OK
                   : SURFACE_LIMIT;
    }
    Offer *o = s->selection;
    if (!o || !(o->formats & 3u)) return SURFACE_UNAVAILABLE;
    return start_receive(s, o, (o->formats & 1u) ? mime_utf8 : mime_text, false);
}

static void send_ime(Wayland *s) {
    if (!s->ime_focus || !s->input || !s->ime_dirty || s->ime_pending) return;
    if (!s->ime_enabled && !s->ime_active) return;
    if (!s->ime_active) wl_proxy_marshal_flags(s->input, 1, NULL, 1, 0);
    if (!s->ime_enabled) {
        wl_proxy_marshal_flags(s->input, 2, NULL, 1, 0);
    } else {
        SURFACE_WL_CALL(s->input, 3, s->surrounding, s->cursor_byte, s->anchor);
        SURFACE_WL_CALL(s->input, 6, s->rect[0], s->rect[1], s->rect[2], s->rect[3]);
    }
    wl_proxy_marshal_flags(s->input, 7, NULL, 1, 0);
    s->ime_active = s->ime_enabled;
    s->ime_dirty = false;
    s->ime_serial++;
}

static void ime_enter(void *data, struct wl_proxy *object, struct wl_surface *surface) {
    (void)object;
    Wayland *s = data;
    s->ime_focus = surface == s->surface;
    s->ime_pending = false;
    s->ime_dirty = true;
    send_ime(s);
}
static void ime_leave(void *data, struct wl_proxy *object, struct wl_surface *surface) {
    (void)object;
    (void)surface;
    Wayland *s = data;
    s->ime_focus = s->ime_active = s->ime_pending = false;
    s->preedit_len = s->commit_len = s->delete_before = s->delete_after = 0;
    if (s->preedit_showing) surface_window_event(s->window, SURFACE_PREEDIT, -1, -1, 0, 0, NULL, 0);
    s->preedit_showing = false;
}
static size_t ime_text(char *out, const char *text) {
    if (!text) return 0;
    size_t length = strlen(text);
    if (length > 4000 || !surface_utf8((const uint8_t *)text, length)) return 0;
    memcpy(out, text, length);
    return length;
}
static void ime_preedit(void *data, struct wl_proxy *object, const char *text, int32_t begin,
                        int32_t end) {
    (void)object;
    Wayland *s = data;
    s->preedit_len = ime_text(s->preedit, text);
    s->preedit_begin =
        surface_utf8_boundary((const uint8_t *)s->preedit, s->preedit_len, begin) ? begin : -1;
    s->preedit_end =
        surface_utf8_boundary((const uint8_t *)s->preedit, s->preedit_len, end) ? end : -1;
}
static void ime_commit(void *data, struct wl_proxy *object, const char *text) {
    (void)object;
    Wayland *s = data;
    s->commit_len = ime_text(s->commit, text);
}
static void ime_delete(void *data, struct wl_proxy *object, uint32_t before, uint32_t after) {
    (void)object;
    Wayland *s = data;
    s->delete_before = before;
    s->delete_after = after;
}
static void ime_done(void *data, struct wl_proxy *object, uint32_t serial) {
    (void)object;
    Wayland *s = data;
    if (s->ime_focus && s->ime_enabled) {
        if (s->preedit_showing)
            surface_window_event(s->window, SURFACE_PREEDIT, -1, -1, 0, 0, NULL, 0);
        if (s->delete_before || s->delete_after) {
            int before = s->delete_before > INT32_MAX ? INT32_MAX : (int)s->delete_before;
            int after = s->delete_after > INT32_MAX ? INT32_MAX : (int)s->delete_after;
            surface_window_event(s->window, SURFACE_DELETE, before, after, 0, 0, NULL, 0);
        }
        if (s->commit_len)
            surface_window_event(s->window, SURFACE_TEXT, 1, 0, 0, 0, s->commit, s->commit_len);
        if (s->preedit_len)
            surface_window_event(s->window, SURFACE_PREEDIT, s->preedit_begin, s->preedit_end, 0, 0,
                                 s->preedit, s->preedit_len);
        s->preedit_showing = s->preedit_len != 0;
    }
    s->preedit_len = s->commit_len = s->delete_before = s->delete_after = 0;
    s->ime_pending = serial != s->ime_serial;
    if (!s->ime_pending) send_ime(s);
}
static const struct {
    void (*enter)(void *, struct wl_proxy *, struct wl_surface *);
    void (*leave)(void *, struct wl_proxy *, struct wl_surface *);
    void (*preedit)(void *, struct wl_proxy *, const char *, int32_t, int32_t);
    void (*commit)(void *, struct wl_proxy *, const char *);
    void (*delete)(void *, struct wl_proxy *, uint32_t, uint32_t);
    void (*done)(void *, struct wl_proxy *, uint32_t);
} ime_listener = {ime_enter, ime_leave, ime_preedit, ime_commit, ime_delete, ime_done};

static int wayland_ime(SurfaceWindow *w, bool enable, const uint8_t *text, size_t bytes, int cursor,
                       int anchor, const int32_t *rect) {
    Wayland *s = w->state;
    if (!s->input) return SURFACE_UNAVAILABLE;
    if (bytes) memcpy(s->surrounding, text, bytes);
    s->surrounding[bytes] = 0;
    s->cursor_byte = cursor;
    s->anchor = anchor;
    memcpy(s->rect, rect, sizeof(s->rect));
    s->ime_enabled = enable;
    s->ime_dirty = true;
    if (!enable && s->preedit_showing) {
        surface_window_event(w, SURFACE_PREEDIT, -1, -1, 0, 0, NULL, 0);
        s->preedit_showing = false;
    }
    // Disable must not wait for an input method to acknowledge an earlier commit.
    if (!enable) s->ime_pending = false;
    send_ime(s);
    return SURFACE_OK;
}

static void sync_devices(Wayland *s) {
    if (!s->seat) return;
    if (s->ime_manager && !s->input) {
        s->input = SURFACE_WL_NEW(s->ime_manager, 1, zwp_text_input_v3, s->seat);
        s->ime_serial = 0;
        if (s->input) SURFACE_WL_LISTEN(s->input, ime_listener, s);
    }
    if (s->data_manager && !s->device) {
        s->device = wl_data_device_manager_get_data_device(s->data_manager, s->seat);
        if (s->device) wl_data_device_add_listener(s->device, &data_listener, s);
    }
    if (s->pointer && s->cursor_manager && !s->cursor)
        s->cursor = SURFACE_WL_NEW(s->cursor_manager, 1, wp_cursor_shape_device_v1, s->pointer);
}

static void release_pointer(Wayland *s) {
    if (!s->pointer) return;
    surface_wl_destroy(s->cursor);
    s->cursor = NULL;
    if (wl_pointer_get_version(s->pointer) >= WL_POINTER_RELEASE_SINCE_VERSION)
        wl_pointer_release(s->pointer);
    else
        wl_pointer_destroy(s->pointer);
    s->pointer = NULL;
    s->pointer_serial = 0;
}
static void release_keyboard(Wayland *s) {
    if (!s->keyboard) return;
    if (wl_keyboard_get_version(s->keyboard) >= WL_KEYBOARD_RELEASE_SINCE_VERSION)
        wl_keyboard_release(s->keyboard);
    else
        wl_keyboard_destroy(s->keyboard);
    s->keyboard = NULL;
    s->next_repeat = 0;
}

static void seat_capabilities(void *data, struct wl_seat *seat, uint32_t caps) {
    Wayland *s = data;
    if (caps & WL_SEAT_CAPABILITY_POINTER) {
        if (!s->pointer) {
            s->pointer = wl_seat_get_pointer(seat);
            if (s->pointer) wl_pointer_add_listener(s->pointer, &pointer_listener, s);
        }
    } else
        release_pointer(s);
    if (caps & WL_SEAT_CAPABILITY_KEYBOARD) {
        if (!s->keyboard) {
            s->keyboard = wl_seat_get_keyboard(seat);
            if (s->keyboard) wl_keyboard_add_listener(s->keyboard, &key_listener, s);
        }
    } else
        release_keyboard(s);
    sync_devices(s);
}
static void seat_name(void *data, struct wl_seat *seat, const char *name) {
    (void)data;
    (void)seat;
    (void)name;
}
static const struct wl_seat_listener seat_listener = {.capabilities = seat_capabilities,
                                                      .name = seat_name};

static uint32_t lesser(uint32_t a, uint32_t b) { return a < b ? a : b; }

static void registry_add(void *data, struct wl_registry *registry, uint32_t name, const char *iface,
                         uint32_t version) {
    Wayland *s = data;
    if (!s->compositor && strcmp(iface, "wl_compositor") == 0)
        s->compositor =
            wl_registry_bind(registry, name, &wl_compositor_interface, lesser(4, version));
    else if (!s->shm && strcmp(iface, "wl_shm") == 0)
        s->shm = wl_registry_bind(registry, name, &wl_shm_interface, 1);
    else if (!s->wm && strcmp(iface, "xdg_wm_base") == 0) {
        s->wm = wl_registry_bind(registry, name, &protocol_xdg_wm_base, 1);
        if (s->wm) SURFACE_WL_LISTEN(s->wm, wm_listener, s);
    } else if (!s->seat && strcmp(iface, "wl_seat") == 0) {
#ifdef WL_POINTER_AXIS_VALUE120_SINCE_VERSION
        const unsigned max_version = 8;
#else
        const unsigned max_version = 7;
#endif
        s->seat =
            wl_registry_bind(registry, name, &wl_seat_interface, lesser(max_version, version));
        s->seat_name = name;
        if (s->seat) wl_seat_add_listener(s->seat, &seat_listener, s);
    } else if (!s->viewporter && strcmp(iface, "wp_viewporter") == 0)
        s->viewporter = wl_registry_bind(registry, name, &protocol_wp_viewporter, 1);
    else if (!s->scale_manager && strcmp(iface, "wp_fractional_scale_manager_v1") == 0)
        s->scale_manager =
            wl_registry_bind(registry, name, &protocol_wp_fractional_scale_manager_v1, 1);
    else if (!s->cursor_manager && strcmp(iface, "wp_cursor_shape_manager_v1") == 0)
        s->cursor_manager =
            wl_registry_bind(registry, name, &protocol_wp_cursor_shape_manager_v1, 1);
    else if (!s->ime_manager && strcmp(iface, "zwp_text_input_manager_v3") == 0)
        s->ime_manager = wl_registry_bind(registry, name, &protocol_zwp_text_input_manager_v3, 1);
    else if (!s->data_manager && strcmp(iface, "wl_data_device_manager") == 0)
        s->data_manager =
            wl_registry_bind(registry, name, &wl_data_device_manager_interface, lesser(3, version));
    else if (strcmp(iface, "wl_output") == 0) {
        for (unsigned i = 0; i < OUTPUTS; i++) {
            Output *o = &s->outputs[i];
            if (o->object) continue;
            *o = (Output){.owner = s, .name = name, .scale = 1};
            o->object = wl_registry_bind(registry, name, &wl_output_interface, lesser(2, version));
            if (o->object) wl_output_add_listener(o->object, &output_listener, o);
            break;
        }
    }
    sync_devices(s);
}

static void release_seat(Wayland *s) {
    release_pointer(s);
    release_keyboard(s);
    if (s->device) {
        if (wl_data_device_get_version(s->device) >= WL_DATA_DEVICE_RELEASE_SINCE_VERSION)
            wl_data_device_release(s->device);
        else
            wl_data_device_destroy(s->device);
    }
    if (s->source) wl_data_source_destroy(s->source);
    s->source = NULL;
    s->device = NULL;
    free(s->copy);
    s->copy = NULL;
    s->copy_bytes = 0;
    s->selection = s->drag = s->drop = NULL;
    for (unsigned i = 0; i < OFFERS; i++) discard_offer(s, &s->offers[i]);
    transfer_close(&s->recv);
    for (unsigned i = 0; i < SENDS; i++) transfer_close(&s->sends[i]);
    surface_wl_destroy(s->input);
    s->input = NULL;
    s->ime_focus = s->ime_active = s->ime_pending = s->preedit_showing = false;
    s->serial = 0;
    if (s->seat) {
        if (wl_seat_get_version(s->seat) >= WL_SEAT_RELEASE_SINCE_VERSION)
            wl_seat_release(s->seat);
        else
            wl_seat_destroy(s->seat);
        s->seat = NULL;
    }
}

static void registry_remove(void *data, struct wl_registry *registry, uint32_t name) {
    (void)registry;
    Wayland *s = data;
    if (s->seat && s->seat_name == name) release_seat(s);
    for (unsigned i = 0; i < OUTPUTS; i++) {
        Output *o = &s->outputs[i];
        if (o->object && o->name == name) {
            wl_output_destroy(o->object);
            *o = (Output){0};
            resize(s);
        }
    }
}
static const struct wl_registry_listener registry_listener = {
    .global = registry_add,
    .global_remove = registry_remove,
};

static int transfer_wait(int timeout, uint64_t deadline, uint64_t now) {
    if (deadline <= now) return 0;
    uint64_t delay = (deadline - now + 999999u) / 1000000u;
    return delay < INT_MAX && (timeout < 0 || (int)delay < timeout) ? (int)delay : timeout;
}

static int wayland_poll(SurfaceWindow *w, int timeout_ms) {
    Wayland *s = w->state;
    while (wl_display_prepare_read(s->display) != 0) {
        if (wl_display_dispatch_pending(s->display) < 0) return SURFACE_UNAVAILABLE;
        if (w->count) timeout_ms = 0;
    }
    struct pollfd fds[SENDS + 2] = {{.fd = wl_display_get_fd(s->display), .events = POLLIN}};
    fds[1] = (struct pollfd){.fd = s->recv.fd, .events = POLLIN};
    for (unsigned i = 0; i < SENDS; i++)
        fds[i + 2] = (struct pollfd){.fd = s->sends[i].fd, .events = POLLOUT};
    if (wl_display_flush(s->display) < 0) {
        if (errno != EAGAIN) {
            wl_display_cancel_read(s->display);
            return SURFACE_UNAVAILABLE;
        }
        fds[0].events |= POLLOUT;
    }
    if (s->next_repeat || s->recv.fd >= 0 || timeout_ms != 0) {
        uint64_t now = surface_linux_now();
        if (s->next_repeat) timeout_ms = transfer_wait(timeout_ms, s->next_repeat, now);
        if (s->recv.fd >= 0) timeout_ms = transfer_wait(timeout_ms, s->recv.deadline, now);
        for (unsigned i = 0; i < SENDS; i++) {
            if (s->sends[i].fd >= 0)
                timeout_ms = transfer_wait(timeout_ms, s->sends[i].deadline, now);
        }
    }
    int result = poll(fds, SENDS + 2, timeout_ms);
    int error = errno;
    if (result > 0 && (fds[0].revents & POLLIN)) {
        if (wl_display_read_events(s->display) < 0) return SURFACE_UNAVAILABLE;
    } else
        wl_display_cancel_read(s->display);
    if ((result < 0 && error != EINTR) || fds[0].revents & (POLLHUP | POLLERR | POLLNVAL))
        return SURFACE_UNAVAILABLE;
    uint64_t now = surface_linux_now();
    if (fds[1].revents)
        receive_data(s);
    else if (s->recv.fd >= 0 && now >= s->recv.deadline)
        receive_finish(s, false);
    for (unsigned i = 0; i < SENDS; i++) {
        Transfer *t = &s->sends[i];
        if (!fds[i + 2].revents) {
            if (t->fd >= 0 && now >= t->deadline) transfer_close(t);
            continue;
        }
        ssize_t n = write_transfer(t->fd, t->data + t->offset, t->size - t->offset);
        if (n > 0) {
            t->offset += (size_t)n;
            t->deadline = now + 5000000000u;
        }
        if (t->offset == t->size || (n < 0 && errno != EAGAIN && errno != EINTR)) transfer_close(t);
    }
    if (wl_display_dispatch_pending(s->display) < 0) return SURFACE_UNAVAILABLE;
    if (s->next_repeat) {
        if (now >= s->next_repeat) {
            emit_key(s, s->repeat_key, 2);
            s->next_repeat = now + 1000000000u / (unsigned)s->repeat_rate;
        }
    }
    return w->closed ? SURFACE_CLOSED : SURFACE_OK;
}

static int wayland_cursor(SurfaceWindow *w, int shape) {
    Wayland *s = w->state;
    s->cursor_shape = shape;
    update_cursor(s);
    return SURFACE_OK;
}

static void wayland_close(SurfaceWindow *w) {
    Wayland *s = w->state;
    release_seat(s);
    if (s->cursor_surface) wl_surface_destroy(s->cursor_surface);
    for (int i = 1; i <= 16; i++) {
        if (s->themes[i]) wl_cursor_theme_destroy(s->themes[i]);
    }
    surface_wl_destroy(s->viewport);
    surface_wl_destroy(s->fractional);
    surface_wl_destroy(s->toplevel);
    surface_wl_destroy(s->xdg);
    if (s->surface) wl_surface_destroy(s->surface);
    surface_wl_destroy(s->wm);
    surface_wl_destroy(s->viewporter);
    surface_wl_destroy(s->scale_manager);
    surface_wl_destroy(s->cursor_manager);
    surface_wl_destroy(s->ime_manager);
    for (unsigned i = 0; i < OUTPUTS; i++) {
        if (s->outputs[i].object) wl_output_destroy(s->outputs[i].object);
    }
    if (s->data_manager) wl_data_device_manager_destroy(s->data_manager);
    if (s->compositor) wl_compositor_destroy(s->compositor);
    if (s->shm) wl_shm_destroy(s->shm);
    if (s->registry) wl_registry_destroy(s->registry);
    if (s->display) wl_display_disconnect(s->display);
    xkb_compose_state_unref(s->compose);
    xkb_state_unref(s->keys);
    xkb_keymap_unref(s->map);
    xkb_context_unref(s->xkb);
    free(s);
}
static const SurfaceWindowOps wayland_ops = {
    wayland_close, wayland_poll, wayland_cursor, wayland_copy, wayland_paste, wayland_ime,
};

static void synced(void *data, struct wl_callback *callback, uint32_t time) {
    (void)time;
    (void)callback;
    *(bool *)data = true;
}
static const struct wl_callback_listener sync_listener = {.done = synced};

static bool await(Wayland *s, const bool *done) {
    uint64_t deadline = surface_linux_now() + 3000000000u;
    while (!*done && surface_linux_now() < deadline) {
        if (wayland_poll(s->window, 100) != SURFACE_OK) return false;
    }
    return *done;
}

bool surface_wayland_window(SurfaceWindow *w, const char *title) {
    Wayland *s = calloc(1, sizeof(*s));
    if (!s) return false;
    s->window = w;
    w->state = s;
    w->ops = &wayland_ops;
    s->recv.fd = -1;
    for (unsigned i = 0; i < SENDS; i++) s->sends[i].fd = -1;
    s->configured_width = w->width;
    s->configured_height = w->height;
    s->axis_source = -1;
    s->display = wl_display_connect(NULL);
    s->xkb = xkb_context_new(XKB_CONTEXT_NO_FLAGS);
    if (!s->display || !s->xkb) return false;
    const char *locale = getenv("LC_ALL");
    if (!locale || !*locale) locale = getenv("LC_CTYPE");
    if (!locale || !*locale) locale = getenv("LANG");
    if (!locale || !*locale) locale = "C.UTF-8";
    struct xkb_compose_table *table =
        xkb_compose_table_new_from_locale(s->xkb, locale, XKB_COMPOSE_COMPILE_NO_FLAGS);
    if (table) {
        s->compose = xkb_compose_state_new(table, XKB_COMPOSE_STATE_NO_FLAGS);
        xkb_compose_table_unref(table);
    }
    s->registry = wl_display_get_registry(s->display);
    if (!s->registry) return false;
    wl_registry_add_listener(s->registry, &registry_listener, s);
    struct wl_callback *callback = wl_display_sync(s->display);
    bool done = false;
    if (!callback) return false;
    wl_callback_add_listener(callback, &sync_listener, &done);
    bool ready = await(s, &done);
    wl_callback_destroy(callback);
    if (!ready || !s->wm || !s->compositor) return false;
    s->surface = wl_compositor_create_surface(s->compositor);
    if (!s->surface) return false;
    wl_surface_add_listener(s->surface, &surface_listener, s);
    s->xdg = SURFACE_WL_NEW(s->wm, 2, xdg_surface, s->surface);
    if (!s->xdg) return false;
    SURFACE_WL_LISTEN(s->xdg, xdg_listener, s);
    s->toplevel = wl_proxy_marshal_flags(s->xdg, 1, &protocol_xdg_toplevel, 1, 0, NULL);
    if (!s->toplevel) return false;
    SURFACE_WL_LISTEN(s->toplevel, toplevel_listener, s);
    SURFACE_WL_CALL(s->toplevel, 2, title);
    if (s->viewporter) s->viewport = SURFACE_WL_NEW(s->viewporter, 1, wp_viewport, s->surface);
    if (s->viewport && s->scale_manager) {
        s->fractional = SURFACE_WL_NEW(s->scale_manager, 1, wp_fractional_scale_v1, s->surface);
        if (s->fractional) SURFACE_WL_LISTEN(s->fractional, scale_listener, s);
    }
    wl_surface_commit(s->surface);
    if (!await(s, &s->configured)) return false;
    w->display = s->display;
    w->wayland_surface = s->surface;
    w->wayland_shm = s->shm;
    return true;
}
