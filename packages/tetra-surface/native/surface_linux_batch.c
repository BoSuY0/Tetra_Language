// CPU implementation of the portable 2D quad stream. No scene or intermediate texture.
#define _GNU_SOURCE
#include "surface_linux_graph.h"
#include "surface_linux_wayland_wire.h"

#include <errno.h>
#include <limits.h>
#include <stdlib.h>
#include <string.h>
#include <sys/mman.h>
#include <unistd.h>

typedef struct {
    float x, y, u, v, r, g, b, a, left, top, width, height;
} Vertex;

typedef struct {
    Vertex first;
    float right, bottom, u1, v1;
} Quad;

typedef struct {
    int x, y, end_x, end_y;
} Rect;

typedef struct {
    struct wl_buffer *buffer;
    uint32_t *pixels;
    size_t bytes;
    Quad *previous;
    size_t count, capacity;
    uint64_t revision;
    uint32_t background;
    int width, height;
    bool busy, painted;
} Frame;

struct SurfaceBatch {
    SurfaceWindow *window;
    Frame frames[2];
};

static void released(void *data, struct wl_buffer *buffer) {
    Frame *f = data;
    if (f->buffer == buffer) f->busy = false;
}

static const struct wl_buffer_listener listener = {.release = released};

static void dispose(Frame *f) {
    if (f->buffer) wl_buffer_destroy(f->buffer);
    if (f->pixels) munmap(f->pixels, f->bytes);
    free(f->previous);
    *f = (Frame){0};
}

SurfaceBatch *surface_batch_create(SurfaceWindow *window) {
    SurfaceBatch *batch = calloc(1, sizeof(*batch));
    if (batch) batch->window = window;
    return batch;
}

void surface_batch_destroy(SurfaceBatch *batch) {
    for (int i = 0; i < 2; ++i) dispose(&batch->frames[i]);
    free(batch);
}

static bool backing(Frame *f, struct wl_shm *shm, int w, int h) {
    if (f->width == w && f->height == h) return true;
    dispose(f);
    size_t bytes = (size_t)w * h * 4;
    int fd = memfd_create("tetra-surface", MFD_CLOEXEC);
    if (fd < 0) return false;
    if (ftruncate(fd, (off_t)bytes) == 0) {
        void *pixels = mmap(NULL, bytes, PROT_READ | PROT_WRITE, MAP_SHARED, fd, 0);
        if (pixels != MAP_FAILED) {
            f->pixels = pixels;
            f->bytes = bytes;
            struct wl_shm_pool *pool = wl_shm_create_pool(shm, fd, (int)bytes);
            if (pool) {
                f->buffer = wl_shm_pool_create_buffer(pool, 0, w, h, w * 4, WL_SHM_FORMAT_XRGB8888);
                wl_shm_pool_destroy(pool);
            }
        }
    }
    close(fd);
    if (!f->buffer || wl_buffer_add_listener(f->buffer, &listener, f) < 0) {
        dispose(f);
        return false;
    }
    f->width = w;
    f->height = h;
    return true;
}

// Vertex positions are in clip space. Evaluate coverage at physical pixel centers.
static int boundary(float p, int size) {
    float v = (p + 1.0f) * 0.5f * size - 0.5f;
    if (v <= 0) return 0;
    if (v >= size) return size;
    return (int)v + (v > (int)v);
}

static Rect bounds(const Quad *q, const Frame *f) {
    return (Rect){boundary(q->first.x, f->width), boundary(q->first.y, f->height),
                  boundary(q->right, f->width), boundary(q->bottom, f->height)};
}

static void include(Rect *damage, Rect box) {
    if (box.x < damage->x) damage->x = box.x;
    if (box.y < damage->y) damage->y = box.y;
    if (box.end_x > damage->end_x) damage->end_x = box.end_x;
    if (box.end_y > damage->end_y) damage->end_y = box.end_y;
}

