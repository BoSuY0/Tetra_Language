#define _GNU_SOURCE
#include "surface_linux_window.h"

#include <assert.h>
#include <fcntl.h>
#include <pthread.h>
#include <stdatomic.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <sys/mman.h>
#include <sys/socket.h>
#include <unistd.h>
#include <wayland-server-core.h>
#include <xkbcommon/xkbcommon.h>

typedef struct {
    const struct wl_interface *interface;
    uint64_t request_destructors, event_destructors;
} SurfaceWaylandInterface;
#include "surface_wayland_protocols.inc"

static const char utf8[] = "text/plain;charset=utf-8";
static const char uri[] = "text/uri-list";
static const char word[] = "Україна";
static const char letter[] = "ї";
static const char paths[] = "file:///tmp/one%20file.png\r\nfile://remote/tmp/ignore.png\r\n";

typedef struct {
    struct wl_display *display;
    struct wl_client *client;
    struct wl_resource *surface, *xdg, *toplevel, *keyboard, *pointer, *input, *device;
    struct wl_resource *drag;
    struct wl_event_source *reader;
    int control[2], copy_fd;
    uint32_t commits;
    atomic_bool copied;
    bool want_input;
} Fixture;

static int dispatch(const void *, void *, uint32_t, const struct wl_message *, union wl_argument *);

static struct wl_resource *make(Fixture *f, const struct wl_interface *iface, uint32_t version,
                                uint32_t id) {
    struct wl_resource *r = wl_resource_create(f->client, iface, (int)version, id);
    assert(r);
    wl_resource_set_dispatcher(r, dispatch, NULL, f, NULL);
    return r;
}

static void keymap(Fixture *f) {
    struct xkb_context *context = xkb_context_new(XKB_CONTEXT_NO_FLAGS);
    struct xkb_rule_names names = {.layout = "ua"};
    struct xkb_keymap *map =
        xkb_keymap_new_from_names(context, &names, XKB_KEYMAP_COMPILE_NO_FLAGS);
    assert(map);
    char *source = xkb_keymap_get_as_string(map, XKB_KEYMAP_FORMAT_TEXT_V1);
    size_t size = strlen(source) + 1;
    int fd = memfd_create("keyboard-test", MFD_CLOEXEC);
    assert(fd >= 0 && write(fd, source, size) == (ssize_t)size);
    wl_resource_post_event(f->keyboard, 0, 1u, fd, (uint32_t)size);
    wl_resource_post_event(f->keyboard, 5, 0, 0);
    close(fd);
    free(source);
    xkb_keymap_unref(map);
    xkb_context_unref(context);
}

static int check_copy(int fd, uint32_t mask, void *data) {
    (void)mask;
    Fixture *f = data;
    char result[128];
    ssize_t size = read(fd, result, sizeof(result));
    assert(size == (ssize_t)sizeof(word) - 1 && memcmp(result, word, sizeof(word) - 1) == 0);
    wl_event_source_remove(f->reader);
    f->reader = NULL;
    close(fd);
    f->copy_fd = -1;
    atomic_store(&f->copied, true);
    return 0;
}

static void request_copy(Fixture *f, struct wl_resource *source, uint32_t serial) {
    int transfer[2];
    assert(serial == 44 && pipe2(transfer, O_CLOEXEC | O_NONBLOCK) == 0);
    f->copy_fd = transfer[0];
    f->reader = wl_event_loop_add_fd(wl_display_get_event_loop(f->display), transfer[0],
                                     WL_EVENT_READABLE, check_copy, f);
    assert(f->reader);
    wl_resource_post_event(source, 1, utf8, transfer[1]);
    close(transfer[1]);
}

static void ime_commit(Fixture *f) {
    f->commits++;
    if (f->commits == 1) {
        wl_resource_post_event(f->input, 2, letter, 0, (int32_t)sizeof(letter) - 1);
    } else if (f->commits == 2) {
        wl_resource_post_event(f->input, 3, word);
        wl_resource_post_event(f->input, 4, 2u, 0u);
    }
    wl_resource_post_event(f->input, 5, f->commits);
}

static void maybe_input(Fixture *f) {
    if (!f->want_input || !f->keyboard || !f->pointer || !f->input || !f->device) return;
    f->want_input = false;
    struct wl_array pressed = {0};
    wl_resource_post_event(f->keyboard, 1, 41u, f->surface, &pressed);
    wl_resource_post_event(f->keyboard, 3, 43u, 0u, 27u, 1u);
    wl_resource_post_event(f->keyboard, 3, 44u, 0u, 27u, 0u);
    wl_resource_post_event(f->pointer, 0, 45u, f->surface, 256, 256);
    wl_resource_post_event(f->pointer, 4, 0u, 0u, 128);
    wl_resource_post_event(f->pointer, 9, 0u, 30);
    wl_resource_post_event(f->pointer, 5);
    wl_resource_post_event(f->input, 0, f->surface);
}

