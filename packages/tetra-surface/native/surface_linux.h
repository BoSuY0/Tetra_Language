#ifndef TETRA_SURFACE_LINUX_H
#define TETRA_SURFACE_LINUX_H

#include <stdbool.h>
#include <stddef.h>
#include <stdint.h>

typedef struct SurfaceLinux SurfaceLinux;
typedef struct SurfaceGraph SurfaceGraph;
typedef struct SurfaceAtlas SurfaceAtlas;

enum {
    SURFACE_OK,
    SURFACE_RETRY,
    SURFACE_CLOSED,
    SURFACE_INVALID = -1,
    SURFACE_LIMIT = -2,
    SURFACE_UNAVAILABLE = -3,
    SURFACE_DEVICE_ERROR = -4,
};
enum { SURFACE_AUTO, SURFACE_WAYLAND, SURFACE_X11, SURFACE_HEADLESS };
enum {
    SURFACE_RESIZE = 1,
    SURFACE_CLOSE,
    SURFACE_FOCUS,
    SURFACE_POINTER,
    SURFACE_BUTTON,
    SURFACE_SCROLL,
    SURFACE_KEY,
    SURFACE_TEXT,
    SURFACE_PREEDIT,
    SURFACE_DELETE,
    SURFACE_CLIPBOARD,
    SURFACE_DROP,
    SURFACE_TRANSFER_FAILED,
    SURFACE_OVERFLOW,
};
enum { SURFACE_SCROLL_PIXELS, SURFACE_SCROLL_WHEEL };
enum {
    SURFACE_CURSOR_DEFAULT,
    SURFACE_CURSOR_TEXT,
    SURFACE_CURSOR_HAND,
    SURFACE_CURSOR_CROSSHAIR,
    SURFACE_CURSOR_MOVE,
    SURFACE_CURSOR_EW_RESIZE,
    SURFACE_CURSOR_NS_RESIZE,
    SURFACE_CURSOR_WAIT,
    SURFACE_CURSOR_NONE,
};
enum {
    SURFACE_SAMPLE = 1,
    SURFACE_COLOR = 2,
    SURFACE_DEPTH = 4,
    SURFACE_STORAGE = 8,
    SURFACE_BACKDROP = 16,
};
enum {
    SURFACE_READ_SAMPLE,
    SURFACE_READ_DEPTH,
    SURFACE_READ_STORAGE,
    SURFACE_READ_BACKDROP,
    SURFACE_WRITE_COLOR,
    SURFACE_WRITE_DEPTH,
    SURFACE_WRITE_STORAGE,
};
enum {
    SURFACE_R8 = 1,
    SURFACE_RG8 = 2,
    SURFACE_RGBA8 = 4,
    SURFACE_BGRA8 = 8,
    SURFACE_RGBA8_SRGB = 16,
    SURFACE_BGRA8_SRGB = 32,
    SURFACE_RGBA16_FLOAT = 64,
    SURFACE_R32_FLOAT = 128,
    SURFACE_DEPTH16 = 256,
    SURFACE_DEPTH32_FLOAT = 512,
    SURFACE_DEPTH24_STENCIL8 = 1024,
};
enum { SURFACE_VERTEX, SURFACE_FRAGMENT, SURFACE_COMPUTE };
enum {
    SURFACE_BLEND = 1,
    SURFACE_DEPTH_TEST = 2,
    SURFACE_DEPTH_WRITE = 4,
    SURFACE_LINES = 8,
    SURFACE_POINTS = 16,
    SURFACE_STRIP = 32,
    SURFACE_DYNAMIC_VERTICES = 64,
};
enum { SURFACE_GRAPH_MAGIC = 0x48504753, SURFACE_EVENT_WORDS = 8, SURFACE_INFO_WORDS = 16 };

// All calls except monotonic time belong to one event/render thread. Close the host last.
int surface_linux_open(int mode, int width, int height, const uint8_t *title, size_t bytes,
                       SurfaceLinux **out);
