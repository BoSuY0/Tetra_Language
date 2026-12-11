#include "surface_linux_window.h"

#include <X11/Xatom.h>
#include <X11/Xcursor/Xcursor.h>
#include <X11/XKBlib.h>
#include <X11/Xlib-xcb.h>
#include <X11/Xresource.h>
#include <X11/Xutil.h>
#include <X11/extensions/XInput2.h>
#include <X11/extensions/Xrandr.h>
#include <errno.h>
#include <limits.h>
#include <poll.h>
#include <stdlib.h>
#include <string.h>
#include <xkbcommon/xkbcommon-compose.h>
#include <xkbcommon/xkbcommon-x11.h>

enum { SEL_SENDS = 4, SEL_CHUNK = 32768, SCROLL_AXES = 128 };

typedef struct {
    Window requestor;
    Atom property, target;
    uint8_t *bytes;
    size_t size, offset;
    uint64_t deadline;
} Send;

typedef struct {
    int id, axis, orientation;
    double increment, previous;
    bool seeded;
} ScrollAxis;

typedef struct {
    Display *display;
    xcb_connection_t *xcb;
    Window window, root, drag;
    XIM im;
    XIC ic;
    Cursor cursors[SURFACE_CURSOR_NONE + 1];
    Atom protocols, close, utf8, clipboard, targets, incr, receive, names, uri;
    Atom xdnd_aware, xdnd_enter, xdnd_position, xdnd_status, xdnd_leave, xdnd_drop;
    Atom xdnd_selection, xdnd_types, xdnd_action, xdnd_finished;
    struct xkb_context *xkb;
    struct xkb_keymap *map;
    struct xkb_state *keys;
    struct xkb_compose_state *compose;
    int32_t keyboard_id;
    uint8_t xkb_base;
    bool down[256];
    int randr, xi, scroll_count, drag_version, receive_type, pixel_width, pixel_height, scale;
    bool smooth, drag_accept, receiving, incremental, owns_clipboard, ime_enabled, focused;
    uint64_t receive_deadline;
    uint8_t *copy, *read;
    size_t copy_size, read_size, read_capacity;
    Send sends[SEL_SENDS];
    ScrollAxis scroll[SCROLL_AXES];
} XWindow;

static int pixel_to_logical(XWindow *x, int pixels) {
    int result = (pixels * 120 + x->scale / 2) / x->scale;
    return result > 0 ? result : 1;
}

static int32_t coordinates(XWindow *x, double pixels) {
    double logical = pixels * 30720.0 / x->scale;
    return logical >= INT32_MAX ? INT32_MAX : logical <= INT32_MIN ? INT32_MIN : (int32_t)logical;
}

static int dpi_scale(const char *dpi) {
    double ratio = dpi ? strtod(dpi, NULL) / 96.0 : 1.0;
    return ratio >= 0.5 && ratio <= 8.0 ? (int)(ratio * 120.0 + 0.5) : 120;
}

static void update_dpi(XWindow *x) {
    Atom type;
    int format;
    unsigned long count, remaining;
    unsigned char *data = NULL;
    if (XGetWindowProperty(x->display, x->root, XA_RESOURCE_MANAGER, 0, 65536, False,
                           XA_STRING, &type, &format, &count, &remaining, &data) == Success &&
        !remaining) {
        XrmDatabase db = data && type == XA_STRING && format == 8 && count
                             ? XrmGetStringDatabase((const char *)data) : NULL;
        XrmValue value;
        char *kind;
        x->scale = dpi_scale(db && XrmGetResource(db, "Xft.dpi", "Xft.Dpi", &kind, &value)
                                 ? value.addr : NULL);
        if (db) XrmDestroyDatabase(db);
    }
    if (data) XFree(data);
}

static int x11_refresh(XWindow *x) {
    if (!x->randr) return 0;
    Window child;
    int center_x, center_y, rate = 0;
    if (!XTranslateCoordinates(x->display, x->window, x->root, x->pixel_width / 2,
                               x->pixel_height / 2, &center_x, &center_y, &child))
        return 0;
    XRRScreenResources *res = XRRGetScreenResourcesCurrent(x->display, x->root);
    if (!res) return 0;
    for (int i = 0; i < res->ncrtc && !rate; i++) {
        XRRCrtcInfo *crtc = XRRGetCrtcInfo(x->display, res, res->crtcs[i]);
        if (!crtc) continue;
        if (center_x >= crtc->x && center_y >= crtc->y &&
            (unsigned)(center_x - crtc->x) < crtc->width &&
            (unsigned)(center_y - crtc->y) < crtc->height) {
            for (int j = 0; j < res->nmode; j++) {
                XRRModeInfo *m = &res->modes[j];
                if (m->id != crtc->mode || !m->hTotal || !m->vTotal) continue;
                uint64_t hz =
                    (uint64_t)m->dotClock * 1000u / ((uint64_t)m->hTotal * (uint64_t)m->vTotal);
                if (m->modeFlags & RR_Interlace) hz *= 2;
                if (m->modeFlags & RR_DoubleScan) hz /= 2;
                if (hz <= INT_MAX) rate = (int)hz;
                break;
            }
        }
        XRRFreeCrtcInfo(crtc);
    }
    XRRFreeScreenResources(res);
    return rate;
}

