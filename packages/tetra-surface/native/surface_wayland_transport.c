#include "surface_wayland_transport.h"

#include <errno.h>
#include <poll.h>
#include <stdlib.h>
#include <string.h>
#include <unistd.h>
#include <wayland-client-core.h>

enum {
    MAX_PROXIES = 256,
    MAX_EVENTS = 256,
    MAX_PAYLOAD = 4096 - 8,
    MAX_ARGS = 20,
    FLUSH_TIMEOUT_MS = 1000,
};

#define SERVER_ID_START UINT32_C(0xff000000)

typedef struct {
    const struct wl_interface *type;
    uint64_t request_destructors;
    uint64_t event_destructors;
} SurfaceWaylandInterface;

#include "surface_wayland_protocols.inc"

typedef struct {
    struct wl_proxy *proxy;
    const SurfaceWaylandInterface *interface;
    uint32_t id;
} Object;

typedef struct Event {
    struct Event *next;
    uint32_t id;
    uint16_t opcode;
    size_t bytes;
    int fd;
    uint8_t payload[MAX_PAYLOAD];
} Event;

struct SurfaceWayland {
    struct wl_display *display;
    Object objects[MAX_PROXIES];
    Event *first;
    Event *last;
    size_t queued;
    bool failed;
};

static const SurfaceWaylandInterface *interface_by_name(const char *name) {
    for (size_t i = 0; i < sizeof(protocol_interfaces) / sizeof(protocol_interfaces[0]); ++i) {
        if (strcmp(protocol_interfaces[i].type->name, name) == 0) return &protocol_interfaces[i];
    }
    return NULL;
}

static Object *object_by_id(SurfaceWayland *connection, uint32_t id) {
    if (id == 0) return NULL;
    for (size_t i = 0; i < MAX_PROXIES; ++i) {
        if (connection->objects[i].id == id) return &connection->objects[i];
    }
    return NULL;
}

static Object *object_by_proxy(SurfaceWayland *connection, const struct wl_proxy *proxy) {
    if (proxy == NULL) return NULL;
    for (size_t i = 0; i < MAX_PROXIES; ++i) {
        if (connection->objects[i].proxy == proxy) return &connection->objects[i];
    }
    return NULL;
}

static int received_event(const void *context, void *target, uint32_t opcode,
    const struct wl_message *message, union wl_argument *args);

static bool keep_proxy(SurfaceWayland *connection, struct wl_proxy *proxy,
    const SurfaceWaylandInterface *interface, uint32_t id) {
    if (id == 0 || object_by_id(connection, id) != NULL || interface == NULL) return false;
    for (size_t i = 1; i < MAX_PROXIES; ++i) {
        if (connection->objects[i].proxy == NULL) {
            if (wl_proxy_add_dispatcher(proxy, received_event, connection, NULL) != 0) return false;
            connection->objects[i] = (Object){proxy, interface, id};
            return true;
        }
    }
    return false;
}

static void destroy_event(Event *event) {
    if (event->fd >= 0) close(event->fd);
    free(event);
}

SurfaceWayland *surface_wayland_connect(int fd) {
    struct wl_display *display = wl_display_connect_to_fd(fd);
    if (display == NULL) return NULL;
    SurfaceWayland *connection = calloc(1, sizeof(*connection));
    if (connection == NULL) {
        wl_display_disconnect(display);
        return NULL;
    }
    connection->display = display;
    connection->objects[0] = (Object){
        (struct wl_proxy *)display, interface_by_name("wl_display"), 1,
    };
    return connection;
}

void surface_wayland_close(SurfaceWayland *connection) {
    if (connection == NULL) return;
    for (size_t i = 1; i < MAX_PROXIES; ++i) {
        if (connection->objects[i].proxy != NULL) wl_proxy_destroy(connection->objects[i].proxy);
    }
    while (connection->first != NULL) {
        Event *event = connection->first;
        connection->first = event->next;
        destroy_event(event);
    }
    wl_display_disconnect(connection->display);
    free(connection);
}

