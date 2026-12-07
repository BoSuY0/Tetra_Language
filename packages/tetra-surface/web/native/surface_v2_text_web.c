#include <stdint.h>
#include <stddef.h>
#include <stdlib.h>
#include "surface_v2_builtin_fonts.h"

#include <hb.h>
#include <hb-ot.h>

#include <ft2build.h>
#include FT_FREETYPE_H

enum {
    TETRA_SURFACE_V2_TEXT_OK = 0,
    TETRA_SURFACE_V2_TEXT_INVALID_ARGUMENT = 1,
    TETRA_SURFACE_V2_TEXT_INVALID_UTF8 = 2,
    TETRA_SURFACE_V2_TEXT_INVALID_DIRECTION = 3,
    TETRA_SURFACE_V2_TEXT_INSUFFICIENT_CAPACITY = 4,
    TETRA_SURFACE_V2_TEXT_INVALID_FONT_HANDLE = 5,
    TETRA_SURFACE_V2_TEXT_FONT_LIMIT = 6,
    TETRA_SURFACE_V2_TEXT_BACKEND_FAILURE = 7,
    TETRA_SURFACE_V2_GLYPH_WORDS = 6,
    TETRA_SURFACE_V2_METRIC_WORDS = 8,
    TETRA_SURFACE_V2_MAX_FONT_BYTES = 6 * 1024 * 1024,
    TETRA_SURFACE_V2_MAX_FONT_CACHE_BYTES = 16 * 1024 * 1024,
    TETRA_SURFACE_V2_MAX_TEXT_BYTES = 1024 * 1024,
    TETRA_SURFACE_V2_MAX_BRIDGE_BYTES = 40 * 1024 * 1024,
    TETRA_SURFACE_V2_MAX_FONTS = 16,
    TETRA_SURFACE_V2_STYLE_SIZE_MASK = (1 << 20) - 1,
    TETRA_SURFACE_V2_STYLE_DIRECTION_SHIFT = 20,
    TETRA_SURFACE_V2_STYLE_KNOWN_MASK = (1 << 22) - 1,
    TETRA_SURFACE_V2_ALLOCATION_MAGIC = 0x54325332,
};

typedef union {
    max_align_t alignment;
    struct {
        uint32_t magic;
        uint32_t bytes;
    } allocation;
} tetra_surface_v2_allocation_header;

typedef union {
    max_align_t alignment;
    struct {
        uint32_t bytes;
        uint32_t reserved;
    } allocation;
} tetra_surface_v2_runtime_allocation_header;

void *__real_malloc(size_t bytes);
void __real_free(void *pointer);
void *__real_calloc(size_t count, size_t bytes);
void *__real_realloc(void *pointer, size_t bytes);

static uint32_t tetra_surface_v2_alloc_total_count;
static uint32_t tetra_surface_v2_alloc_total_bytes;
static uint32_t tetra_surface_v2_alloc_live_count;
static uint32_t tetra_surface_v2_alloc_live_bytes;

static uint32_t tetra_surface_v2_saturating_add(uint32_t left, uint32_t right) {
    return left > UINT32_MAX - right ? UINT32_MAX : left + right;
}

static uint32_t tetra_surface_v2_memory_pages(void) {
    return (uint32_t)__builtin_wasm_memory_size(0);
}

static void tetra_surface_v2_record_memory_growth(uint32_t before_pages) {
    uint32_t after_pages = tetra_surface_v2_memory_pages();
    if (after_pages <= before_pages) return;
    uint32_t pages = after_pages - before_pages;
    uint32_t bytes = pages > UINT32_MAX / 65536u ? UINT32_MAX : pages * 65536u;
    tetra_surface_v2_alloc_total_count = tetra_surface_v2_saturating_add(tetra_surface_v2_alloc_total_count, 1);
    tetra_surface_v2_alloc_total_bytes = tetra_surface_v2_saturating_add(tetra_surface_v2_alloc_total_bytes, bytes);
}