static void x11_resize(SurfaceWindow *w) {
    XWindow *x = w->state;
    int width = pixel_to_logical(x, x->pixel_width);
    int height = pixel_to_logical(x, x->pixel_height);
    int refresh = x11_refresh(x);
    bool same =
        w->width == width && w->height == height && w->scale == x->scale && w->refresh == refresh;
    bool changed = w->pixel_width != x->pixel_width || w->pixel_height != x->pixel_height;
    w->pixel_width = x->pixel_width;
    w->pixel_height = x->pixel_height;
    surface_window_size(w, width, height, x->scale, refresh);
    if (same && changed)
        surface_window_event(w, SURFACE_RESIZE, width, height, x->scale, refresh, NULL, 0);
}

static void refresh_keys(XWindow *x) {
    if (!x->xkb || x->keyboard_id < 0) return;
    struct xkb_keymap *map =
        xkb_x11_keymap_new_from_device(x->xkb, x->xcb, x->keyboard_id, XKB_KEYMAP_COMPILE_NO_FLAGS);
    if (!map) return;
    struct xkb_state *state = xkb_x11_state_new_from_device(map, x->xcb, x->keyboard_id);
    if (!state) {
        xkb_keymap_unref(map);
        return;
    }
    xkb_state_unref(x->keys);
    xkb_keymap_unref(x->map);
    x->keys = state;
    x->map = map;
}

static int key_text(XWindow *x, XKeyEvent *e, KeySym sym, char *text, size_t capacity) {
    if (x->ic && x->ime_enabled) {
        Status status;
        int size = Xutf8LookupString(x->ic, e, text, (int)capacity, &sym, &status);
        return status == XLookupChars || status == XLookupBoth ? size : 0;
    }
    if (x->compose) {
        xkb_compose_state_feed(x->compose, (xkb_keysym_t)sym);
        enum xkb_compose_status status = xkb_compose_state_get_status(x->compose);
        if (status == XKB_COMPOSE_COMPOSING) return 0;
        if (status == XKB_COMPOSE_COMPOSED) {
            int size = xkb_compose_state_get_utf8(x->compose, text, capacity);
            xkb_compose_state_reset(x->compose);
            return size;
        }
        if (status == XKB_COMPOSE_CANCELLED) xkb_compose_state_reset(x->compose);
    }
    if (x->keys) return xkb_state_key_get_utf8(x->keys, e->keycode, text, capacity);
    int size = xkb_keysym_to_utf8((xkb_keysym_t)sym, text, capacity);
    return size > 0 ? size - 1 : 0;
}

static void keyboard(SurfaceWindow *w, XKeyEvent *e) {
    XWindow *x = w->state;
    bool press = e->type == KeyPress;
    if (e->keycode > 255) return;
    int state = press ? (x->down[e->keycode] ? 2 : 1) : 0;
    x->down[e->keycode] = press;
    KeySym sym = NoSymbol;
    if (x->keys) {
        xkb_state_update_mask(x->keys, e->state & 255u, 0, 0, 0, 0, XkbGroupForCoreState(e->state));
        sym = xkb_state_key_get_one_sym(x->keys, e->keycode);
    } else {
        unsigned unused;
        XkbLookupKeySym(x->display, (KeyCode)e->keycode, e->state, &unused, &sym);
    }
    int mods = ((e->state & ShiftMask) != 0) | (((e->state & ControlMask) != 0) << 1) |
               (((e->state & Mod1Mask) != 0) << 2) | (((e->state & Mod4Mask) != 0) << 3);
    surface_window_event(w, SURFACE_KEY, (int)e->keycode - 8, (int)sym, state, mods, NULL, 0);
    if (!press || (mods & 10)) return;
    char text[4096];
    int bytes = key_text(x, e, sym, text, sizeof(text));
    if (bytes > 0 && (size_t)bytes <= sizeof(text) && (uint8_t)text[0] >= 32 && text[0] != 127 &&
        surface_utf8((const uint8_t *)text, (size_t)bytes))
        surface_window_event(w, SURFACE_TEXT, 0, 0, 0, 0, text, (size_t)bytes);
}

static void scan_scroll(XWindow *x) {
    x->scroll_count = 0;
    int count = 0;
    XIDeviceInfo *devices = XIQueryDevice(x->display, XIAllDevices, &count);
    if (!devices) return;
    for (int i = 0; i < count; i++) {
        XIDeviceInfo *d = &devices[i];
        for (int j = 0; j < d->num_classes; j++) {
            if (d->classes[j]->type != XIScrollClass || x->scroll_count == SCROLL_AXES) continue;
            const XIScrollClassInfo *scroll = (const void *)d->classes[j];
            if (scroll->increment == 0.0) continue;
            ScrollAxis a = {.id = d->deviceid,
                            .axis = scroll->number,
                            .orientation = scroll->scroll_type,
                            .increment = scroll->increment};
            for (int k = 0; k < d->num_classes; k++) {
                if (d->classes[k]->type != XIValuatorClass) continue;
                const XIValuatorClassInfo *valuator = (const void *)d->classes[k];
                if (valuator->number == a.axis) {
                    a.previous = valuator->value;
                    a.seeded = true;
                }
            }
            x->scroll[x->scroll_count++] = a;
        }
    }
    XIFreeDeviceInfo(devices);
}