struct wl_display *surface_wayland_display(const SurfaceWayland *connection) {
    return connection->display;
}

struct wl_surface *surface_wayland_surface(SurfaceWayland *connection, uint32_t object) {
    Object *entry = object_by_id(connection, object);
    if (entry == NULL || entry->interface->type != &protocol_wl_surface) return NULL;
    return (struct wl_surface *)entry->proxy;
}

static const char *message_arguments(const char *signature, uint32_t *since) {
    uint32_t version = 0;
    while (*signature >= '0' && *signature <= '9') {
        version = version * 10 + (uint32_t)(*signature++ - '0');
    }
    *since = version == 0 ? 1 : version;
    return signature;
}

static bool write_bytes(Event *event, const void *data, size_t bytes) {
    if (bytes > MAX_PAYLOAD - event->bytes) return false;
    if (bytes != 0) memcpy(event->payload + event->bytes, data, bytes);
    event->bytes += bytes;
    return true;
}

static bool write_word(Event *event, uint32_t value) {
    return write_bytes(event, &value, sizeof(value));
}

static bool write_block(Event *event, const void *data, size_t bytes) {
    const uint32_t zero = 0;
    if (bytes > MAX_PAYLOAD - sizeof(uint32_t)) return false;
    const size_t padding = (0u - bytes) & 3u;
    return write_word(event, (uint32_t)bytes) && write_bytes(event, data, bytes) &&
        write_bytes(event, &zero, padding);
}

static bool encode_event(SurfaceWayland *connection, Event *event, const struct wl_message *message,
    union wl_argument *args) {
    uint32_t since;
    const char *sig = message_arguments(message->signature, &since);
    int index = 0;
    for (; *sig != '\0'; ++sig) {
        if (*sig == '?') continue;
        const union wl_argument arg = args[index];
        switch (*sig) {
        case 'i': case 'u': case 'f':
            if (!write_word(event, arg.u)) return false;
            break;
        case 's':
            if (!write_block(event, arg.s, arg.s == NULL ? 0 : strlen(arg.s) + 1)) return false;
            break;
        case 'a':
            if (arg.a == NULL || !write_block(event, arg.a->data, arg.a->size)) return false;
            break;
        case 'o': {
            const Object *entry = object_by_proxy(connection, (const struct wl_proxy *)arg.o);
            if (!write_word(event, entry == NULL ? 0 : entry->id)) return false;
            break;
        }
        case 'n': {
            struct wl_proxy *proxy = (struct wl_proxy *)arg.o;
            if (proxy == NULL || message->types[index] == NULL) return false;
            uint32_t id = wl_proxy_get_id(proxy);
            const SurfaceWaylandInterface *interface =
                interface_by_name(message->types[index]->name);
            if (id < SERVER_ID_START || !keep_proxy(connection, proxy, interface, id)) return false;
            if (!write_word(event, id)) return false;
            break;
        }
        case 'h':
            if (event->fd >= 0) return false;
            event->fd = arg.h;
            break;
        default:
            return false;
        }
        ++index;
    }
    return true;
}

static void discard_event_args(const struct wl_message *message, union wl_argument *args,
    SurfaceWayland *connection) {
    uint32_t since;
    const char *sig = message_arguments(message->signature, &since);
    int index = 0;
    for (; *sig != '\0'; ++sig) {
        if (*sig == '?') continue;
        if (*sig == 'h') close(args[index].h);
        if (*sig == 'n' && args[index].o != NULL) {
            struct wl_proxy *proxy = (struct wl_proxy *)args[index].o;
            if (object_by_proxy(connection, proxy) == NULL) wl_proxy_destroy(proxy);
        }
        ++index;
    }
}

static bool is_destructor(uint64_t bits, uint32_t opcode) {
    return opcode < 64 && ((bits >> opcode) & 1u) != 0;
}