void *__wrap_malloc(size_t bytes) {
    if (bytes == 0) bytes = 1;
    if (bytes > UINT32_MAX || bytes > SIZE_MAX - sizeof(tetra_surface_v2_runtime_allocation_header)) return NULL;
	uint32_t before_pages = tetra_surface_v2_memory_pages();
    tetra_surface_v2_runtime_allocation_header *header = __real_malloc(
        sizeof(tetra_surface_v2_runtime_allocation_header) + bytes
    );
    if (header == NULL) return NULL;
	tetra_surface_v2_record_memory_growth(before_pages);
    header->allocation.bytes = (uint32_t)bytes;
    header->allocation.reserved = 0;
    tetra_surface_v2_alloc_live_count = tetra_surface_v2_saturating_add(tetra_surface_v2_alloc_live_count, 1);
    tetra_surface_v2_alloc_live_bytes = tetra_surface_v2_saturating_add(tetra_surface_v2_alloc_live_bytes, (uint32_t)bytes);
    return header + 1;
}

void __wrap_free(void *pointer) {
    if (pointer == NULL) return;
    tetra_surface_v2_runtime_allocation_header *header =
        ((tetra_surface_v2_runtime_allocation_header *)pointer) - 1;
    uint32_t bytes = header->allocation.bytes;
    if (tetra_surface_v2_alloc_live_count > 0) tetra_surface_v2_alloc_live_count -= 1;
    if (tetra_surface_v2_alloc_live_bytes >= bytes) tetra_surface_v2_alloc_live_bytes -= bytes;
    else tetra_surface_v2_alloc_live_bytes = 0;
    header->allocation.bytes = 0;
    __real_free(header);
}

void *__wrap_calloc(size_t count, size_t bytes) {
    if (count != 0 && bytes > SIZE_MAX / count) return NULL;
    size_t total = count * bytes;
    void *pointer = __wrap_malloc(total);
    if (pointer != NULL) {
        uint8_t *out = pointer;
        for (size_t index = 0; index < total; ++index) out[index] = 0;
    }
    return pointer;
}

void *__wrap_realloc(void *pointer, size_t bytes) {
    if (pointer == NULL) return __wrap_malloc(bytes);
    if (bytes == 0) {
        __wrap_free(pointer);
        return NULL;
    }
    if (bytes > UINT32_MAX || bytes > SIZE_MAX - sizeof(tetra_surface_v2_runtime_allocation_header)) return NULL;
    tetra_surface_v2_runtime_allocation_header *old_header =
        ((tetra_surface_v2_runtime_allocation_header *)pointer) - 1;
    uint32_t old_bytes = old_header->allocation.bytes;
	uint32_t before_pages = tetra_surface_v2_memory_pages();
    tetra_surface_v2_runtime_allocation_header *header = __real_realloc(
        old_header, sizeof(tetra_surface_v2_runtime_allocation_header) + bytes
    );
    if (header == NULL) return NULL;
	tetra_surface_v2_record_memory_growth(before_pages);
    header->allocation.bytes = (uint32_t)bytes;
    header->allocation.reserved = 0;
    if (tetra_surface_v2_alloc_live_bytes >= old_bytes) tetra_surface_v2_alloc_live_bytes -= old_bytes;
    else tetra_surface_v2_alloc_live_bytes = 0;
    tetra_surface_v2_alloc_live_bytes = tetra_surface_v2_saturating_add(tetra_surface_v2_alloc_live_bytes, (uint32_t)bytes);
    return header + 1;
}

int32_t __tetra_surface_v2_allocation_snapshot(int32_t *out_words, int32_t out_capacity_words) {
    if (out_capacity_words < 0 || (out_capacity_words > 0 && out_words == NULL)) {
        return TETRA_SURFACE_V2_TEXT_INVALID_ARGUMENT;
    }
    if (out_capacity_words < 4) return TETRA_SURFACE_V2_TEXT_INSUFFICIENT_CAPACITY;
    out_words[0] = (int32_t)(tetra_surface_v2_alloc_total_count > INT32_MAX ? INT32_MAX : tetra_surface_v2_alloc_total_count);
    out_words[1] = (int32_t)(tetra_surface_v2_alloc_total_bytes > INT32_MAX ? INT32_MAX : tetra_surface_v2_alloc_total_bytes);
    out_words[2] = (int32_t)(tetra_surface_v2_alloc_live_count > INT32_MAX ? INT32_MAX : tetra_surface_v2_alloc_live_count);
    out_words[3] = (int32_t)(tetra_surface_v2_alloc_live_bytes > INT32_MAX ? INT32_MAX : tetra_surface_v2_alloc_live_bytes);
    return TETRA_SURFACE_V2_TEXT_OK;
}