static void x11_button(SurfaceWindow *w, int button, bool press, int x, int y, bool emulated) {
    if (button >= 4 && button <= 7) {
        if (press && !emulated)
            surface_window_event(w, SURFACE_SCROLL,
                                 button == 6   ? -120
                                 : button == 7 ? 120
                                               : 0,
                                 button == 4   ? -120
                                 : button == 5 ? 120
                                               : 0,
                                 SURFACE_SCROLL_WHEEL, -1, NULL, 0);
    } else {
        unsigned code = button <= 1   ? 272u
                        : button == 2 ? 274u
                        : button == 3 ? 273u
                        : button > 7  ? (unsigned)button + 267u
                                      : 0u;
        surface_window_event(w, SURFACE_BUTTON, (int)code, press, x, y, NULL, 0);
    }
}

static void xi_event(SurfaceWindow *w, XGenericEventCookie *cookie) {
    XWindow *x = w->state;
    if (cookie->extension != x->xi || !XGetEventData(x->display, cookie)) return;
    if (cookie->evtype == XI_DeviceChanged || cookie->evtype == XI_HierarchyChanged) {
        scan_scroll(x);
    } else if (cookie->evtype == XI_Motion || cookie->evtype == XI_ButtonPress ||
               cookie->evtype == XI_ButtonRelease) {
        XIDeviceEvent *e = cookie->data;
        int px = coordinates(x, e->event_x), py = coordinates(x, e->event_y);
        if (cookie->evtype == XI_Motion) {
            surface_window_event(w, SURFACE_POINTER, px, py, 1, 0, NULL, 0);
            const double *value = e->valuators.values;
            for (int axis = 0; axis < e->valuators.mask_len * 8; axis++) {
                if (!XIMaskIsSet(e->valuators.mask, axis)) continue;
                double current = *value++;
                for (int i = 0; i < x->scroll_count; i++) {
                    ScrollAxis *a = &x->scroll[i];
                    if (a->id != e->sourceid || a->axis != axis) continue;
                    double step = a->seeded ? (current - a->previous) * 120.0 / a->increment : 0.0;
                    int units = step >= INT_MAX ? INT_MAX : step <= INT_MIN ? INT_MIN : (int)step;
                    a->seeded = true;
                    // Retain sub-unit deltas until they add up to one input unit.
                    if (units || step == 0.0) a->previous = current;
                    if (!units) continue;
                    bool vertical = a->orientation == XIScrollTypeVertical;
                    surface_window_event(w, SURFACE_SCROLL, vertical ? 0 : units,
                                         vertical ? units : 0, SURFACE_SCROLL_WHEEL, -1, NULL, 0);
                }
            }
        } else {
            bool emulated = false;
            if (e->flags & XIPointerEmulated)
                for (int i = 0; i < x->scroll_count; i++) {
                    if (x->scroll[i].id == e->sourceid &&
                        (x->scroll[i].orientation == XIScrollTypeVertical) == (e->detail <= 5)) {
                        emulated = true;
                        break;
                    }
                }
            x11_button(w, e->detail, cookie->evtype == XI_ButtonPress, px, py, emulated);
        }
    }
    XFreeEventData(x->display, cookie);
}

static bool change_property(XWindow *x, Window w, Atom property, Atom type, uint8_t format,
                            uint32_t length, const void *data) {
    XFlush(x->display);
    xcb_void_cookie_t cookie =
        xcb_change_property_checked(x->xcb, XCB_PROP_MODE_REPLACE, (uint32_t)w, (uint32_t)property,
                                    (uint32_t)type, format, length, data);
    xcb_generic_error_t *error = xcb_request_check(x->xcb, cookie);
    bool success = error == NULL;
    free(error);
    return success;
}

static void send_event(XWindow *x, Window w, const void *event) {
    XFlush(x->display);
    xcb_void_cookie_t cookie = xcb_send_event_checked(x->xcb, false, (uint32_t)w, 0, event);
    free(xcb_request_check(x->xcb, cookie));
}

static void client_message(XWindow *x, Window w, Atom type, uint32_t a, uint32_t b, uint32_t c,
                           uint32_t d) {
    xcb_client_message_event_t e = {
        .response_type = XCB_CLIENT_MESSAGE,
        .window = (uint32_t)w,
        .type = (uint32_t)type,
        .format = 32,
        .data.data32 = {(uint32_t)x->window, a, b, c, d},
    };
    if (w) send_event(x, w, &e);
}