static float coverage(const Vertex *p, float x, float y) {
    float radius = -p->u - 1.0f;
    float dx = __builtin_fabsf(x - p->left - p->width * 0.5f) - p->width * 0.5f + radius;
    float dy = __builtin_fabsf(y - p->top - p->height * 0.5f) - p->height * 0.5f + radius;
    float edge = dx > dy ? dx : dy;
    if (dx > 0 && dy > 0) edge = __builtin_sqrtf(dx * dx + dy * dy);
    float t = 0.5f + radius - edge;
    if (t <= 0) return 0;
    if (t >= 1) return 1;
    return t * t * (3.0f - 2.0f * t);
}

static uint32_t blend(uint32_t dst, uint32_t rgb, uint32_t alpha) {
    if (alpha == 255) return rgb;
    // Packed red and blue lanes; rounded division by 255.
    uint32_t rb = (rgb & 0xff00ffu) * alpha + (dst & 0xff00ffu) * (255 - alpha) + 0x800080u;
    uint32_t green = (rgb & 0xff00u) * alpha + (dst & 0xff00u) * (255 - alpha) + 0x8000u;
    rb += (rb >> 8) & 0xff00ffu;
    green += (green >> 8) & 0xff00u;
    return ((rb >> 8) & 0xff00ffu) | ((green >> 8) & 0xff00u);
}

static uint32_t channel(float v) {
    return v <= 0 ? 0 : v >= 1 ? 255 : (uint32_t)(v * 255.0f + 0.5f);
}

// FreeType color glyphs are already premultiplied. Apply the run opacity only once.
static uint32_t blend_glyph(uint32_t dst, uint32_t rgba, float opacity) {
    float amount = channel(opacity) / 255.0f;
    float keep = 1.0f - amount * (rgba >> 24) / 255.0f;
    uint32_t r = channel(((rgba & 255) * amount + ((dst >> 16) & 255) * keep) / 255.0f);
    uint32_t g = channel((((rgba >> 8) & 255) * amount + ((dst >> 8) & 255) * keep) / 255.0f);
    uint32_t b = channel((((rgba >> 16) & 255) * amount + (dst & 255) * keep) / 255.0f);
    return (r << 16) | (g << 8) | b;
}

static void paint(Frame *f, const Quad *q, const SurfaceGlyphMap *atlas, Rect clip) {
    Rect box = bounds(q, f);
    if (box.x < clip.x) box.x = clip.x;
    if (box.y < clip.y) box.y = clip.y;
    if (box.end_x > clip.end_x) box.end_x = clip.end_x;
    if (box.end_y > clip.end_y) box.end_y = clip.end_y;
    if (box.x >= box.end_x || box.y >= box.end_y) return;
    const Vertex *p = &q->first;
    uint32_t rgb = (channel(p->r) << 16) | (channel(p->g) << 8) | channel(p->b);
    float x0 = (p->x + 1) * 0.5f * f->width, y0 = (p->y + 1) * 0.5f * f->height;
    float du = (q->u1 - p->u) / ((q->right - p->x) * 0.5f * f->width);
    float dv = (q->v1 - p->v) / ((q->bottom - p->y) * 0.5f * f->height);
    for (int y = box.y; y < box.end_y; ++y) {
        uint32_t *dst = f->pixels + (size_t)y * f->width;
        if (p->u < 0) {
            for (int x = box.x; x < box.end_x; ++x) {
                float alpha = p->a * coverage(p, x + 0.5f, y + 0.5f);
                dst[x] = blend(dst[x], rgb, channel(alpha));
            }
            continue;
        }
        // Coverage glyphs use one physical texel per pixel, even at fractional scale.
        float v = p->v + (y + 0.5f - y0) * dv;
        if (!(v >= 0 && v < 1)) continue;
        int row = (int)(v * atlas->height);
        if (row >= atlas->height) continue;
        for (int x = box.x; x < box.end_x; ++x) {
            float u = p->u + (x + 0.5f - x0) * du;
            if (!(u >= 0 && u < 1)) continue;
            int col = (int)(u * atlas->width);
            if (col >= atlas->width) continue;
            uint32_t texel = glyph_rgba(atlas, col, row);
            uint32_t alpha = texel >> 24;
            if (!alpha) continue;
            if (p->width < 0) dst[x] = blend_glyph(dst[x], texel, p->a);
            else dst[x] = blend(dst[x], rgb, channel(p->a * (alpha / 255.0f)));
        }
    }
}

