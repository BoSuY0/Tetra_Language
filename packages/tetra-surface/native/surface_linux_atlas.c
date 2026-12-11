#include "surface_linux_graph.h"

#include <ft2build.h>
#include FT_FREETYPE_H
#include <hb-ft.h>
#include <limits.h>
#include <stdlib.h>
#include <string.h>

enum { MAX_FONTS = 32 };
static const FT_Int32 glyph_load = FT_LOAD_TARGET_LIGHT | FT_LOAD_COLOR;

typedef struct {
    FT_Face face;
    hb_font_t *hb;
    int pixels, actual;
} Font;

typedef struct {
    uint32_t glyph;
    int font, x, y, w, h, left, top, right, bottom;
    bool color;
} Glyph;

struct SurfaceAtlas {
    SurfaceGraph *graph;
    int resource, width, height, x, y, line_height;
    uint8_t *pixels;
    Glyph *glyphs;
    size_t table_size, capacity, used;
    FT_Library ft;
    hb_buffer_t *buffer;
    Font fonts[MAX_FONTS];
    int font_count;
    int dirty_left, dirty_top, dirty_right, dirty_bottom;
    uint64_t revision, proposed_revision, proposed_epoch;
};

int surface_atlas_create(SurfaceGraph *g, int resource, int entries, SurfaceAtlas **out) {
    int w, h;
    if (!out || entries < 1 || entries > 65536 || !surface_graph_import_size(g, resource, &w, &h) ||
        (uint64_t)w * (uint64_t)h * 4u > 64u * 1024u * 1024u)
        return SURFACE_INVALID;
    SurfaceAtlas *a = calloc(1, sizeof(*a));
    if (!a) return SURFACE_LIMIT;
    a->graph = g;
    a->resource = resource;
    a->width = w;
    a->height = h;
    a->x = a->y = 1;
    a->capacity = (size_t)entries;
    a->table_size = 2;
    while (a->table_size < a->capacity * 2u) a->table_size *= 2;
    a->glyphs = calloc(a->table_size, sizeof(*a->glyphs));
    a->pixels = calloc((size_t)w * (size_t)h, 4);
    a->buffer = hb_buffer_create();
    if (!a->glyphs || !a->pixels || !hb_buffer_allocation_successful(a->buffer) ||
        FT_Init_FreeType(&a->ft) != 0 || !surface_graph_attach_atlas(g, a, resource)) {
        surface_atlas_destroy(a);
        return SURFACE_UNAVAILABLE;
    }
    *out = a;
    return SURFACE_OK;
}

void surface_atlas_destroy(SurfaceAtlas *a) {
    if (!a) return;
    surface_graph_detach_atlas(a->graph, a);
    for (int i = 0; i < a->font_count; i++) {
        hb_font_destroy(a->fonts[i].hb);
        FT_Done_Face(a->fonts[i].face);
    }
    if (a->ft) FT_Done_FreeType(a->ft);
    if (a->buffer) hb_buffer_destroy(a->buffer);
    free(a->pixels);
    free(a->glyphs);
    free(a);
}

int surface_atlas_font(SurfaceAtlas *a, const char *path, int index, int pixels) {
    if (!path || !*path || index < 0 || pixels < 1 || pixels > 4096) return SURFACE_INVALID;
    if (a->font_count == MAX_FONTS) return SURFACE_LIMIT;
    FT_Face face;
    if (FT_New_Face(a->ft, path, index, &face) != 0) return SURFACE_UNAVAILABLE;
    int result = FT_Set_Pixel_Sizes(face, 0, (unsigned)pixels);
    unsigned actual = 0;
    if (result != 0 && face->num_fixed_sizes > 0) {
        int best = 0;
        FT_Pos delta = LONG_MAX;
        for (int i = 0; i < face->num_fixed_sizes; i++) {
            FT_Pos d = face->available_sizes[i].y_ppem - pixels * 64;
            if (d < 0) d = -d;
            if (d < delta) {
                best = i;
                delta = d;
            }
        }
        result = FT_Select_Size(face, best);
    }
    if (!result) actual = face->size->metrics.y_ppem;
    if (!actual) {
        FT_Done_Face(face);
        return SURFACE_UNAVAILABLE;
    }
    hb_font_t *hb = hb_ft_font_create_referenced(face);
    if (hb == hb_font_get_empty()) {
        FT_Done_Face(face);
        return SURFACE_LIMIT;
    }
    hb_ft_font_set_load_flags(hb, glyph_load);
    int id = a->font_count++;
    a->fonts[id] = (Font){face, hb, pixels, (int)actual};
    return id;
}