static void finish_send(XWindow *x, Send *s) {
    Window requestor = s->requestor;
    free(s->bytes);
    *s = (Send){0};
    if (!requestor || requestor == x->window || !x->display) return;
    for (int i = 0; i < SEL_SENDS; i++)
        if (x->sends[i].requestor == requestor) return;
    const uint32_t mask = XCB_EVENT_MASK_NO_EVENT;
    xcb_void_cookie_t cookie =
        xcb_change_window_attributes_checked(x->xcb, (uint32_t)requestor, XCB_CW_EVENT_MASK, &mask);
    free(xcb_request_check(x->xcb, cookie));
}

static bool serve_selection(XWindow *x, XSelectionRequestEvent *req, Atom property) {
    if (req->selection != x->clipboard || !x->owns_clipboard) return false;
    if (req->target == x->targets) {
        uint32_t formats[] = {(uint32_t)x->targets, (uint32_t)x->utf8, (uint32_t)x->names};
        return change_property(x, req->requestor, property, XA_ATOM, 32, 3, formats);
    }
    if (req->target != x->utf8 && req->target != x->names) return false;
    if (x->copy_size <= SEL_CHUNK)
        return change_property(x, req->requestor, property, req->target, 8, (uint32_t)x->copy_size,
                               x->copy);
    for (int i = 0; i < SEL_SENDS; i++) {
        Send *s = &x->sends[i];
        if (s->requestor) continue;
        uint8_t *snapshot = malloc(x->copy_size);
        if (!snapshot) return false;
        memcpy(snapshot, x->copy, x->copy_size);
        const uint32_t mask = XCB_EVENT_MASK_PROPERTY_CHANGE;
        xcb_void_cookie_t cookie = xcb_change_window_attributes_checked(
            x->xcb, (uint32_t)req->requestor, XCB_CW_EVENT_MASK, &mask);
        xcb_generic_error_t *error = xcb_request_check(x->xcb, cookie);
        uint32_t length = (uint32_t)x->copy_size;
        bool ok = !error && change_property(x, req->requestor, property, x->incr, 32, 1, &length);
        free(error);
        if (!ok) {
            free(snapshot);
            return false;
        }
        *s = (Send){req->requestor,
                    property,
                    req->target,
                    snapshot,
                    x->copy_size,
                    0,
                    surface_linux_now() + 5000000000u};
        return true;
    }
    return false;
}

static void selection_request(XWindow *x, XSelectionRequestEvent *req) {
    Atom property = req->property != None ? req->property : req->target;
    bool ok = serve_selection(x, req, property);
    xcb_selection_notify_event_t e = {
        .response_type = XCB_SELECTION_NOTIFY,
        .time = (uint32_t)req->time,
        .requestor = (uint32_t)req->requestor,
        .selection = (uint32_t)req->selection,
        .target = (uint32_t)req->target,
        .property = ok ? (uint32_t)property : XCB_ATOM_NONE,
    };
    // SendEvent copies a complete 32-byte protocol event.
    uint8_t wire[32] = {0};
    memcpy(wire, &e, sizeof(e));
    send_event(x, req->requestor, wire);
}

static void selection_write(XWindow *x, XPropertyEvent *e) {
    if (e->state != PropertyDelete) return;
    for (int i = 0; i < SEL_SENDS; i++) {
        Send *s = &x->sends[i];
        if (!s->requestor || s->requestor != e->window || s->property != e->atom) continue;
        size_t n = s->size - s->offset;
        if (n > SEL_CHUNK) n = SEL_CHUNK;
        if (!change_property(x, s->requestor, s->property, s->target, 8, (uint32_t)n,
                             s->bytes + s->offset) ||
            !n)
            finish_send(x, s);
        else {
            s->offset += n;
            s->deadline = surface_linux_now() + 5000000000u;
        }
        break;
    }
}

static void finish_receive(SurfaceWindow *w, bool valid) {
    XWindow *x = w->state;
    if (valid && x->receive_type == SURFACE_DROP) {
        surface_window_drop_uris(w, x->read, x->read_size);
    } else if (valid && surface_utf8(x->read, x->read_size)) {
        surface_window_event(w, SURFACE_CLIPBOARD, 0, 0, 0, 0, x->read, x->read_size);
    } else {
        valid = false;
        surface_window_event(w, SURFACE_TRANSFER_FAILED, x->receive_type, 0, 0, 0, NULL, 0);
    }
    if (x->receive_type == SURFACE_DROP) {
        client_message(x, x->drag, x->xdnd_finished, valid && x->drag_version >= 5,
                       valid && x->drag_version >= 5 ? (uint32_t)x->xdnd_action : 0, 0, 0);
        x->drag = None;
    }
    x->receiving = x->incremental = false;
    x->read_size = 0;
}