typedef struct {
    const uint8_t *bytes;
    int32_t len;
    uint32_t generation;
    uint32_t references;
    int32_t builtin_pack;
    hb_blob_t *hb_blob;
    hb_face_t *hb_face;
    hb_font_t *hb_font;
    hb_buffer_t *hb_buffer;
    hb_shape_plan_t *hb_shape_plan;
    hb_segment_properties_t hb_shape_properties;
    FT_Library ft_library;
    FT_Face ft_face;
} tetra_surface_v2_font_slot;

static uint32_t tetra_surface_v2_bridge_bytes = 0;
static tetra_surface_v2_font_slot tetra_surface_v2_fonts[TETRA_SURFACE_V2_MAX_FONTS];
static int32_t tetra_surface_v2_font_cache_bytes = 0;

int32_t __tetra_surface_v2_text_capabilities(void) {
    return 7;
}

void *__tetra_surface_v2_text_alloc(int32_t bytes) {
    if (bytes <= 0 || bytes > TETRA_SURFACE_V2_MAX_BRIDGE_BYTES) return NULL;
    uint32_t requested = (uint32_t)bytes;
    if (requested > TETRA_SURFACE_V2_MAX_BRIDGE_BYTES - tetra_surface_v2_bridge_bytes ||
        requested > SIZE_MAX - sizeof(tetra_surface_v2_allocation_header)) return NULL;
    tetra_surface_v2_allocation_header *header = malloc(
        sizeof(tetra_surface_v2_allocation_header) + (size_t)requested
    );
    if (header == NULL) return NULL;
    header->allocation.magic = TETRA_SURFACE_V2_ALLOCATION_MAGIC;
    header->allocation.bytes = requested;
    tetra_surface_v2_bridge_bytes += requested;
    return header + 1;
}

void __tetra_surface_v2_text_free(void *pointer) {
    if (pointer == NULL) return;
    tetra_surface_v2_allocation_header *header =
        ((tetra_surface_v2_allocation_header *)pointer) - 1;
    if (header->allocation.magic != TETRA_SURFACE_V2_ALLOCATION_MAGIC ||
        header->allocation.bytes > tetra_surface_v2_bridge_bytes) return;
    uint32_t released = header->allocation.bytes;
    header->allocation.magic = 0;
    header->allocation.bytes = 0;
    tetra_surface_v2_bridge_bytes -= released;
    free(header);
}

static int tetra_surface_v2_valid_utf8(const uint8_t *bytes, int32_t len) {
    int32_t at = 0;
    while (at < len) {
        uint8_t first = bytes[at++];
        if (first < 0x80) continue;
        int32_t needed = 0;
        uint32_t scalar = 0;
        uint32_t minimum = 0;
        if (first >= 0xc2 && first <= 0xdf) {
            needed = 1; scalar = first & 0x1f; minimum = 0x80;
        } else if (first >= 0xe0 && first <= 0xef) {
            needed = 2; scalar = first & 0x0f; minimum = 0x800;
        } else if (first >= 0xf0 && first <= 0xf4) {
            needed = 3; scalar = first & 0x07; minimum = 0x10000;
        } else {
            return 0;
        }
        if (needed > len - at) return 0;
        for (int32_t index = 0; index < needed; ++index) {
            uint8_t next = bytes[at++];
            if ((next & 0xc0) != 0x80) return 0;
            scalar = (scalar << 6) | (uint32_t)(next & 0x3f);
        }
        if (scalar < minimum || scalar > 0x10ffff ||
            (scalar >= 0xd800 && scalar <= 0xdfff)) return 0;
    }
    return 1;
}