// Only the first and diagonally opposite vertices carry independent quad data.
static bool decode(Quad *q, const uint8_t *src) {
    memcpy(&q->first, src, sizeof(Vertex));
    memcpy(&q->right, src + 2 * sizeof(Vertex), 4 * sizeof(float));
    float values[16];
    memcpy(values, q, sizeof(values));
    for (int i = 0; i < 16; ++i)
        if (!(values[i] >= -1.0e7f && values[i] <= 1.0e7f)) return false;
    return q->right >= q->first.x && q->bottom >= q->first.y;
}

static int redraw(Frame *f, const SurfaceGlyphMap *atlas, uint32_t bg, const uint8_t *src,
                  size_t count) {
    if (count > f->capacity) {
        Quad *next = realloc(f->previous, count * sizeof(Quad));
        if (!next) return SURFACE_LIMIT;
        f->previous = next;
        f->capacity = count;
    }
    Rect damage = {f->width, f->height, 0, 0};
    if (!f->painted || f->background != bg || f->revision != atlas->revision)
        damage = (Rect){0, 0, f->width, f->height};
    for (size_t i = 0; i < count; ++i) {
        Quad q;
        if (!decode(&q, src + i * 6 * sizeof(Vertex))) {
            f->painted = false;
            return SURFACE_INVALID;
        }
        if (i < f->count) {
            if (memcmp(&q, &f->previous[i], sizeof(q)) == 0) continue;
            include(&damage, bounds(&f->previous[i], f));
        }
        include(&damage, bounds(&q, f));
        f->previous[i] = q;
    }
    for (size_t i = count; i < f->count; ++i) include(&damage, bounds(&f->previous[i], f));
    f->count = count;
    f->painted = true;
    f->background = bg;
    f->revision = atlas->revision;
    if (damage.x >= damage.end_x || damage.y >= damage.end_y) return SURFACE_OK;
    for (int y = damage.y; y < damage.end_y; ++y) {
        uint32_t *dst = f->pixels + (size_t)y * f->width;
        for (int x = damage.x; x < damage.end_x; ++x) dst[x] = bg >> 8;
    }
    for (size_t i = 0; i < count; ++i) paint(f, &f->previous[i], atlas, damage);
    return SURFACE_OK;
}

int surface_batch_draw(SurfaceBatch *batch, const SurfaceGlyphMap *atlas, uint32_t bg,
                       const uint8_t *src, size_t bytes) {
    SurfaceWindow *window = batch->window;
    if (window->closed) return SURFACE_CLOSED;
    const size_t stride = 6 * sizeof(Vertex);
    if (bytes % stride || bytes / stride > 65536 || (!src && bytes)) return SURFACE_INVALID;
    int w = (window->width * window->scale + 60) / 120;
    int h = (window->height * window->scale + 60) / 120;
    if (w < 1 || h < 1 || (uint64_t)w * h > 32u * 1024u * 1024u) return SURFACE_LIMIT;
    Frame *f = &batch->frames[0];
    if (f->busy) ++f;
    if (f->busy) return SURFACE_RETRY;
    if (!backing(f, window->wayland_shm, w, h)) return SURFACE_UNAVAILABLE;
    int result = redraw(f, atlas, bg, src, bytes / stride);
    if (result != SURFACE_OK) return result;
    struct wl_surface *surface = window->wayland_surface;
    wl_surface_attach(surface, f->buffer, 0, 0);
    // CPU damage is relative to this backing, not necessarily the last displayed frame.
    wl_surface_damage(surface, 0, 0, INT32_MAX, INT32_MAX);
    wl_surface_commit(surface);
    f->busy = true;
    if (wl_display_flush(window->display) < 0 && errno != EAGAIN) return SURFACE_DEVICE_ERROR;
    return SURFACE_OK;
}