static void selection_read(SurfaceWindow *w, bool first) {
    XWindow *x = w->state;
    XFlush(x->display);
    xcb_get_property_cookie_t cookie =
        xcb_get_property(x->xcb, 1, (uint32_t)x->window, (uint32_t)x->receive,
                         XCB_GET_PROPERTY_TYPE_ANY, 0, SURFACE_TEXT_LIMIT / 4);
    xcb_get_property_reply_t *reply = xcb_get_property_reply(x->xcb, cookie, NULL);
    if (!reply || reply->bytes_after) goto fail;
    if (first && reply->type == x->incr && reply->format == 32) {
        x->incremental = true;
        free(reply);
        return;
    }
    Atom desired = x->receive_type == SURFACE_DROP ? x->uri : x->utf8;
    if (reply->format != 8 || reply->type != desired) goto fail;
    size_t bytes = (size_t)xcb_get_property_value_length(reply);
    if (bytes > SURFACE_TEXT_LIMIT - x->read_size) goto fail;
    size_t need = x->read_size + bytes;
    if (need > x->read_capacity) {
        size_t cap = x->read_capacity ? x->read_capacity * 2u : SEL_CHUNK;
        if (cap < need) cap = need;
        if (cap > SURFACE_TEXT_LIMIT) cap = SURFACE_TEXT_LIMIT;
        uint8_t *data = realloc(x->read, cap);
        if (!data) goto fail;
        x->read = data;
        x->read_capacity = cap;
    }
    if (bytes) memcpy(x->read + x->read_size, xcb_get_property_value(reply), bytes);
    x->read_size = need;
    x->receive_deadline = surface_linux_now() + 5000000000u;
    free(reply);
    if (!x->incremental || !bytes) finish_receive(w, true);
    return;
fail:
    free(reply);
    XDeleteProperty(x->display, x->window, x->receive);
    finish_receive(w, false);
}

static void request_selection(XWindow *x, Atom selection, Atom target, int type, Time time) {
    x->receiving = true;
    x->incremental = false;
    x->read_size = 0;
    x->receive_type = type;
    x->receive_deadline = surface_linux_now() + 5000000000u;
    XDeleteProperty(x->display, x->window, x->receive);
    XConvertSelection(x->display, selection, target, x->receive, x->window, time);
    XFlush(x->display);
}

static void drag_message(SurfaceWindow *w, XClientMessageEvent *e) {
    XWindow *x = w->state;
    if (e->format != 32) return;
    Window source = (Window)e->data.l[0];
    if (e->message_type == x->xdnd_enter && !x->receiving) {
        x->drag = source;
        x->drag_version = (int)((unsigned long)e->data.l[1] >> 24) & 255;
        x->drag_accept = false;
        if (x->drag_version < 3 || !source) return;
        if (e->data.l[1] & 1) {
            XFlush(x->display);
            xcb_get_property_cookie_t cookie = xcb_get_property(
                x->xcb, 0, (uint32_t)source, (uint32_t)x->xdnd_types, XA_ATOM, 0, 2048);
            xcb_get_property_reply_t *reply = xcb_get_property_reply(x->xcb, cookie, NULL);
            if (reply && reply->type == XA_ATOM && reply->format == 32) {
                const uint32_t *types = xcb_get_property_value(reply);
                for (unsigned i = 0; i < reply->value_len; i++) {
                    if (types[i] == x->uri) x->drag_accept = true;
                }
            }
            free(reply);
        } else {
            for (int i = 2; i <= 4; i++)
                if ((Atom)e->data.l[i] == x->uri) x->drag_accept = true;
        }
    } else if (source && source == x->drag && e->message_type == x->xdnd_position) {
        bool accept = x->drag_accept && (Atom)e->data.l[4] == x->xdnd_action;
        client_message(x, x->drag, x->xdnd_status, accept ? 3 : 2, 0, 0,
                       accept ? (uint32_t)x->xdnd_action : 0);
    } else if (source && source == x->drag && e->message_type == x->xdnd_leave && !x->receiving) {
        x->drag = None;
    } else if (source && source == x->drag && e->message_type == x->xdnd_drop) {
        if (x->drag_accept && !x->receiving)
            request_selection(x, x->xdnd_selection, x->uri, SURFACE_DROP, (Time)e->data.l[2]);
        else
            client_message(x, source, x->xdnd_finished, 0, 0, 0, 0);
    }
}