static int32_t tetra_surface_v2_font_handle(int32_t slot, uint32_t generation) {
    return (int32_t)((generation << 8) | (uint32_t)(slot + 1));
}

static tetra_surface_v2_font_slot *tetra_surface_v2_font_from_handle(int32_t handle) {
    if (handle <= 0) return NULL;
    int32_t slot = (handle & 0xff) - 1;
    uint32_t generation = (uint32_t)handle >> 8;
    if (slot < 0 || slot >= TETRA_SURFACE_V2_MAX_FONTS || generation == 0) return NULL;
    tetra_surface_v2_font_slot *font = &tetra_surface_v2_fonts[slot];
    if (font->bytes == NULL || font->generation != generation) return NULL;
    return font;
}

static void tetra_surface_v2_font_backend_destroy(tetra_surface_v2_font_slot *font) {
    if (font->hb_shape_plan != NULL) hb_shape_plan_destroy(font->hb_shape_plan);
    if (font->hb_buffer != NULL) hb_buffer_destroy(font->hb_buffer);
    if (font->hb_font != NULL) hb_font_destroy(font->hb_font);
    if (font->hb_face != NULL) hb_face_destroy(font->hb_face);
    if (font->hb_blob != NULL) hb_blob_destroy(font->hb_blob);
    if (font->ft_face != NULL) FT_Done_Face(font->ft_face);
    if (font->ft_library != NULL) FT_Done_FreeType(font->ft_library);
    font->hb_shape_plan = NULL;
    font->hb_buffer = NULL;
    font->hb_font = NULL;
    font->hb_face = NULL;
    font->hb_blob = NULL;
    font->ft_face = NULL;
    font->ft_library = NULL;
}

static int tetra_surface_v2_font_backend_init(tetra_surface_v2_font_slot *font) {
    font->hb_blob = hb_blob_create((const char *)font->bytes, (unsigned int)font->len,
                                   HB_MEMORY_MODE_READONLY, NULL, NULL);
    font->hb_face = font->hb_blob == NULL ? NULL : hb_face_create(font->hb_blob, 0);
    font->hb_font = font->hb_face == NULL ? NULL : hb_font_create(font->hb_face);
    font->hb_buffer = hb_buffer_create();
    if (font->hb_face == NULL || font->hb_font == NULL || font->hb_buffer == NULL ||
        hb_face_get_glyph_count(font->hb_face) == 0 ||
        FT_Init_FreeType(&font->ft_library) != 0 ||
        FT_New_Memory_Face(font->ft_library, font->bytes, font->len, 0, &font->ft_face) != 0) {
        tetra_surface_v2_font_backend_destroy(font);
        return 0;
    }
    hb_ot_font_set_funcs(font->hb_font);
    return 1;
}

static int32_t tetra_surface_v2_free_font_slot(void) {
    for (int32_t index = 0; index < TETRA_SURFACE_V2_MAX_FONTS; ++index) {
        if (tetra_surface_v2_fonts[index].bytes == NULL) return index;
    }
    return -1;
}

