#ifndef TETRA_SURFACE_LINUX_GRAPH_H
#define TETRA_SURFACE_LINUX_GRAPH_H

#include "surface_linux_device.h"

bool surface_graph_import_size(SurfaceGraph *, int, int *, int *);
void surface_graph_detach_atlas(SurfaceGraph *, SurfaceAtlas *);
bool surface_graph_attach_atlas(SurfaceGraph *, SurfaceAtlas *, int);
int surface_graph_clear_atlas(SurfaceGraph *, int);
void surface_graph_build_state(SurfaceGraph *, uint64_t *, uint64_t *);

typedef struct SurfaceBatch SurfaceBatch;
enum { GLYPH_SIDE = 32, GLYPH_AREA = GLYPH_SIDE * GLYPH_SIDE };

// A tile starts as a coverage mask. Only tiles containing color ink need RGBA.
typedef struct {
    uint8_t *pixels;
    bool color;
} SurfaceGlyphTile;

typedef struct {
    SurfaceGlyphTile *tiles;
    int width, height, columns;
    uint64_t revision;
} SurfaceGlyphMap;

static inline SurfaceGlyphTile *glyph_tile(const SurfaceGlyphMap *map, int x, int y) {
    return &map->tiles[(y / GLYPH_SIDE) * map->columns + x / GLYPH_SIDE];
}

static inline int glyph_index(int x, int y) {
    return (y % GLYPH_SIDE) * GLYPH_SIDE + x % GLYPH_SIDE;
}

// Coordinates must already be clipped to the atlas. Linux x64 packs RGBA low to high.
static inline uint32_t glyph_rgba(const SurfaceGlyphMap *map, int x, int y) {
    const SurfaceGlyphTile *tile = glyph_tile(map, x, y);
    if (!tile->pixels) return 0;
    int i = glyph_index(x, y);
    if (tile->color) return ((const uint32_t *)tile->pixels)[i];
    return tile->pixels[i] * 0x01010101u;
}

int surface_graph_upload_glyphs(SurfaceGraph *, int, int, int, int, int, const SurfaceGlyphMap *);
SurfaceBatch *surface_batch_create(SurfaceWindow *);
void surface_batch_destroy(SurfaceBatch *);
int surface_batch_draw(SurfaceBatch *, const SurfaceGlyphMap *, uint32_t, const uint8_t *, size_t);

#endif