static int dispatch(const void *implementation, void *object, uint32_t op,
                    const struct wl_message *message, union wl_argument *args) {
    (void)implementation;
    (void)op;
    struct wl_resource *r = object;
    Fixture *f = wl_resource_get_user_data(r);
    const char *iface = wl_resource_get_class(r), *name = message->name;
    uint32_t version = (uint32_t)wl_resource_get_version(r);
    if (!strcmp(name, "destroy") || !strcmp(name, "release")) {
        wl_resource_destroy(r);
    } else if (!strcmp(iface, "wl_compositor") && !strcmp(name, "create_surface")) {
        f->surface = make(f, &protocol_wl_surface, version, args[0].n);
    } else if (!strcmp(iface, "xdg_wm_base") && !strcmp(name, "get_xdg_surface")) {
        f->xdg = make(f, &protocol_xdg_surface, version, args[0].n);
    } else if (!strcmp(iface, "xdg_surface") && !strcmp(name, "get_toplevel")) {
        f->toplevel = make(f, &protocol_xdg_toplevel, version, args[0].n);
    } else if (!strcmp(iface, "wl_surface") && !strcmp(name, "commit")) {
        struct wl_array states = {0};
        wl_resource_post_event(f->toplevel, 0, 160, 96, &states);
        wl_resource_post_event(f->xdg, 0, 11u);
    } else if (!strcmp(iface, "wl_seat")) {
        if (!strcmp(name, "get_keyboard")) {
            f->keyboard = make(f, &protocol_wl_keyboard, version, args[0].n);
            keymap(f);
        } else if (!strcmp(name, "get_pointer")) {
            f->pointer = make(f, &protocol_wl_pointer, version, args[0].n);
        }
    } else if (!strcmp(iface, "zwp_text_input_manager_v3")) {
        f->input = make(f, &protocol_zwp_text_input_v3, 1, args[0].n);
    } else if (!strcmp(iface, "zwp_text_input_v3") && !strcmp(name, "commit")) {
        ime_commit(f);
    } else if (!strcmp(iface, "wl_data_device_manager")) {
        if (!strcmp(name, "get_data_device"))
            f->device = make(f, &protocol_wl_data_device, version, args[0].n);
        else if (!strcmp(name, "create_data_source"))
            make(f, &protocol_wl_data_source, version, args[0].n);
    } else if (!strcmp(iface, "wl_data_device") && !strcmp(name, "set_selection")) {
        request_copy(f, (struct wl_resource *)args[0].o, args[1].u);
    } else if (!strcmp(iface, "wl_data_offer") && !strcmp(name, "receive")) {
        bool drop = strcmp(args[0].s, uri) == 0;
        const char *payload = drop ? paths : word;
        size_t size = strlen(payload);
        assert(write(args[1].h, payload, size) == (ssize_t)size);
        close(args[1].h);
    } else if (r == f->drag && !strcmp(name, "set_actions")) {
        assert(args[0].u == 1 && args[1].u == 1);
        wl_resource_post_event(r, 2, 1u);
        wl_resource_post_event(f->device, 4);
    }
    maybe_input(f);
    return 0;
}

static void bind_global(struct wl_client *client, void *data, uint32_t version, uint32_t id,
                        const struct wl_interface *iface) {
    Fixture *f = data;
    assert(client == f->client);
    struct wl_resource *r = make(f, iface, version, id);
    if (iface == &protocol_wl_seat) wl_resource_post_event(r, 0, 3u);
}

#define BIND(iface)                                                                                \
    static void bind_##iface(struct wl_client *c, void *d, uint32_t v, uint32_t i) {               \
        bind_global(c, d, v, i, &protocol_##iface);                                                \
    }
BIND(wl_compositor)
BIND(xdg_wm_base)
BIND(wl_seat)
BIND(zwp_text_input_manager_v3)
BIND(wl_data_device_manager)

static int control(int fd, uint32_t mask, void *data) {
    (void)mask;
    Fixture *f = data;
    char action;
    assert(read(fd, &action, 1) == 1);
    if (action == 'q') {
        wl_display_terminate(f->display);
        return 0;
    }
    if (action == 'i') {
        f->want_input = true;
        maybe_input(f);
    } else if (action == 's' || action == 'd') {
        struct wl_resource *offer = make(f, &protocol_wl_data_offer, 3, 0);
        wl_resource_post_event(f->device, 0, offer);
        if (action == 'd') {
            f->drag = offer;
            wl_resource_post_event(offer, 0, uri);
            wl_resource_post_event(offer, 1, 1u);
            wl_resource_post_event(f->device, 1, 46u, f->surface, 0, 0, offer);
        } else {
            wl_resource_post_event(offer, 0, utf8);
            wl_resource_post_event(f->device, 5, offer);
        }
    }
    wl_display_flush_clients(f->display);
    return 0;
}