int32_t __tetra_surface_v2_register_font_pack(int32_t pack_id, int32_t *out_handle) {
    if (out_handle == NULL || (pack_id != 1 && pack_id != 4 && pack_id != 6)) {
        return TETRA_SURFACE_V2_TEXT_INVALID_ARGUMENT;
    }
    for (int32_t index = 0; index < TETRA_SURFACE_V2_MAX_FONTS; ++index) {
        tetra_surface_v2_font_slot *active = &tetra_surface_v2_fonts[index];
        if (active->bytes != NULL && active->builtin_pack == pack_id) {
            if (active->references == UINT32_MAX) return TETRA_SURFACE_V2_TEXT_FONT_LIMIT;
            active->references += 1;
            *out_handle = tetra_surface_v2_font_handle(index, active->generation);
            return TETRA_SURFACE_V2_TEXT_OK;
        }
    }
    const uint8_t *bytes = pack_id == 1 ? tetra_surface_v2_builtin_font_1 : (pack_id == 4 ? tetra_surface_v2_builtin_font_4 : tetra_surface_v2_builtin_font_6);
    int32_t len = pack_id == 1 ? TETRA_SURFACE_V2_BUILTIN_FONT_1_LEN : (pack_id == 4 ? TETRA_SURFACE_V2_BUILTIN_FONT_4_LEN : TETRA_SURFACE_V2_BUILTIN_FONT_6_LEN);
    int32_t slot = tetra_surface_v2_free_font_slot();
    if (slot < 0) return TETRA_SURFACE_V2_TEXT_FONT_LIMIT;
    tetra_surface_v2_font_slot *font = &tetra_surface_v2_fonts[slot];
    uint32_t generation = font->generation + 1;
    if (generation == 0 || generation > 0x007fffffU) generation = 1;
    font->bytes = bytes;
    font->len = len;
    font->generation = generation;
    font->references = 1;
    font->builtin_pack = pack_id;
    if (!tetra_surface_v2_font_backend_init(font)) {
        font->bytes = NULL;
        font->len = 0;
        font->references = 0;
        font->builtin_pack = 0;
        return TETRA_SURFACE_V2_TEXT_BACKEND_FAILURE;
    }
    *out_handle = tetra_surface_v2_font_handle(slot, generation);
    return TETRA_SURFACE_V2_TEXT_OK;
}

int32_t __tetra_surface_v2_register_font(
    const uint8_t *font_bytes,
    int32_t font_len,
    int32_t face_index,
    int32_t flags,
    int32_t *out_handle
) {
    if (font_bytes == NULL || out_handle == NULL || font_len <= 0 ||
        font_len > TETRA_SURFACE_V2_MAX_FONT_BYTES || face_index != 0 || flags != 0) {
        return TETRA_SURFACE_V2_TEXT_INVALID_ARGUMENT;
    }
    if (font_len > TETRA_SURFACE_V2_MAX_FONT_CACHE_BYTES - tetra_surface_v2_font_cache_bytes) {
        return TETRA_SURFACE_V2_TEXT_FONT_LIMIT;
    }

    int32_t slot = tetra_surface_v2_free_font_slot();
    if (slot < 0) return TETRA_SURFACE_V2_TEXT_FONT_LIMIT;
    uint8_t *copy = (uint8_t *)malloc((size_t)font_len);
    if (copy == NULL) return TETRA_SURFACE_V2_TEXT_FONT_LIMIT;
    for (int32_t index = 0; index < font_len; ++index) copy[index] = font_bytes[index];

    tetra_surface_v2_font_slot *font = &tetra_surface_v2_fonts[slot];
    uint32_t generation = font->generation + 1;
    if (generation == 0 || generation > 0x007fffffU) generation = 1;
    font->bytes = copy;
    font->len = font_len;
    font->generation = generation;
    font->references = 1;
    font->builtin_pack = 0;
    if (!tetra_surface_v2_font_backend_init(font)) {
        free(copy);
        font->bytes = NULL;
        font->len = 0;
        font->references = 0;
        return TETRA_SURFACE_V2_TEXT_BACKEND_FAILURE;
    }
    tetra_surface_v2_font_cache_bytes += font_len;
    *out_handle = tetra_surface_v2_font_handle(slot, generation);
    return TETRA_SURFACE_V2_TEXT_OK;
}

int32_t __tetra_surface_v2_release_font(int32_t handle) {
    tetra_surface_v2_font_slot *font = tetra_surface_v2_font_from_handle(handle);
    if (font == NULL) return TETRA_SURFACE_V2_TEXT_INVALID_FONT_HANDLE;
    if (font->references > 1) {
        font->references -= 1;
        return TETRA_SURFACE_V2_TEXT_OK;
    }
    tetra_surface_v2_font_backend_destroy(font);
    if (font->builtin_pack == 0) {
        tetra_surface_v2_font_cache_bytes -= font->len;
        free((void *)font->bytes);
    }
    font->bytes = NULL;
    font->len = 0;
    font->references = 0;
    font->builtin_pack = 0;
    return TETRA_SURFACE_V2_TEXT_OK;
}