static void handle_event(SurfaceWindow *w, XEvent *event) {
    XWindow *x = w->state;
    if (x->ic && x->ime_enabled && XFilterEvent(event, None)) return;
    switch (event->type) {
    case ClientMessage:
        if (event->xclient.message_type == x->protocols && event->xclient.format == 32 &&
            (Atom)event->xclient.data.l[0] == x->close) {
            w->closed = true;
            surface_window_event(w, SURFACE_CLOSE, 0, 0, 0, 0, NULL, 0);
        } else
            drag_message(w, &event->xclient);
        break;
    case ConfigureNotify:
        x->pixel_width = event->xconfigure.width;
        x->pixel_height = event->xconfigure.height;
        x11_resize(w);
        break;
    case DestroyNotify:
        if (event->xdestroywindow.window == x->window) {
            x->window = None;
            w->x11_window = 0;
            w->closed = true;
            surface_window_event(w, SURFACE_CLOSE, 0, 0, 0, 0, NULL, 0);
        }
        break;
    case FocusIn:
    case FocusOut:
        x->focused = event->type == FocusIn;
        if (x->ic) {
            if (x->focused && x->ime_enabled)
                XSetICFocus(x->ic);
            else
                XUnsetICFocus(x->ic);
        }
        if (!x->focused) {
            memset(x->down, 0, sizeof(x->down));
            if (x->compose) xkb_compose_state_reset(x->compose);
        }
        surface_window_event(w, SURFACE_FOCUS, x->focused, 0, 0, 0, NULL, 0);
        break;
    case EnterNotify:
    case LeaveNotify:
        surface_window_event(w, SURFACE_POINTER, coordinates(x, event->xcrossing.x),
                             coordinates(x, event->xcrossing.y), event->type == EnterNotify, 0,
                             NULL, 0);
        break;
    case MotionNotify:
        if (!x->smooth)
            surface_window_event(w, SURFACE_POINTER, coordinates(x, event->xmotion.x),
                                 coordinates(x, event->xmotion.y), 1, 0, NULL, 0);
        break;
    case ButtonPress:
    case ButtonRelease:
        if (!x->smooth)
            x11_button(w, (int)event->xbutton.button, event->type == ButtonPress,
                       coordinates(x, event->xbutton.x), coordinates(x, event->xbutton.y), false);
        break;
    case KeyPress:
    case KeyRelease:
        keyboard(w, &event->xkey);
        break;
    case MappingNotify:
        XRefreshKeyboardMapping(&event->xmapping);
        refresh_keys(x);
        break;
    case SelectionClear:
        if (event->xselectionclear.selection == x->clipboard) x->owns_clipboard = false;
        break;
    case SelectionRequest:
        selection_request(x, &event->xselectionrequest);
        break;
    case SelectionNotify:
        if (x->receiving && !x->incremental &&
            event->xselection.selection ==
                (x->receive_type == SURFACE_DROP ? x->xdnd_selection : x->clipboard)) {
            if (event->xselection.property == x->receive)
                selection_read(w, true);
            else if (event->xselection.property == None)
                finish_receive(w, false);
        }
        break;
    case PropertyNotify:
        if (event->xproperty.window == x->root && event->xproperty.atom == XA_RESOURCE_MANAGER) {
            update_dpi(x);
            x11_resize(w);
        } else if (x->incremental && event->xproperty.window == x->window &&
            event->xproperty.atom == x->receive && event->xproperty.state == PropertyNewValue)
            selection_read(w, false);
        else
            selection_write(x, &event->xproperty);
        break;
    case GenericEvent:
        if (x->smooth) xi_event(w, &event->xcookie);
        break;
    default:
        if (x->randr && (event->type == x->randr + RRScreenChangeNotify ||
                         event->type == x->randr + RRNotify)) {
            XRRUpdateConfiguration(event);
            x11_resize(w);
        } else if (x->xkb_base && event->type == x->xkb_base) {
            XkbEvent *key = (XkbEvent *)event;
            if (key->any.xkb_type == XkbMapNotify)
                refresh_keys(x);
            else if (key->any.xkb_type == XkbNewKeyboardNotify) {
                x->keyboard_id = xkb_x11_get_core_keyboard_device_id(x->xcb);
                refresh_keys(x);
            }
        }
    }
}

static int limit_wait(int timeout, uint64_t deadline, uint64_t now) {
    if (now >= deadline) return 0;
    uint64_t ms = (deadline - now + 999999u) / 1000000u;
    return ms < INT_MAX && (timeout < 0 || (int)ms < timeout) ? (int)ms : timeout;
}

static int x11_poll(SurfaceWindow *w, int timeout_ms) {
    XWindow *x = w->state;
    if (!XPending(x->display) && timeout_ms != 0) {
        uint64_t now = surface_linux_now();
        if (x->receiving) timeout_ms = limit_wait(timeout_ms, x->receive_deadline, now);
        for (int i = 0; i < SEL_SENDS; i++) {
            if (x->sends[i].requestor)
                timeout_ms = limit_wait(timeout_ms, x->sends[i].deadline, now);
        }
        struct pollfd f = {.fd = ConnectionNumber(x->display), .events = POLLIN};
        if ((poll(&f, 1, timeout_ms) < 0 && errno != EINTR) ||
            f.revents & (POLLERR | POLLHUP | POLLNVAL))
            return SURFACE_UNAVAILABLE;
    }
    for (int i = 0; i < 512 && XPending(x->display); i++) {
        XEvent event;
        XNextEvent(x->display, &event);
        handle_event(w, &event);
    }
    uint64_t now = surface_linux_now();
    if (x->receiving && now >= x->receive_deadline) finish_receive(w, false);
    for (int i = 0; i < SEL_SENDS; i++) {
        if (x->sends[i].requestor && now >= x->sends[i].deadline) finish_send(x, &x->sends[i]);
    }
    return w->closed ? SURFACE_CLOSED : SURFACE_OK;
}