static void *serve(void *data) {
    wl_display_run(((Fixture *)data)->display);
    return NULL;
}

static void issue(Fixture *f, char action) { assert(write(f->control[1], &action, 1) == 1); }

static void expect(SurfaceWindow *w, int kind, const char *text, int a, int b) {
    for (int i = 0; i < 100; i++) {
        assert(w->ops->poll(w, 10) == SURFACE_OK);
        uint8_t bytes[256];
        int32_t event[SURFACE_EVENT_WORDS];
        while (surface_window_next(w, event, bytes, sizeof(bytes)) == SURFACE_OK) {
            assert(event[0] != SURFACE_TRANSFER_FAILED);
            if (event[0] != kind || event[1] != a || event[2] != b) continue;
            assert(event[5] == (int32_t)strlen(text) && !memcmp(bytes, text, strlen(text)));
            return;
        }
    }
    fprintf(stderr, "missing Wayland event %d (%d, %d)\n", kind, a, b);
    abort();
}

int main(void) {
    (void)protocol_interfaces;
    Fixture f = {.display = wl_display_create(), .copy_fd = -1};
    assert(f.display);
    int pair[2];
    assert(socketpair(AF_UNIX, SOCK_STREAM | SOCK_CLOEXEC, 0, pair) == 0);
    f.client = wl_client_create(f.display, pair[1]);
    assert(f.client && pipe2(f.control, O_CLOEXEC) == 0);
    struct wl_event_source *ctl = wl_event_loop_add_fd(
        wl_display_get_event_loop(f.display), f.control[0], WL_EVENT_READABLE, control, &f);
    assert(ctl);
    assert(wl_global_create(f.display, &protocol_wl_compositor, 4, &f, bind_wl_compositor));
    assert(wl_global_create(f.display, &protocol_xdg_wm_base, 1, &f, bind_xdg_wm_base));
    assert(wl_global_create(f.display, &protocol_wl_seat, 8, &f, bind_wl_seat));
    assert(wl_global_create(f.display, &protocol_zwp_text_input_manager_v3, 1, &f,
                            bind_zwp_text_input_manager_v3));
    assert(wl_global_create(f.display, &protocol_wl_data_device_manager, 3, &f,
                            bind_wl_data_device_manager));
    pthread_t thread;
    assert(pthread_create(&thread, NULL, serve, &f) == 0);
    char sock[24];
    snprintf(sock, sizeof(sock), "%d", pair[0]);
    assert(setenv("WAYLAND_SOCKET", sock, 1) == 0);
    SurfaceWindow window = {.backend = SURFACE_WAYLAND, .width = 120, .height = 80, .scale = 120};
    assert(surface_wayland_window(&window, "Wayland protocol test"));
    assert(window.width == 160 && window.height == 96);
    issue(&f, 'i');
    expect(&window, SURFACE_TEXT, letter, 0, 0);
    expect(&window, SURFACE_SCROLL, "", 0, 30);
    int32_t box[] = {4, 8, 1, 14};
    assert(window.ops->ime(&window, true, (const uint8_t *)word, sizeof(word) - 1, 2, 2, box) ==
           SURFACE_OK);
    expect(&window, SURFACE_PREEDIT, letter, 0, sizeof(letter) - 1);
    assert(window.ops->ime(&window, true, (const uint8_t *)word, sizeof(word) - 1, 2, 2, box) ==
           SURFACE_OK);
    expect(&window, SURFACE_PREEDIT, "", -1, -1);
    expect(&window, SURFACE_DELETE, "", 2, 0);
    expect(&window, SURFACE_TEXT, word, 1, 0);
    issue(&f, 's');
    int pasting = SURFACE_UNAVAILABLE;
    for (int i = 0; i < 100 && pasting == SURFACE_UNAVAILABLE; i++) {
        assert(window.ops->poll(&window, 10) == SURFACE_OK);
        pasting = window.ops->paste(&window);
    }
    assert(pasting == SURFACE_OK);
    expect(&window, SURFACE_CLIPBOARD, word, 0, 0);
    assert(window.ops->copy(&window, (const uint8_t *)word, sizeof(word) - 1) == SURFACE_OK);
    for (int i = 0; i < 100 && !atomic_load(&f.copied); i++)
        assert(window.ops->poll(&window, 10) == SURFACE_OK);
    assert(atomic_load(&f.copied));
    issue(&f, 'd');
    expect(&window, SURFACE_DROP, "/tmp/one file.png", 0, 0);
    surface_window_close(&window);
    issue(&f, 'q');
    assert(pthread_join(thread, NULL) == 0);
    wl_event_source_remove(ctl);
    wl_display_destroy_clients(f.display);
    wl_display_destroy(f.display);
    close(f.control[0]);
    close(f.control[1]);
    puts("Wayland high-resolution scroll, Ukrainian keymap, IME, clipboard, and file drop passed");
}