int32_t __tetra_surface_v2_shape_utf8(
    int32_t font_handle,
    const uint8_t *text_bytes,
    int32_t text_len,
    int32_t style_word,
    int32_t *out_words,
    int32_t out_capacity_words,
    int32_t *out_required_words,
    int32_t flags
) {
    if (text_bytes == NULL || out_required_words == NULL || text_len < 0 ||
        text_len > TETRA_SURFACE_V2_MAX_TEXT_BYTES || out_capacity_words < 0 || flags != 0 ||
        (out_capacity_words > 0 && out_words == NULL) ||
        (style_word & ~TETRA_SURFACE_V2_STYLE_KNOWN_MASK) != 0) {
        return TETRA_SURFACE_V2_TEXT_INVALID_ARGUMENT;
    }
    tetra_surface_v2_font_slot *registered = tetra_surface_v2_font_from_handle(font_handle);
    if (registered == NULL) return TETRA_SURFACE_V2_TEXT_INVALID_FONT_HANDLE;
    int32_t size_26_6 = style_word & TETRA_SURFACE_V2_STYLE_SIZE_MASK;
    int32_t direction = (style_word >> TETRA_SURFACE_V2_STYLE_DIRECTION_SHIFT) & 3;
    if (size_26_6 <= 0 || size_26_6 > 1024 * 64) return TETRA_SURFACE_V2_TEXT_INVALID_ARGUMENT;
    if (direction > 2) return TETRA_SURFACE_V2_TEXT_INVALID_DIRECTION;
    if (!tetra_surface_v2_valid_utf8(text_bytes, text_len)) return TETRA_SURFACE_V2_TEXT_INVALID_UTF8;

    hb_buffer_clear_contents(registered->hb_buffer);
    hb_font_set_scale(registered->hb_font, size_26_6, size_26_6);
    hb_buffer_set_cluster_level(registered->hb_buffer, HB_BUFFER_CLUSTER_LEVEL_MONOTONE_GRAPHEMES);
    hb_buffer_add_utf8(registered->hb_buffer, (const char *)text_bytes, text_len, 0, text_len);
    if (direction == 1) hb_buffer_set_direction(registered->hb_buffer, HB_DIRECTION_LTR);
    else if (direction == 2) hb_buffer_set_direction(registered->hb_buffer, HB_DIRECTION_RTL);
    hb_buffer_guess_segment_properties(registered->hb_buffer);
    hb_segment_properties_t properties;
    hb_buffer_get_segment_properties(registered->hb_buffer, &properties);
    if (registered->hb_shape_plan == NULL ||
        !hb_segment_properties_equal(&registered->hb_shape_properties, &properties)) {
        if (registered->hb_shape_plan != NULL) hb_shape_plan_destroy(registered->hb_shape_plan);
        registered->hb_shape_plan = hb_shape_plan_create_cached(
            registered->hb_face, &properties, NULL, 0, NULL
        );
        registered->hb_shape_properties = properties;
    }
    if (registered->hb_shape_plan == NULL ||
        !hb_shape_plan_execute(registered->hb_shape_plan, registered->hb_font,
                               registered->hb_buffer, NULL, 0)) {
        return TETRA_SURFACE_V2_TEXT_BACKEND_FAILURE;
    }

    unsigned int glyph_count = 0;
    hb_glyph_info_t *infos = hb_buffer_get_glyph_infos(registered->hb_buffer, &glyph_count);
    hb_glyph_position_t *positions = hb_buffer_get_glyph_positions(registered->hb_buffer, &glyph_count);
    if ((glyph_count > 0 && (infos == NULL || positions == NULL)) || glyph_count > 0x15555555u) {
        return TETRA_SURFACE_V2_TEXT_BACKEND_FAILURE;
    }
    int32_t required = (int32_t)glyph_count * TETRA_SURFACE_V2_GLYPH_WORDS;
    *out_required_words = required;
    if (required > out_capacity_words) {
        return TETRA_SURFACE_V2_TEXT_INSUFFICIENT_CAPACITY;
    }
    for (unsigned int index = 0; index < glyph_count; ++index) {
        int32_t *out = out_words + index * TETRA_SURFACE_V2_GLYPH_WORDS;
        out[0] = (int32_t)infos[index].codepoint;
        out[1] = (int32_t)infos[index].cluster;
        out[2] = (int32_t)positions[index].x_advance;
        out[3] = (int32_t)positions[index].y_advance;
        out[4] = (int32_t)positions[index].x_offset;
        out[5] = (int32_t)positions[index].y_offset;
    }
    return TETRA_SURFACE_V2_TEXT_OK;
}