static int x11_cursor(SurfaceWindow *w, int shape) {
    XWindow *x = w->state;
    if (!x->cursors[shape]) {
        static const char names[][24] = {"left_ptr",          "xterm", "hand2",
                                         "crosshair",         "fleur", "sb_h_double_arrow",
                                         "sb_v_double_arrow", "watch"};
        if (shape != SURFACE_CURSOR_NONE)
            x->cursors[shape] = XcursorLibraryLoadCursor(x->display, names[shape]);
        else {
            Pixmap empty = XCreateBitmapFromData(x->display, x->window, "\0", 1, 1);
            if (empty) {
                XColor color = {0};
                x->cursors[shape] =
                    XCreatePixmapCursor(x->display, empty, empty, &color, &color, 0, 0);
                XFreePixmap(x->display, empty);
            }
        }
    }
    if (!x->cursors[shape]) return SURFACE_UNAVAILABLE;
    XDefineCursor(x->display, x->window, x->cursors[shape]);
    XFlush(x->display);
    return SURFACE_OK;
}

static int x11_copy(SurfaceWindow *w, const uint8_t *text, size_t bytes) {
    XWindow *x = w->state;
    uint8_t *copy = bytes ? malloc(bytes) : NULL;
    if (bytes && !copy) return SURFACE_LIMIT;
    if (bytes) memcpy(copy, text, bytes);
    XSetSelectionOwner(x->display, x->clipboard, x->window, CurrentTime);
    x->owns_clipboard = XGetSelectionOwner(x->display, x->clipboard) == x->window;
    if (!x->owns_clipboard) {
        free(copy);
        return SURFACE_UNAVAILABLE;
    }
    free(x->copy);
    x->copy = copy;
    x->copy_size = bytes;
    return SURFACE_OK;
}

static int x11_paste(SurfaceWindow *w) {
    XWindow *x = w->state;
    if (x->receiving) return SURFACE_RETRY;
    if (x->owns_clipboard && XGetSelectionOwner(x->display, x->clipboard) == x->window)
        return surface_window_event(w, SURFACE_CLIPBOARD, 0, 0, 0, 0, x->copy, x->copy_size)
                   ? SURFACE_OK
                   : SURFACE_LIMIT;
    request_selection(x, x->clipboard, x->utf8, SURFACE_CLIPBOARD, CurrentTime);
    return SURFACE_OK;
}

static int x11_ime(SurfaceWindow *w, bool enable, const uint8_t *text, size_t size, int cursor,
                   int anchor, const int32_t *rect) {
    (void)text;
    (void)size;
    (void)cursor;
    (void)anchor;
    (void)rect;
    XWindow *x = w->state;
    if (!x->ic) return SURFACE_UNAVAILABLE;
    x->ime_enabled = enable;
    if (enable && x->focused)
        XSetICFocus(x->ic);
    else
        XUnsetICFocus(x->ic);
    return SURFACE_OK;
}

static void x11_close(SurfaceWindow *w) {
    XWindow *x = w->state;
    if (x->ic) XDestroyIC(x->ic);
    if (x->im) XCloseIM(x->im);
    xkb_compose_state_unref(x->compose);
    xkb_state_unref(x->keys);
    xkb_keymap_unref(x->map);
    xkb_context_unref(x->xkb);
    if (x->display) {
        for (int i = 0; i <= SURFACE_CURSOR_NONE; i++) {
            if (x->cursors[i]) XFreeCursor(x->display, x->cursors[i]);
        }
        if (x->window) XDestroyWindow(x->display, x->window);
        XCloseDisplay(x->display);
    }
    for (int i = 0; i < SEL_SENDS; i++) free(x->sends[i].bytes);
    free(x->copy);
    free(x->read);
    free(x);
}

static const SurfaceWindowOps x11_ops = {
    x11_close, x11_poll, x11_cursor, x11_copy, x11_paste, x11_ime,
};

static void x11_input(XWindow *x) {
    x->xkb = xkb_context_new(XKB_CONTEXT_NO_FLAGS);
    if (x->xkb && xkb_x11_setup_xkb_extension(x->xcb, 1, 0, XKB_X11_SETUP_XKB_EXTENSION_NO_FLAGS,
                                              NULL, NULL, &x->xkb_base, NULL)) {
        x->keyboard_id = xkb_x11_get_core_keyboard_device_id(x->xcb);
        unsigned mask = XkbNewKeyboardNotifyMask | XkbMapNotifyMask;
        XkbSelectEvents(x->display, XkbUseCoreKbd, mask, mask);
        Bool supported;
        XkbSetDetectableAutoRepeat(x->display, True, &supported);
        refresh_keys(x);
    }
    if (x->xkb) {
        const char *locale = getenv("LC_ALL");
        if (!locale || !*locale) locale = getenv("LC_CTYPE");
        if (!locale || !*locale) locale = getenv("LANG");
        if (!locale || !*locale) locale = "C.UTF-8";
        struct xkb_compose_table *table =
            xkb_compose_table_new_from_locale(x->xkb, locale, XKB_COMPOSE_COMPILE_NO_FLAGS);
        if (table) {
            x->compose = xkb_compose_state_new(table, XKB_COMPOSE_STATE_NO_FLAGS);
            xkb_compose_table_unref(table);
        }
    }
    x->im = XOpenIM(x->display, NULL, NULL, NULL);
    if (x->im)
        x->ic = XCreateIC(x->im, XNInputStyle, XIMPreeditNothing | XIMStatusNothing, XNClientWindow,
                          x->window, XNFocusWindow, x->window, (char *)NULL);
    int event, error, major = 2, minor = 1;
    if (XQueryExtension(x->display, "XInputExtension", &x->xi, &event, &error) &&
        XIQueryVersion(x->display, &major, &minor) == Success &&
        (major > 2 || (major == 2 && minor >= 1))) {
        unsigned char bits[XIMaskLen(XI_LASTEVENT)] = {0};
        XISetMask(bits, XI_Motion);
        XISetMask(bits, XI_ButtonPress);
        XISetMask(bits, XI_ButtonRelease);
        XIEventMask mask = {.deviceid = XIAllMasterDevices, .mask_len = sizeof(bits), .mask = bits};
        x->smooth = XISelectEvents(x->display, x->window, &mask, 1) == Success;
        memset(bits, 0, sizeof(bits));
        XISetMask(bits, XI_HierarchyChanged);
        XISetMask(bits, XI_DeviceChanged);
        mask.deviceid = XIAllDevices;
        XISelectEvents(x->display, x->root, &mask, 1);
        scan_scroll(x);
    }
}