static int scaled(const Font *f, int64_t value) {
    int64_t product = value * f->pixels;
    int64_t result = (product + (product < 0 ? -f->actual / 2 : f->actual / 2)) / f->actual;
    return result > INT_MAX ? INT_MAX : result < INT_MIN ? INT_MIN : (int)result;
}

static void mark_dirty(SurfaceAtlas *a, const Glyph *g) {
    if (a->dirty_left >= a->dirty_right) {
        a->dirty_left = g->x;
        a->dirty_top = g->y;
        a->dirty_right = g->x + g->w;
        a->dirty_bottom = g->y + g->h;
    } else {
        if (g->x < a->dirty_left) a->dirty_left = g->x;
        if (g->y < a->dirty_top) a->dirty_top = g->y;
        if (g->x + g->w > a->dirty_right) a->dirty_right = g->x + g->w;
        if (g->y + g->h > a->dirty_bottom) a->dirty_bottom = g->y + g->h;
    }
    a->revision++;
}

static bool pixels_from_bitmap(SurfaceAtlas *a, Glyph *g, const FT_Bitmap *bitmap) {
    g->color = bitmap->pixel_mode == FT_PIXEL_MODE_BGRA;
    if (!g->color && bitmap->pixel_mode != FT_PIXEL_MODE_GRAY &&
        bitmap->pixel_mode != FT_PIXEL_MODE_MONO)
        return false;
    size_t pitch = (size_t)(bitmap->pitch < 0 ? -(int64_t)bitmap->pitch : bitmap->pitch);
    for (int row = 0; row < g->h; row++) {
        const uint8_t *src =
            bitmap->buffer + (size_t)(bitmap->pitch < 0 ? g->h - row - 1 : row) * pitch;
        uint8_t *dst = a->pixels + ((size_t)(g->y + row) * (size_t)a->width + (size_t)g->x) * 4u;
        for (int x = 0; x < g->w; x++, dst += 4) {
            if (g->color) {
                dst[0] = src[x * 4 + 2];
                dst[1] = src[x * 4 + 1];
                dst[2] = src[x * 4];
                dst[3] = src[x * 4 + 3];
            } else {
                uint8_t c = bitmap->pixel_mode == FT_PIXEL_MODE_MONO
                                ? ((src[x / 8] & (0x80u >> (x % 8))) ? 255 : 0)
                                : src[x];
                dst[0] = dst[1] = dst[2] = dst[3] = c;
            }
        }
    }
    return true;
}

static int load_glyph(SurfaceAtlas *a, int font, uint32_t id, Glyph **out) {
    uint32_t hash = id * 0x9e3779b9u ^ (uint32_t)(font + 1) * 0x85ebca6bu;
    size_t mask = a->table_size - 1;
    Glyph *entry;
    for (size_t i = hash & mask;; i = (i + 1) & mask) {
        entry = &a->glyphs[i];
        if (entry->font == 0) break;
        if (entry->font == font + 1 && entry->glyph == id) {
            *out = entry;
            return SURFACE_OK;
        }
    }
    if (a->used == a->capacity) return SURFACE_LIMIT;
    const Font *f = &a->fonts[font];
    if (FT_Load_Glyph(f->face, id, glyph_load) != 0)
        return SURFACE_UNAVAILABLE;
    FT_GlyphSlot slot = f->face->glyph;
    if (slot->format != FT_GLYPH_FORMAT_BITMAP && FT_Render_Glyph(slot, FT_RENDER_MODE_NORMAL) != 0)
        return SURFACE_UNAVAILABLE;
    if (slot->bitmap.width > (unsigned)a->width || slot->bitmap.rows > (unsigned)a->height)
        return SURFACE_LIMIT;
    Glyph g = {
        .glyph = id, .font = font + 1, .w = (int)slot->bitmap.width, .h = (int)slot->bitmap.rows};
    if (g.w && g.h) {
        int x = a->x, y = a->y, line_height = a->line_height;
        if (x + g.w + 1 >= a->width) {
            x = 1;
            y += line_height;
            line_height = 0;
        }
        if (x + g.w >= a->width || y + g.h >= a->height) return SURFACE_LIMIT;
        g.x = x;
        g.y = y;
        if (!pixels_from_bitmap(a, &g, &slot->bitmap)) return SURFACE_UNAVAILABLE;
        a->x = x + g.w + 2;
        a->y = y;
        a->line_height = line_height > g.h + 2 ? line_height : g.h + 2;
        g.left = scaled(f, (int64_t)slot->bitmap_left * 64);
        g.top = scaled(f, -(int64_t)slot->bitmap_top * 64);
        g.right = scaled(f, ((int64_t)slot->bitmap_left + g.w) * 64);
        g.bottom = scaled(f, ((int64_t)g.h - slot->bitmap_top) * 64);
        mark_dirty(a, &g);
    }
    *entry = g;
    a->used++;
    *out = entry;
    return SURFACE_OK;
}