static int received_event(const void *context, void *target, uint32_t opcode,
    const struct wl_message *message, union wl_argument *args) {
    SurfaceWayland *connection = (SurfaceWayland *)context;
    Object *object = object_by_proxy(connection, target);
    Event *event = NULL;
    if (object != NULL && !connection->failed && connection->queued < MAX_EVENTS) {
        event = malloc(sizeof(*event));
    }
    if (event != NULL) {
        event->next = NULL;
        event->bytes = 0;
        event->fd = -1;
        event->id = object->id;
        event->opcode = (uint16_t)opcode;
        if (encode_event(connection, event, message, args)) {
            if (connection->last != NULL) connection->last->next = event;
            else connection->first = event;
            connection->last = event;
            ++connection->queued;
            if (is_destructor(object->interface->event_destructors, opcode)) {
                wl_proxy_destroy(object->proxy);
                *object = (Object){0};
            }
            return 0;
        }
        free(event);  // Descriptors are still owned by args here.
    }
    discard_event_args(message, args, connection);
    connection->failed = true;
    return -1;
}

typedef struct {
    const uint8_t *cursor;
    size_t remaining;
} Request;

static bool read_word(Request *request, uint32_t *word) {
    if (request->remaining < sizeof(*word)) return false;
    memcpy(word, request->cursor, sizeof(*word));
    request->cursor += sizeof(*word);
    request->remaining -= sizeof(*word);
    return true;
}

static bool read_block(Request *request, const void **data, uint32_t *size) {
    if (!read_word(request, size) || *size > request->remaining) return false;
    const size_t padded = ((size_t)*size + 3u) & ~(size_t)3u;
    if (padded > request->remaining) return false;
    *data = request->cursor;
    request->cursor += padded;
    request->remaining -= padded;
    return true;
}

static bool flush(SurfaceWayland *connection) {
    while (wl_display_flush(connection->display) < 0) {
        if (errno == EINTR) continue;
        if (errno != EAGAIN) return false;
        struct pollfd fd = {.fd = wl_display_get_fd(connection->display), .events = POLLOUT};
        int ready = poll(&fd, 1, FLUSH_TIMEOUT_MS);
        if (ready < 0 && errno == EINTR) continue;
        if (ready <= 0 || !(fd.revents & POLLOUT)) return false;
    }
    return true;
}