bool surface_x11_window(SurfaceWindow *w, const char *title) {
    XWindow *x = calloc(1, sizeof(*x));
    if (!x) return false;
    w->state = x;
    w->ops = &x11_ops;
    x->display = XOpenDisplay(NULL);
    if (!x->display) return false;
    x->xcb = XGetXCBConnection(x->display);
    if (!x->xcb) return false;
    x->root = DefaultRootWindow(x->display);
    x->scale = dpi_scale(XGetDefault(x->display, "Xft", "dpi"));
    x->pixel_width = (w->width * x->scale + 60) / 120;
    x->pixel_height = (w->height * x->scale + 60) / 120;
    if (x->pixel_width > 65535 || x->pixel_height > 65535) return false;
    x->window = XCreateSimpleWindow(x->display, x->root, 0, 0, (unsigned)x->pixel_width,
                                    (unsigned)x->pixel_height, 0, 0, 0);
    if (!x->window) return false;
    char *names[] = {"WM_PROTOCOLS",
                     "WM_DELETE_WINDOW",
                     "UTF8_STRING",
                     "CLIPBOARD",
                     "TARGETS",
                     "INCR",
                     "TETRA_SURFACE_TRANSFER",
                     "text/plain;charset=utf-8",
                     "text/uri-list",
                     "XdndAware",
                     "XdndEnter",
                     "XdndPosition",
                     "XdndStatus",
                     "XdndLeave",
                     "XdndDrop",
                     "XdndSelection",
                     "XdndTypeList",
                     "XdndActionCopy",
                     "XdndFinished",
                     "_NET_WM_NAME"};
    Atom atoms[sizeof(names) / sizeof(*names)];
    if (!XInternAtoms(x->display, names, sizeof(names) / sizeof(*names), False, atoms))
        return false;
    x->protocols = atoms[0];
    x->close = atoms[1];
    x->utf8 = atoms[2];
    x->clipboard = atoms[3];
    x->targets = atoms[4];
    x->incr = atoms[5];
    x->receive = atoms[6];
    x->names = atoms[7];
    x->uri = atoms[8];
    x->xdnd_aware = atoms[9];
    x->xdnd_enter = atoms[10];
    x->xdnd_position = atoms[11];
    x->xdnd_status = atoms[12];
    x->xdnd_leave = atoms[13];
    x->xdnd_drop = atoms[14];
    x->xdnd_selection = atoms[15];
    x->xdnd_types = atoms[16];
    x->xdnd_action = atoms[17];
    x->xdnd_finished = atoms[18];
    XStoreName(x->display, x->window, title);
    XChangeProperty(x->display, x->window, atoms[19], x->utf8, 8, PropModeReplace,
                    (const unsigned char *)title, (int)strlen(title));
    unsigned long version = 5;
    XChangeProperty(x->display, x->window, x->xdnd_aware, XA_ATOM, 32, PropModeReplace,
                    (const unsigned char *)&version, 1);
    XSetWMProtocols(x->display, x->window, &x->close, 1);
    x11_input(x);
    long im_mask = 0;
    if (x->ic) XGetICValues(x->ic, XNFilterEvents, &im_mask, (char *)NULL);
    long events = StructureNotifyMask | FocusChangeMask | PropertyChangeMask | EnterWindowMask |
                  LeaveWindowMask | KeyPressMask | KeyReleaseMask;
    if (!x->smooth) events |= ButtonPressMask | ButtonReleaseMask | PointerMotionMask;
    XSelectInput(x->display, x->window, events | im_mask);
    XSelectInput(x->display, x->root, PropertyChangeMask);
    int rr_error;
    if (XRRQueryExtension(x->display, &x->randr, &rr_error))
        XRRSelectInput(x->display, x->root, RRScreenChangeNotifyMask | RRCrtcChangeNotifyMask);
    else
        x->randr = 0;
    XMapWindow(x->display, x->window);
    XFlush(x->display);
    x11_resize(w);
    w->display = x->display;
    w->x11_window = x->window;
    return true;
}
