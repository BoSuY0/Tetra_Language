#define _GNU_SOURCE

#include <errno.h>
#include <fcntl.h>
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <time.h>
#include <unistd.h>
#include <wayland-client.h>

struct zwp_virtual_keyboard_manager_v1;
struct zwp_virtual_keyboard_v1;

static const struct wl_interface zwp_virtual_keyboard_v1_interface;

static const struct wl_interface *virtual_keyboard_manager_types[] = {
    &wl_seat_interface,
    &zwp_virtual_keyboard_v1_interface,
};

static const struct wl_message virtual_keyboard_manager_requests[] = {
    {"create_virtual_keyboard", "on", virtual_keyboard_manager_types},
};

static const struct wl_interface zwp_virtual_keyboard_manager_v1_interface = {
    "zwp_virtual_keyboard_manager_v1",
    1,
    1,
    virtual_keyboard_manager_requests,
    0,
    NULL,
};

static const struct wl_message virtual_keyboard_requests[] = {
    {"keymap", "uhu", NULL},
    {"key", "uuu", NULL},
    {"modifiers", "uuuu", NULL},
    {"destroy", "", NULL},
};

static const struct wl_interface zwp_virtual_keyboard_v1_interface = {
    "zwp_virtual_keyboard_v1",
    1,
    4,
    virtual_keyboard_requests,
    0,
    NULL,
};

struct globals {
    struct wl_seat *seat;
    struct zwp_virtual_keyboard_manager_v1 *manager;
};

static void registry_global(
    void *data,
    struct wl_registry *registry,
    uint32_t name,
    const char *interface,
    uint32_t version
) {
    struct globals *globals = data;
    if (strcmp(interface, wl_seat_interface.name) == 0 && globals->seat == NULL) {
        uint32_t bind_version = version < 7 ? version : 7;
        globals->seat = wl_registry_bind(registry, name, &wl_seat_interface, bind_version);
    } else if (
        strcmp(interface, zwp_virtual_keyboard_manager_v1_interface.name) == 0 &&
        globals->manager == NULL
    ) {
        globals->manager = wl_registry_bind(
            registry,
            name,
            &zwp_virtual_keyboard_manager_v1_interface,
            1
        );
    }
}

static void registry_global_remove(void *data, struct wl_registry *registry, uint32_t name) {
    (void)data;
    (void)registry;
    (void)name;
}

static const struct wl_registry_listener registry_listener = {
    .global = registry_global,
    .global_remove = registry_global_remove,
};

static struct zwp_virtual_keyboard_v1 *create_virtual_keyboard(
    struct zwp_virtual_keyboard_manager_v1 *manager,
    struct wl_seat *seat
) {
    return (struct zwp_virtual_keyboard_v1 *)wl_proxy_marshal_flags(
        (struct wl_proxy *)manager,
        0,
        &zwp_virtual_keyboard_v1_interface,
        wl_proxy_get_version((struct wl_proxy *)manager),
        0,
        seat,
        NULL
    );
}

static void virtual_keyboard_keymap(
    struct zwp_virtual_keyboard_v1 *keyboard,
    int32_t fd,
    uint32_t size
) {
    wl_proxy_marshal_flags(
        (struct wl_proxy *)keyboard,
        0,
        NULL,
        wl_proxy_get_version((struct wl_proxy *)keyboard),
        0,
        1u,
        fd,
        size
    );
}

static void virtual_keyboard_key(
    struct zwp_virtual_keyboard_v1 *keyboard,
    uint32_t time,
    uint32_t key,
    uint32_t state
) {
    wl_proxy_marshal_flags(
        (struct wl_proxy *)keyboard,
        1,
        NULL,
        wl_proxy_get_version((struct wl_proxy *)keyboard),
        0,
        time,
        key,
        state
    );
}

static void virtual_keyboard_modifiers(
    struct zwp_virtual_keyboard_v1 *keyboard,
    uint32_t depressed,
    uint32_t latched,
    uint32_t locked,
    uint32_t group
) {
    wl_proxy_marshal_flags(
        (struct wl_proxy *)keyboard,
        2,
        NULL,
        wl_proxy_get_version((struct wl_proxy *)keyboard),
        0,
        depressed,
        latched,
        locked,
        group
    );
}

static void destroy_virtual_keyboard(struct zwp_virtual_keyboard_v1 *keyboard) {
    wl_proxy_marshal_flags(
        (struct wl_proxy *)keyboard,
        3,
        NULL,
        wl_proxy_get_version((struct wl_proxy *)keyboard),
        WL_MARSHAL_FLAG_DESTROY
    );
}

static void destroy_virtual_keyboard_manager(struct zwp_virtual_keyboard_manager_v1 *manager) {
    wl_proxy_destroy((struct wl_proxy *)manager);
}

static int create_keymap_fd(const char *keymap, uint32_t *size_out) {
    char path[] = "/dev/shm/tetra-virtual-keyboard-XXXXXX";
    size_t size = strlen(keymap) + 1;
    int fd = mkstemp(path);
    ssize_t written;
    if (fd < 0) return -1;
    unlink(path);
    written = write(fd, keymap, size);
    if (written != (ssize_t)size || lseek(fd, 0, SEEK_SET) < 0) {
        close(fd);
        return -1;
    }
    *size_out = (uint32_t)size;
    return fd;
}

static uint32_t monotonic_milliseconds(void) {
    struct timespec value;
    if (clock_gettime(CLOCK_MONOTONIC, &value) != 0) return 0;
    return (uint32_t)(value.tv_sec * 1000u + (uint32_t)(value.tv_nsec / 1000000u));
}