bool surface_wayland_send(SurfaceWayland *connection, uint32_t id, uint16_t opcode,
    const uint8_t *payload, size_t bytes, int fd) {
    if (connection->failed || bytes > MAX_PAYLOAD || (bytes != 0 && payload == NULL)) return false;
    Object *object = object_by_id(connection, id);
    if (object == NULL || opcode >= (unsigned)object->interface->type->method_count) return false;
    const struct wl_message *message = &object->interface->type->methods[opcode];
    uint32_t version = wl_proxy_get_version(object->proxy);
    uint32_t since;
    const char *sig = message_arguments(message->signature, &since);
    if (version != 0 && since > version) return false;
    Request request = {payload, bytes};
    uint32_t new_id = 0;
    const struct wl_interface *new_type = NULL;
    union wl_argument args[MAX_ARGS];
    struct wl_array arrays[MAX_ARGS];
    int n = 0;
    bool nullable = false;
    for (; *sig != '\0'; ++sig) {
        if (*sig == '?') {
            nullable = true;
            continue;
        }
        if (n == MAX_ARGS) return false;
        uint32_t value;
        switch (*sig) {
        case 'i': case 'u': case 'f':
            if (!read_word(&request, &args[n].u)) return false;
            break;
        case 'o': {
            if (!read_word(&request, &value)) return false;
            Object *other = object_by_id(connection, value);
            if (other == NULL && (value != 0 || !nullable)) return false;
            if (other != NULL && message->types[n] != NULL &&
                    other->interface->type != message->types[n]) return false;
            args[n].o = other == NULL ? NULL : (struct wl_object *)other->proxy;
            break;
        }
        case 'n':
            if (new_id != 0 || !read_word(&request, &new_id) || new_id < 2 ||
                    new_id >= SERVER_ID_START || object_by_id(connection, new_id) != NULL) {
                return false;
            }
            new_type = message->types[n];
            if (new_type == NULL) {
                // The only untyped constructor in the host is wl_registry.bind(usun).
                if (object->interface->type != &protocol_wl_registry || n != 3 ||
                        args[1].s == NULL) return false;
                const SurfaceWaylandInterface *bound = interface_by_name(args[1].s);
                version = args[2].u;
                if (bound == NULL || version == 0 || version > (uint32_t)bound->type->version) {
                    return false;
                }
                new_type = bound->type;
            }
            args[n].o = NULL;
            break;
        case 'h':
            if (fd < 0) return false;
            args[n].h = fd;
            fd = -1;
            break;
        case 's': case 'a': {
            const void *data;
            if (!read_block(&request, &data, &value)) return false;
            if (*sig == 's') {
                if (value == 0 && !nullable) return false;
                if (value != 0 && memchr(data, 0, value) != (const uint8_t *)data + value - 1) {
                    return false;
                }
                args[n].s = value == 0 ? NULL : data;
            } else {
                arrays[n] = (struct wl_array){.size = value, .data = (void *)data};
                args[n].a = &arrays[n];
            }
            break;
        }
        default:
            return false;
        }
        ++n;
        nullable = false;
    }
    if (request.remaining != 0 || fd >= 0) return false;
    const bool destroy = is_destructor(object->interface->request_destructors, opcode);
    struct wl_proxy *created = wl_proxy_marshal_array_flags(object->proxy, opcode, new_type,
        version, destroy ? WL_MARSHAL_FLAG_DESTROY : 0, args);
    if (destroy) *object = (Object){0};
    if (new_type != NULL) {
        if (created == NULL || !keep_proxy(connection, created, interface_by_name(new_type->name),
                new_id)) {
            if (created != NULL) wl_proxy_destroy(created);
            connection->failed = true;
            return false;
        }
    }
    if (!flush(connection)) connection->failed = true;
    return !connection->failed;
}

int surface_wayland_pending(SurfaceWayland *connection) {
    if (connection->failed) return -1;
    if (connection->first != NULL) return 1;
    if (wl_display_dispatch_pending(connection->display) < 0 || connection->failed) return -1;
    return connection->first == NULL ? 0 : 1;
}

static int read_events(SurfaceWayland *connection, bool blocking) {
    struct wl_display *display = connection->display;
    for (;;) {
        int ready = surface_wayland_pending(connection);
        if (ready != 0) return ready;
        if (wl_display_prepare_read(display) != 0) continue;
        struct pollfd fd = {.fd = wl_display_get_fd(display), .events = POLLIN};
        ready = poll(&fd, 1, blocking ? -1 : 0);
        if (ready <= 0 || !(fd.revents & POLLIN)) {
            wl_display_cancel_read(display);
            if (ready < 0 && errno == EINTR && blocking) continue;
            if (ready == 0 || (ready < 0 && errno == EINTR)) return 0;
            return -1;
        }
        if (wl_display_read_events(display) < 0) {
            if (errno == EINTR && blocking) continue;
            return errno == EINTR ? 0 : -1;
        }
        if (!blocking) return surface_wayland_pending(connection);
    }
}

int surface_wayland_receive(SurfaceWayland *connection, bool blocking, uint32_t *object,
    uint16_t *opcode, uint8_t *payload, size_t capacity, size_t *bytes, int *fd) {
    const int ready = read_events(connection, blocking);
    if (ready != 1) return ready;
    Event *event = connection->first;
    if (event->bytes > capacity) return -1;
    connection->first = event->next;
    if (connection->first == NULL) connection->last = NULL;
    --connection->queued;
    *object = event->id;
    *opcode = event->opcode;
    *bytes = event->bytes;
    *fd = event->fd;
    if (event->bytes != 0) memcpy(payload, event->payload, event->bytes);
    free(event);
    return 1;
}