int32_t __tetra_surface_v2_raster_glyph(
    int32_t font_handle,
    int32_t glyph_id,
    int32_t size_26_6,
    uint8_t *out_pixels,
    int32_t out_pixel_capacity,
    int32_t *out_metrics,
    int32_t out_metric_capacity,
    int32_t *out_required_bytes
) {
    if (out_metrics == NULL || out_required_bytes == NULL || glyph_id < 0 ||
        size_26_6 <= 0 || size_26_6 > 1024 * 64 || out_pixel_capacity < 0 ||
        out_metric_capacity < TETRA_SURFACE_V2_METRIC_WORDS ||
        (out_pixel_capacity > 0 && out_pixels == NULL)) {
        return TETRA_SURFACE_V2_TEXT_INVALID_ARGUMENT;
    }
    tetra_surface_v2_font_slot *registered = tetra_surface_v2_font_from_handle(font_handle);
    if (registered == NULL) return TETRA_SURFACE_V2_TEXT_INVALID_FONT_HANDLE;

    FT_Face face = registered->ft_face;
    if (FT_Set_Char_Size(face, 0, size_26_6, 72, 72) != 0 ||
        FT_Load_Glyph(face, (FT_UInt)glyph_id, FT_LOAD_DEFAULT | FT_LOAD_TARGET_NORMAL) != 0 ||
        FT_Render_Glyph(face->glyph, FT_RENDER_MODE_NORMAL) != 0) {
        return TETRA_SURFACE_V2_TEXT_BACKEND_FAILURE;
    }
    FT_Bitmap *bitmap = &face->glyph->bitmap;
    int32_t pitch = bitmap->pitch < 0 ? -bitmap->pitch : bitmap->pitch;
    if (bitmap->pixel_mode != FT_PIXEL_MODE_GRAY || bitmap->width > 32768u ||
        bitmap->rows > 32768u || pitch < 0 ||
        (bitmap->rows != 0 && pitch > 0x7fffffff / (int32_t)bitmap->rows)) {
        return TETRA_SURFACE_V2_TEXT_BACKEND_FAILURE;
    }
    int32_t required = pitch * (int32_t)bitmap->rows;
    *out_required_bytes = required;
    out_metrics[0] = (int32_t)bitmap->width;
    out_metrics[1] = (int32_t)bitmap->rows;
    out_metrics[2] = pitch;
    out_metrics[3] = face->glyph->bitmap_left;
    out_metrics[4] = face->glyph->bitmap_top;
    out_metrics[5] = (int32_t)face->glyph->advance.x;
    out_metrics[6] = (int32_t)face->glyph->advance.y;
    out_metrics[7] = required;
    if (required > out_pixel_capacity) {
        return TETRA_SURFACE_V2_TEXT_INSUFFICIENT_CAPACITY;
    }
    for (int32_t row = 0; row < (int32_t)bitmap->rows; ++row) {
        int32_t source_row = bitmap->pitch < 0 ? (int32_t)bitmap->rows - 1 - row : row;
        const uint8_t *source = bitmap->buffer + source_row * pitch;
        uint8_t *target = out_pixels + row * pitch;
        for (int32_t column = 0; column < pitch; ++column) target[column] = source[column];
    }
    return TETRA_SURFACE_V2_TEXT_OK;
}
