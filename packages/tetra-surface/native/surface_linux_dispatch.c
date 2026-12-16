#define _GNU_SOURCE
#include "surface_linux_device.h"

#include <stdatomic.h>
#include <string.h>
#include <unistd.h>

enum {
    OPEN = 1,
    CLOSE,
    INFO,
    POLL,
    EVENT,
    CURSOR,
    COPY,
    PASTE,
    IME,
    GRAPH = 16,
    SHADER,
    PASS,
    UNIFORM,
    LINEAR,
    VERTEX_LAYOUT,
    SEAL,
    BEGIN,
    UPLOAD,
    DATA,
    VERTICES,
    SUBMIT,
    CANCEL,
    READ,
    SUBMISSIONS,
    ATLAS = 32,
    FONT,
    SHAPE,
    FLUSH,
    BATCH_ATLAS = 37,
    PRESENT_BATCH,
};
enum { HOST = 1, RENDER_GRAPH, ATLAS_HANDLE, HANDLE_LIMIT = 256 };
typedef struct {
    void *value;
    unsigned generation;
    int type, parent;
} Handle;

static Handle handles[HANDLE_LIMIT];
static _Atomic int owner_thread;
static unsigned count;

static int handle_id(int index) {
    return (int)(handles[index].generation * HANDLE_LIMIT + (unsigned)index + 1u);
}

static int insert(void *value, int type, int parent) {
    for (int i = 0; i < HANDLE_LIMIT; i++) {
        Handle *h = &handles[i];
        if (h->value || h->generation >= 0x7ffffeu) continue;
        h->value = value;
        h->type = type;
        h->parent = parent;
        count++;
        return handle_id(i);
    }
    return SURFACE_LIMIT;
}

static Handle *find(int id, int type) {
    if (id <= 0) return NULL;
    int index = (id - 1) % HANDLE_LIMIT;
    Handle *h = &handles[index];
    return h->value && handle_id(index) == id && (!type || h->type == type) ? h : NULL;
}

static void drop(Handle *h) {
    int id = handle_id((int)(h - handles));
    for (int i = 0; i < HANDLE_LIMIT; i++) {
        if (handles[i].value && handles[i].parent == id) drop(&handles[i]);
    }
    if (h->type == ATLAS_HANDLE)
        surface_atlas_destroy(h->value);
    else if (h->type == RENDER_GRAPH)
        surface_graph_destroy(h->value);
    else
        surface_linux_close(h->value);
    unsigned generation = h->generation + 1u;
    *h = (Handle){.generation = generation};
    count--;
}

static bool word_span(const void *p, int size) {
    return ((uintptr_t)p & 3u) == 0 && (size & 3) == 0;
}

static int host_call(int op, const int32_t *r, int n, SurfaceLinux *h, const uint8_t *in, int bytes,
                     uint8_t *out, int capacity) {
    switch (op) {
    case INFO:
        if (n != 2 || capacity < SURFACE_INFO_WORDS * 4) return SURFACE_INVALID;
        // The original 16-word query requests actual GPU capabilities.
        if (capacity < 84 && !surface_require_device(h)) return SURFACE_UNAVAILABLE;
        int32_t info[SURFACE_INFO_WORDS];
        surface_linux_info(h, info);
        memcpy(out, info, sizeof(info));
        if (capacity >= 84 && h->adaptive) {
            int32_t flags = 32 | (h->device ? 0 : 64);
            memcpy(out + 80, &flags, sizeof(flags));
        }
        return SURFACE_OK;
    case BATCH_ATLAS: {
        if (n != 5) return SURFACE_INVALID;
        SurfaceAtlas *a;
        int result = surface_batch_atlas(h, r[2], r[3], r[4], &a);
        if (result != SURFACE_OK) return result;
        result = insert(a, ATLAS_HANDLE, r[1]);
        if (result < 0) surface_atlas_destroy(a);
        return result;
    }
    case POLL:
        if (n == 3) return surface_linux_poll(h, r[2]);
        break;
    case EVENT:
        if (n != 2 || capacity < SURFACE_EVENT_WORDS * 4) return SURFACE_INVALID;
        int32_t words[SURFACE_EVENT_WORDS] = {0};
        int status = surface_linux_event(h, words, out + sizeof(words), capacity - sizeof(words));
        memcpy(out, words, sizeof(words));
        return status;
    case CURSOR:
        if (n == 3) return surface_linux_cursor(h, r[2]);
        break;
    case COPY:
        if (n == 2) return surface_linux_copy(h, in, (size_t)bytes);
        break;
    case PASTE:
        if (n == 2) return surface_linux_paste(h);
        break;
    case IME:
        if (n == 9) return surface_linux_ime(h, r[2] != 0, in, (size_t)bytes, r[3], r[4], r + 5);
        break;
    case GRAPH: {
        if (n != 3 || r[2] < 1 || !word_span(in, bytes)) return SURFACE_INVALID;
        SurfaceGraph *g;
        int result =
            surface_graph_create(h, (const int32_t *)in, (size_t)bytes / 4u, (size_t)r[2], &g);
        if (result != SURFACE_OK) return result;
        result = insert(g, RENDER_GRAPH, r[1]);
        if (result < 0) surface_graph_destroy(g);
        return result;
    }
    }
    return SURFACE_INVALID;
}