static void pause_milliseconds(long milliseconds) {
    struct timespec delay = {
        .tv_sec = milliseconds / 1000,
        .tv_nsec = (milliseconds % 1000) * 1000000,
    };
    while (nanosleep(&delay, &delay) != 0 && errno == EINTR) {
    }
}

static int shortcut_key_and_modifiers(const char *shortcut, uint32_t *key, uint32_t *modifiers) {
    *modifiers = 1u << 2;
    if (strcmp(shortcut, "ctrl+p") == 0) *key = 1;
    else if (strcmp(shortcut, "ctrl+shift+t") == 0) {
        *key = 2;
        *modifiers |= 1u;
    } else if (strcmp(shortcut, "ctrl+a") == 0) *key = 3;
    else if (strcmp(shortcut, "ctrl+c") == 0) *key = 4;
    else if (strcmp(shortcut, "ctrl+v") == 0) *key = 5;
    else if (strcmp(shortcut, "ctrl+1") == 0) *key = 6;
    else if (strcmp(shortcut, "ctrl+2") == 0) *key = 7;
    else if (strcmp(shortcut, "ctrl+3") == 0) *key = 8;
    else if (strcmp(shortcut, "ctrl+pagedown") == 0) *key = 109;
    else return -1;
    return 0;
}

int main(int argc, char **argv) {
    static const char keymap[] =
        "xkb_keymap {\n"
        "xkb_keycodes \"tetra-test\" { minimum = 8; maximum = 117; "
        "<K1> = 9; <K2> = 10; <K3> = 11; <K4> = 12; <K5> = 13; "
        "<K6> = 14; <K7> = 15; <K8> = 16; <PGDN> = 117; };\n"
        "xkb_types \"tetra-test\" { include \"complete\" };\n"
        "xkb_compatibility \"tetra-test\" { include \"complete\" };\n"
        "xkb_symbols \"tetra-test\" { "
        "key <K1> {[ p ]}; key <K2> {[ t ]}; key <K3> {[ a ]}; "
        "key <K4> {[ c ]}; key <K5> {[ v ]}; key <K6> {[ 1 ]}; "
        "key <K7> {[ 2 ]}; key <K8> {[ 3 ]}; key <PGDN> {[ Next ]}; };\n"
        "};\n";
    struct wl_display *display = NULL;
    struct wl_registry *registry = NULL;
    struct zwp_virtual_keyboard_v1 *keyboard = NULL;
    struct globals globals = {0};
    uint32_t keymap_size = 0;
    int keymap_fd = -1;
    int status = 1;
    char shortcuts[128];
    char *next = NULL;
    char *shortcut;

    if (argc != 2) {
        fprintf(stderr, "usage: %s shortcut[,shortcut...]\n", argv[0]);
        return 2;
    }
    if (strlen(argv[1]) >= sizeof(shortcuts)) {
        fprintf(stderr, "shortcut sequence is too long\n");
        return 2;
    }
    strcpy(shortcuts, argv[1]);

    display = wl_display_connect(NULL);
    if (display == NULL) {
        fprintf(stderr, "connect Wayland display failed\n");
        goto cleanup;
    }
    registry = wl_display_get_registry(display);
    if (registry == NULL || wl_registry_add_listener(registry, &registry_listener, &globals) != 0) {
        fprintf(stderr, "bind Wayland registry failed\n");
        goto cleanup;
    }
    if (wl_display_roundtrip(display) < 0 || globals.seat == NULL || globals.manager == NULL) {
        fprintf(stderr, "Wayland seat or virtual-keyboard manager unavailable\n");
        goto cleanup;
    }
    keyboard = create_virtual_keyboard(globals.manager, globals.seat);
    if (keyboard == NULL) {
        fprintf(stderr, "create virtual keyboard failed\n");
        goto cleanup;
    }
    keymap_fd = create_keymap_fd(keymap, &keymap_size);
    if (keymap_fd < 0) {
        fprintf(stderr, "create keymap fd failed\n");
        goto cleanup;
    }
    virtual_keyboard_keymap(keyboard, keymap_fd, keymap_size);
    if (wl_display_roundtrip(display) < 0) {
        fprintf(stderr, "publish keymap failed\n");
        goto cleanup;
    }
    pause_milliseconds(200);
    for (shortcut = strtok_r(shortcuts, ",", &next); shortcut != NULL; shortcut = strtok_r(NULL, ",", &next)) {
        uint32_t key;
        uint32_t modifiers;
        if (shortcut_key_and_modifiers(shortcut, &key, &modifiers) != 0) {
            fprintf(stderr, "unsupported shortcut: %s\n", shortcut);
            goto cleanup;
        }
        virtual_keyboard_modifiers(keyboard, modifiers, 0, 0, 0);
        virtual_keyboard_key(keyboard, monotonic_milliseconds(), key, 1);
        if (wl_display_roundtrip(display) < 0) {
            fprintf(stderr, "press shortcut failed\n");
            goto cleanup;
        }
        pause_milliseconds(100);
        virtual_keyboard_key(keyboard, monotonic_milliseconds(), key, 0);
        virtual_keyboard_modifiers(keyboard, 0, 0, 0, 0);
        if (wl_display_roundtrip(display) < 0) {
            fprintf(stderr, "release shortcut failed\n");
            goto cleanup;
        }
        pause_milliseconds(200);
    }
    status = 0;

cleanup:
    if (keymap_fd >= 0) close(keymap_fd);
    if (keyboard != NULL) destroy_virtual_keyboard(keyboard);
    if (globals.manager != NULL) destroy_virtual_keyboard_manager(globals.manager);
    if (globals.seat != NULL) wl_seat_destroy(globals.seat);
    if (registry != NULL) wl_registry_destroy(registry);
    if (display != NULL) {
        wl_display_flush(display);
        wl_display_disconnect(display);
    }
    return status;
}