int surface_atlas_shape(SurfaceAtlas *a, int id, const uint8_t *text, size_t bytes, int direction,
                        int32_t *out, size_t rows) {
    if (id < 0 || id >= a->font_count || bytes > 262144 || direction < 0 || direction > 2 ||
        (bytes && (!text || !surface_utf8(text, bytes))) || (!out && rows))
        return SURFACE_INVALID;
    if (!bytes) return 0;
    Font *font = &a->fonts[id];
    hb_buffer_t *b = a->buffer;
    hb_buffer_reset(b);
    if (direction) hb_buffer_set_direction(b, direction == 1 ? HB_DIRECTION_LTR : HB_DIRECTION_RTL);
    hb_buffer_add_utf8(b, (const char *)text, (int)bytes, 0, (int)bytes);
    hb_buffer_guess_segment_properties(b);
    hb_shape(font->hb, b, NULL, 0);
    if (!hb_buffer_allocation_successful(b)) return SURFACE_LIMIT;
    unsigned count;
    const hb_glyph_info_t *infos = hb_buffer_get_glyph_infos(b, &count);
    const hb_glyph_position_t *positions = hb_buffer_get_glyph_positions(b, NULL);
    if (!out) return (int)count;
    if (rows < count) return SURFACE_LIMIT;
    for (unsigned i = 0; i < count; i++) {
        Glyph *g;
        int status = load_glyph(a, id, infos[i].codepoint, &g);
        if (status != SURFACE_OK) return status;
        const hb_glyph_position_t *p = &positions[i];
        const int32_t row[SURFACE_GLYPH_WORDS] = {
            (int32_t)g->glyph,
            (int32_t)infos[i].cluster,
            scaled(font, p->x_advance),
            scaled(font, -(int64_t)p->y_advance),
            scaled(font, p->x_offset),
            scaled(font, -(int64_t)p->y_offset),
            g->x,
            g->y,
            g->w,
            g->h,
            g->left,
            g->top,
            g->right,
            g->bottom,
            g->color,
            id,
        };
        memcpy(out + i * SURFACE_GLYPH_WORDS, row, sizeof(row));
    }
    return (int)count;
}

int surface_atlas_flush(SurfaceAtlas *a) {
    uint64_t epoch, committed;
    surface_graph_build_state(a->graph, &epoch, &committed);
    if (!epoch) return SURFACE_INVALID;
    // Clear once on the device. Only send glyph rows through the mapped scratch buffer.
    int status = surface_graph_clear_atlas(a->graph, a->resource);
    if (status != SURFACE_OK) return status;
    if (a->proposed_epoch && a->proposed_epoch == committed &&
        a->proposed_revision == a->revision) {
        a->dirty_left = a->dirty_top = a->dirty_right = a->dirty_bottom = 0;
    }
    if (a->dirty_right <= a->dirty_left ||
        (a->proposed_epoch == epoch && a->proposed_revision == a->revision))
        return SURFACE_OK;
    int x = a->dirty_left, y = a->dirty_top;
    size_t stride = (size_t)a->width * 4u, offset = (size_t)y * stride + (size_t)x * 4u;
    status = surface_graph_upload(a->graph, a->resource, x, y, a->dirty_right - x,
                                  a->dirty_bottom - y, SURFACE_RGBA8, stride,
                                  a->pixels + offset, (size_t)a->height * stride - offset);
    if (status == SURFACE_OK) {
        a->proposed_epoch = epoch;
        a->proposed_revision = a->revision;
    }
    return status;
}