static int graph_call(int op, const int32_t *r, int n, SurfaceGraph *g, const uint8_t *in,
                      int bytes, uint8_t *out, int capacity) {
    switch (op) {
    case SHADER: {
        if (n != 5 || r[4] < 0 || r[4] >= 64 || bytes <= r[4]) return SURFACE_INVALID;
        char entry[64] = "main";
        if (r[4]) {
            if (memchr(in, 0, (size_t)r[4])) return SURFACE_INVALID;
            memcpy(entry, in, (size_t)r[4]);
            entry[r[4]] = 0;
        }
        return surface_graph_shader(g, r[2], r[3], in + r[4], (size_t)(bytes - r[4]), entry);
    }
    case PASS:
        if (n == 8) return surface_graph_pass(g, r[2], r[3], r[4], r[5], r[6], r[7]);
        break;
    case UNIFORM:
        if (n == 5 && r[4] > 0) return surface_graph_uniform(g, r[2], r[3], (size_t)r[4]);
        break;
    case LINEAR:
        if (n == 4) return surface_graph_linear(g, r[2], r[3]);
        break;
    case VERTEX_LAYOUT:
        if (n == 4 && bytes % 12 == 0 && word_span(in, bytes))
            return surface_graph_vertex_layout(g, r[2], r[3], (const int32_t *)in, bytes / 12u);
        break;
    case SEAL:
        if (n == 2) return surface_graph_seal(g);
        break;
    case BEGIN:
        if (n == 2) return surface_graph_begin(g);
        break;
    case UPLOAD:
        if (n == 9 && r[8] > 0)
            return surface_graph_upload(g, r[2], r[3], r[4], r[5], r[6], r[7], (size_t)r[8], in,
                                        (size_t)bytes);
        break;
    case DATA:
        if (n == 4) return surface_graph_data(g, r[2], r[3], in, (size_t)bytes);
        break;
    case VERTICES:
        if (n == 3) return surface_graph_vertices(g, r[2], in, (size_t)bytes);
        break;
    case SUBMIT:
        if (n == 2) return surface_graph_submit(g);
        break;
    case CANCEL:
        if (n != 2) return SURFACE_INVALID;
        surface_graph_cancel(g);
        return SURFACE_OK;
    case READ:
        if (n == 2) return surface_graph_read(g, out, (size_t)capacity);
        break;
    case SUBMISSIONS:
        if (n != 2 || capacity != 8) return SURFACE_INVALID;
        uint64_t submitted = surface_graph_submissions(g);
        memcpy(out, &submitted, sizeof(submitted));
        return SURFACE_OK;
    case ATLAS: {
        if (n != 4) return SURFACE_INVALID;
        SurfaceAtlas *a;
        int status = surface_atlas_create(g, r[2], r[3], &a);
        if (status != SURFACE_OK) return status;
        status = insert(a, ATLAS_HANDLE, r[1]);
        if (status < 0) surface_atlas_destroy(a);
        return status;
    }
    }
    return SURFACE_INVALID;
}

static int atlas_call(int op, const int32_t *r, int n, SurfaceAtlas *a, const uint8_t *in,
                      int bytes, uint8_t *out, int capacity) {
    if (op == FLUSH && n == 2) return surface_atlas_flush(a);
    if (op == PRESENT_BATCH && n == 3)
        return surface_atlas_present(a, (uint32_t)r[2], in, (size_t)bytes);
    if (op == SHAPE && n == 4 && word_span(out, capacity) &&
        capacity % (4 * SURFACE_GLYPH_WORDS) == 0)
        return surface_atlas_shape(a, r[2], in, (size_t)bytes, r[3],
                                   capacity ? (int32_t *)out : NULL,
                                   (size_t)capacity / (4u * SURFACE_GLYPH_WORDS));
    if (op == FONT && n == 4 && bytes > 0 && bytes <= 4096 && !memchr(in, 0, (size_t)bytes)) {
        char path[4097];
        memcpy(path, in, (size_t)bytes);
        path[bytes] = 0;
        return surface_atlas_font(a, path, r[2], r[3]);
    }
    return SURFACE_INVALID;
}

int32_t tetra_surface_linux(const int32_t *r, int32_t n, const uint8_t *in, int32_t bytes,
                            uint8_t *out, int32_t capacity) {
    if (!r || n < 1 || n > 9 || !word_span(r, 0) || bytes < 0 || (!in && bytes) || capacity < 0 ||
        (!out && capacity))
        return SURFACE_INVALID;
    int thread = gettid();
    int op = r[0];
    if (op == OPEN && n == 4) {
        int expected = 0;
        if (!atomic_compare_exchange_strong(&owner_thread, &expected, thread) && expected != thread)
            return SURFACE_INVALID;
        SurfaceLinux *host;
        int result = surface_linux_open(r[1], r[2], r[3], in, (size_t)bytes, &host);
        if (result == SURFACE_OK) {
            result = insert(host, HOST, 0);
            if (result < 0) surface_linux_close(host);
        }
        if (!count) atomic_store(&owner_thread, 0);
        return result;
    }
    if (n < 2 || atomic_load(&owner_thread) != thread) return SURFACE_INVALID;
    Handle *h = find(r[1], 0);
    if (!h) return SURFACE_INVALID;
    if (op == CLOSE && n == 2) {
        drop(h);
        if (!count) atomic_store(&owner_thread, 0);
        return SURFACE_OK;
    }
    if (h->type == HOST) return host_call(op, r, n, h->value, in, bytes, out, capacity);
    if (h->type == RENDER_GRAPH) return graph_call(op, r, n, h->value, in, bytes, out, capacity);
    return atlas_call(op, r, n, h->value, in, bytes, out, capacity);
}