void surface_linux_close(SurfaceLinux *host);
int surface_linux_poll(SurfaceLinux *host, int timeout_ms);
int surface_linux_event(SurfaceLinux *host, int32_t *words, uint8_t *text, size_t capacity);
void surface_linux_info(SurfaceLinux *host, int32_t *words);
int surface_linux_cursor(SurfaceLinux *host, int shape);
int surface_linux_copy(SurfaceLinux *host, const uint8_t *text, size_t bytes);
int surface_linux_paste(SurfaceLinux *host);
int surface_linux_ime(SurfaceLinux *host, bool enable, const uint8_t *text, size_t bytes,
                      int cursor, int anchor, const int32_t rect[4]);
uint64_t surface_linux_now(void);

// Packet: magic, live passes, resources, slots, accesses, present resource;
// then (width,height,samples,format,usage,slot) per resource. Slot -1 is a data
// import; slot -2 is unused. Then (scheduled pass,resource,access,binding) per access.
// Image descriptors use set 0. Color writes use their fragment output location.
int surface_graph_create(SurfaceLinux *host, const int32_t *packet, size_t words,
                         size_t scratch_bytes, SurfaceGraph **out);
void surface_graph_destroy(SurfaceGraph *graph);
int surface_graph_shader(SurfaceGraph *graph, int pass, int stage, const void *code, size_t bytes,
                         const char *entry);
int surface_graph_pass(SurfaceGraph *graph, int pass, int flags, int x, int y, int z,
                       int push_bytes);
int surface_graph_uniform(SurfaceGraph *graph, int pass, int binding, size_t bytes);
int surface_graph_linear(SurfaceGraph *graph, int pass, int binding);
// Attributes are (location, components, byte offset); components are 32-bit floats.
int surface_graph_vertex_layout(SurfaceGraph *graph, int pass, int stride,
                                const int32_t *attributes, size_t count);
int surface_graph_seal(SurfaceGraph *graph);
int surface_graph_begin(SurfaceGraph *graph);
// Pixels are top-down; stride can include padding. The caller retains the source.
int surface_graph_upload(SurfaceGraph *graph, int resource, int x, int y, int w, int h, int format,
                         size_t stride, const uint8_t *source, size_t bytes);
int surface_graph_data(SurfaceGraph *graph, int pass, int binding, const void *bytes, size_t size);
int surface_graph_vertices(SurfaceGraph *graph, int pass, const void *bytes, size_t size);
int surface_graph_submit(SurfaceGraph *graph);
void surface_graph_cancel(SurfaceGraph *graph);
int surface_graph_read(SurfaceGraph *graph, uint8_t *bytes, size_t capacity);
uint64_t surface_graph_submissions(const SurfaceGraph *graph);

enum { SURFACE_GLYPH_WORDS = 16 };
int surface_batch_atlas(SurfaceLinux *, int width, int height, int entries, SurfaceAtlas **);
int surface_atlas_present(SurfaceAtlas *, uint32_t background, const uint8_t *, size_t bytes);
// Each atlas packs into one imported RGBA8 texture. Supply one font per shaped run.
int surface_atlas_create(SurfaceGraph *graph, int resource, int entries, SurfaceAtlas **out);
void surface_atlas_destroy(SurfaceAtlas *atlas);
int surface_atlas_font(SurfaceAtlas *atlas, const char *path, int face, int pixels);
int surface_atlas_shape(SurfaceAtlas *atlas, int font, const uint8_t *text, size_t bytes,
                        int direction, int32_t *glyphs, size_t rows);
int surface_atlas_flush(SurfaceAtlas *atlas);

// The Tetra boundary uses integer handles and borrowed byte/word spans.
int32_t tetra_surface_linux(const int32_t *request, int32_t words, const uint8_t *input,
                            int32_t bytes, uint8_t *output, int32_t capacity);

#endif
