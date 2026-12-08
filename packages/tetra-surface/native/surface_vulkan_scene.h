#ifndef TETRA_SURFACE_VULKAN_SCENE_H
#define TETRA_SURFACE_VULKAN_SCENE_H

#include <stdint.h>

enum {
    TETRA_OK = 0,
    TETRA_INVALID = 2,
    TETRA_STATE = 6,
    TETRA_UNSUPPORTED = 8,
    SURFACE_SCENE_MAX_AXIS = 4096,
    SURFACE_SCENE_MAX_WORDS = 3 + 1024 * 11 + 65536,
};

typedef struct {
    uint32_t width, height, mode;
    uint32_t pixel_count, header_words, command_count, resource_words, large_shadow_count;
    uint64_t byte_count;
    uint32_t phase[25];
} SurfaceScene;

// Validate the complete scene before binding it to a shader or allocating a GPU buffer.
// A caller with no previous frame supplies no damage words and renders the full scene.
static int32_t prepare_scene(const int32_t *spec, int32_t spec_capacity, uint32_t mode,
                             const int32_t *words, int32_t capacity, SurfaceScene *scene) {
    if (!spec || (mode != 1u && mode != 2u)) return TETRA_INVALID;
    if ((mode == 1u && spec_capacity < 7) || (mode == 2u && spec_capacity < 3))
        return TETRA_INVALID;
    int32_t width = spec[0], height = spec[1];
    if (width <= 0 || height <= 0 || width > SURFACE_SCENE_MAX_AXIS ||
        height > SURFACE_SCENE_MAX_AXIS)
        return TETRA_INVALID;
    uint32_t dispatch_left = 0u, dispatch_top = 0u, dispatch_right = (uint32_t)width,
             dispatch_bottom = (uint32_t)height;
    uint32_t damage_tile_size = 0u, damage_tile_columns = 0u, damage_mask[16] = {0u};
    if (capacity >= 4 && words[3] == 2) {
        if (words[1] < 0 || words[2] < 0) return TETRA_INVALID;
        dispatch_left = (uint32_t)words[1] % 8192u;
        dispatch_top = (uint32_t)words[1] / 8192u;
        dispatch_right = (uint32_t)words[2] % 8192u;
        dispatch_bottom = (uint32_t)words[2] / 8192u;
        if (dispatch_left >= dispatch_right || dispatch_top >= dispatch_bottom ||
            dispatch_right > (uint32_t)width || dispatch_bottom > (uint32_t)height)
            return TETRA_INVALID;
    } else if (capacity >= 6 && words[3] == 3) {
        if (words[4] <= 0 || words[4] > 10 || words[5] <= 0 || words[5] > 4096 ||
            capacity < 6 + words[4] * 2)
            return TETRA_INVALID;
        uint32_t damage_tile_count = (uint32_t)words[4];
        damage_tile_size = (uint32_t)words[5];
        damage_tile_columns = ((uint32_t)width + damage_tile_size - 1u) / damage_tile_size;
        uint32_t damage_tile_rows = ((uint32_t)height + damage_tile_size - 1u) / damage_tile_size;
        if (damage_tile_columns == 0u || damage_tile_columns * damage_tile_rows > 256u)
            return TETRA_INVALID;
        dispatch_left = (uint32_t)width;
        dispatch_top = (uint32_t)height;
        dispatch_right = 0u;
        dispatch_bottom = 0u;
        for (uint32_t tile_index = 0u; tile_index < damage_tile_count; tile_index++) {
            int32_t tile_x = words[6u + tile_index * 2u], tile_y = words[7u + tile_index * 2u];
            if (tile_x < 0 || tile_y < 0 || (uint32_t)tile_x >= damage_tile_columns ||
                (uint32_t)tile_y >= damage_tile_rows)
                return TETRA_INVALID;
            uint32_t tile_left = (uint32_t)tile_x * damage_tile_size;
            uint32_t tile_top = (uint32_t)tile_y * damage_tile_size;
            if (tile_left >= (uint32_t)width || tile_top >= (uint32_t)height) return TETRA_INVALID;
            uint32_t tile_right = tile_left + damage_tile_size;
            uint32_t tile_bottom = tile_top + damage_tile_size;
            if (tile_right > (uint32_t)width) tile_right = (uint32_t)width;
            if (tile_bottom > (uint32_t)height) tile_bottom = (uint32_t)height;
            if (tile_left < dispatch_left) dispatch_left = tile_left;
            if (tile_top < dispatch_top) dispatch_top = tile_top;
            if (tile_right > dispatch_right) dispatch_right = tile_right;
            if (tile_bottom > dispatch_bottom) dispatch_bottom = tile_bottom;
            uint32_t linear_tile = (uint32_t)tile_y * damage_tile_columns + (uint32_t)tile_x;
            damage_mask[linear_tile / 16u] |= 1u << (linear_tile % 16u);
        }
    } else if (capacity >= 7 && words[3] == 4) {
        if (words[4] <= 0 || words[4] > 4096 || words[5] <= 0 || words[6] <= 0 || words[6] > 16 ||
            capacity < 7 + words[6])
            return TETRA_INVALID;
        damage_tile_size = (uint32_t)words[4];
        damage_tile_columns = (uint32_t)words[5];
        uint32_t mask_words = (uint32_t)words[6];
        uint32_t expected_columns = ((uint32_t)width + damage_tile_size - 1u) / damage_tile_size;
        uint32_t damage_tile_rows = ((uint32_t)height + damage_tile_size - 1u) / damage_tile_size;
        if (damage_tile_columns != expected_columns ||
            damage_tile_columns * damage_tile_rows > mask_words * 16u)
            return TETRA_INVALID;
        dispatch_left = (uint32_t)width;
        dispatch_top = (uint32_t)height;
        dispatch_right = 0u;
        dispatch_bottom = 0u;
        for (uint32_t mask_word = 0u; mask_word < mask_words; mask_word++) {
            if (words[7u + mask_word] < 0 || words[7u + mask_word] > 65535) return TETRA_INVALID;
            damage_mask[mask_word] = (uint32_t)words[7u + mask_word];
        }
        for (uint32_t linear_tile = 0u; linear_tile < damage_tile_columns * damage_tile_rows;
             linear_tile++) {
            if (((damage_mask[linear_tile / 16u] >> (linear_tile % 16u)) & 1u) == 0u) continue;
            uint32_t tile_x = linear_tile % damage_tile_columns;
            uint32_t tile_y = linear_tile / damage_tile_columns;
            uint32_t tile_left = tile_x * damage_tile_size;
            uint32_t tile_top = tile_y * damage_tile_size;
            uint32_t tile_right = tile_left + damage_tile_size;
            uint32_t tile_bottom = tile_top + damage_tile_size;
            if (tile_right > (uint32_t)width) tile_right = (uint32_t)width;
            if (tile_bottom > (uint32_t)height) tile_bottom = (uint32_t)height;
            if (tile_left < dispatch_left) dispatch_left = tile_left;
            if (tile_top < dispatch_top) dispatch_top = tile_top;
            if (tile_right > dispatch_right) dispatch_right = tile_right;
            if (tile_bottom > dispatch_bottom) dispatch_bottom = tile_bottom;
        }
        if (dispatch_left >= dispatch_right || dispatch_top >= dispatch_bottom)
            return TETRA_INVALID;
    }
    uint32_t command_count = mode == 1u ? 1u : (uint32_t)spec[2];
    if (mode == 2u &&
        (spec[2] < 0 || command_count > 1024u || spec_capacity < 3 + (int32_t)command_count * 11))
        return TETRA_INVALID;
    uint32_t resource_words = 0u;
    uint32_t large_shadow_count = 0u;
    uint32_t opacity_depth = 0u;
    uint32_t scope_depth = 0u;
    uint32_t affine_scope_depth = 0u;
    uint32_t scale_transform_seen = 0u;
    uint32_t affine_transform_seen = 0u;
    for (uint32_t command = 0; command < command_count; command++) {
        uint32_t base = mode == 1u ? 2u : 3u + command * 11u;
        uint32_t rect_base = mode == 1u ? base : base + 1u;
        int32_t opcode = mode == 1u ? 1 : spec[base];
        if (opcode < 1 || opcode > 19) return TETRA_INVALID;
        if (affine_scope_depth != 0u && opcode != 2 && opcode != 3 && opcode != 4 && opcode != 7 &&
            opcode != 8 && opcode != 9 && opcode != 10 && opcode != 11 && opcode != 12 &&
            opcode != 13 && opcode != 14 && opcode != 17 && opcode != 19)
            return TETRA_INVALID;
        if ((opcode == 3 || opcode == 4) && opacity_depth != 0u) return TETRA_INVALID;
        if (opcode == 3) {
            if (scope_depth >= 8u) return TETRA_INVALID;
            scope_depth++;
        } else if (opcode == 4) {
            if (scope_depth == 0u) return TETRA_INVALID;
            if (affine_scope_depth == scope_depth) affine_scope_depth = 0u;
            scope_depth--;
        }
        if (opcode == 15) {
            if (spec[base + 1u] < 0 || spec[base + 1u] > 255 || spec[base + 2u] != 0 ||
                spec[base + 3u] != 0 || spec[base + 4u] != 0 || spec[base + 5u] != 0 ||
                spec[base + 6u] != 0 || spec[base + 7u] != 0 || spec[base + 8u] != 0 ||
                spec[base + 9u] != 0 || spec[base + 10u] != 0 || opacity_depth >= 8u)
                return TETRA_INVALID;
            opacity_depth++;
        } else if (opcode == 16) {
            if (spec[base + 1u] != 0 || spec[base + 2u] != 0 || spec[base + 3u] != 0 ||
                spec[base + 4u] != 0 || spec[base + 5u] != 0 || spec[base + 6u] != 0 ||
                spec[base + 7u] != 0 || spec[base + 8u] != 0 || spec[base + 9u] != 0 ||
                spec[base + 10u] != 0 || opacity_depth == 0u)
                return TETRA_INVALID;
            opacity_depth--;
        } else if (opcode == 17) {
            int32_t shadow_x = spec[base + 1u], shadow_y = spec[base + 2u],
                    shadow_width = spec[base + 3u], shadow_height = spec[base + 4u];
            int32_t shadow_blur_opacity = spec[base + 10u];
            int32_t shadow_blur_radius = shadow_blur_opacity / 256;
            int32_t shadow_opacity = shadow_blur_opacity % 256;
            if (shadow_x < -1048576 || shadow_x > 1048576 || shadow_y < -1048576 ||
                shadow_y > 1048576 || shadow_width <= 0 || shadow_width > 1048576 ||
                shadow_height <= 0 || shadow_height > 1048576 || spec[base + 6u] < -1048576 ||
                spec[base + 6u] > 1048576 || spec[base + 7u] < -1048576 ||
                spec[base + 7u] > 1048576 || spec[base + 8u] < 0 || spec[base + 8u] > 262144 ||
                spec[base + 9u] < 0 || spec[base + 9u] > 268435455 || shadow_blur_opacity < 0 ||
                shadow_blur_radius > 64 || shadow_opacity < 0 || shadow_opacity > 255 ||
                (affine_scope_depth != 0u && shadow_blur_radius > 0))
                return TETRA_INVALID;
            if (shadow_blur_radius > 10 && ++large_shadow_count > 4u) return TETRA_INVALID;
        } else if (opcode == 18) {
            int32_t a = spec[base + 1u], b = spec[base + 2u], c = spec[base + 3u],
                    d = spec[base + 4u];
            int64_t scaled_a = a / 256, scaled_b = b / 256, scaled_c = c / 256, scaled_d = d / 256;
            int64_t determinant = scaled_a * scaled_d - scaled_b * scaled_c;
            if ((b == 0 && c == 0) || a < -131072 || a > 131072 || b < -131072 || b > 131072 ||
                c < -131072 || c > 131072 || d < -131072 || d > 131072 || determinant == 0 ||
                spec[base + 5u] < -1048576 || spec[base + 5u] > 1048576 ||
                spec[base + 6u] < -1048576 || spec[base + 6u] > 1048576 || spec[base + 7u] != 0 ||
                spec[base + 8u] != 0 || spec[base + 9u] != 0 || spec[base + 10u] != 0 ||
                affine_transform_seen != 0u || scale_transform_seen != 0u || scope_depth == 0u ||
                affine_scope_depth != 0u)
                return TETRA_INVALID;
            affine_transform_seen = 1u;
            affine_scope_depth = scope_depth;
        } else if (opcode == 19) {
            int32_t chunk_x = spec[base + 1u], chunk_y = spec[base + 2u],
                    chunk_width = spec[base + 3u], chunk_height = spec[base + 4u];
            int32_t chunk_end_value = spec[base + 9u];
            if (chunk_x < 0 || chunk_y < 0 || chunk_width < 0 || chunk_width > width ||
                chunk_height < 0 || chunk_height > height || chunk_x > width - chunk_width ||
                chunk_y > height - chunk_height || spec[base + 5u] != 0 || spec[base + 6u] != 0 ||
                spec[base + 7u] != 0 || spec[base + 8u] != 0 ||
                chunk_end_value <= (int32_t)command || chunk_end_value >= (int32_t)command_count ||
                chunk_end_value - (int32_t)command > 8 || spec[base + 10u] != 1)
                return TETRA_INVALID;
            int32_t union_left = width, union_top = height, union_right = 0, union_bottom = 0;
            for (uint32_t glyph_command = command + 1u; glyph_command <= (uint32_t)chunk_end_value;
                 glyph_command++) {
                uint32_t glyph_base = 3u + glyph_command * 11u;
                int32_t glyph_x = spec[glyph_base + 1u], glyph_y = spec[glyph_base + 2u],
                        glyph_width = spec[glyph_base + 3u], glyph_height = spec[glyph_base + 4u];
                if (spec[glyph_base] != 14 || glyph_x < -1048576 || glyph_x > 1048576 ||
                    glyph_y < -1048576 || glyph_y > 1048576 || glyph_width < 0 ||
                    glyph_width > 32768 || glyph_height < 0 || glyph_height > 32768)
                    return TETRA_INVALID;
                int32_t glyph_left = glyph_x < 0 ? 0 : glyph_x;
                int32_t glyph_top = glyph_y < 0 ? 0 : glyph_y;
                int32_t glyph_right = glyph_x + glyph_width;
                int32_t glyph_bottom = glyph_y + glyph_height;
                if (glyph_right > width) glyph_right = width;
                if (glyph_bottom > height) glyph_bottom = height;
                if (glyph_left < glyph_right && glyph_top < glyph_bottom) {
                    if (glyph_left < union_left) union_left = glyph_left;
                    if (glyph_top < union_top) union_top = glyph_top;
                    if (glyph_right > union_right) union_right = glyph_right;
                    if (glyph_bottom > union_bottom) union_bottom = glyph_bottom;
                }
            }
            if (union_left < union_right && union_top < union_bottom) {
                if (chunk_x != union_left || chunk_y != union_top ||
                    chunk_width != union_right - union_left ||
                    chunk_height != union_bottom - union_top)
                    return TETRA_INVALID;
            } else if (chunk_x != 0 || chunk_y != 0 || chunk_width != 0 || chunk_height != 0) {
                return TETRA_INVALID;
            }
        } else if (opcode <= 2 || opcode == 6 || opcode == 7) {
            int32_t rect_x = spec[rect_base], rect_y = spec[rect_base + 1u],
                    rect_width = spec[rect_base + 2u], rect_height = spec[rect_base + 3u];
            if (rect_width < 0 || rect_height < 0 || rect_x < -1048576 || rect_x > 1048576 ||
                rect_y < -1048576 || rect_y > 1048576 || rect_width > 1048576 ||
                rect_height > 1048576)
                return TETRA_INVALID;
            if (mode == 2u && opcode <= 2 &&
                (spec[base + 6u] != 0 || spec[base + 7u] != 0 || spec[base + 8u] != 0 ||
                 spec[base + 9u] != 0))
                return TETRA_INVALID;
            if ((opcode == 6 || opcode == 7) &&
                (spec[base + 6u] < 0 || spec[base + 6u] > 4096 || spec[base + 7u] < 0 ||
                 spec[base + 7u] > 4096 || spec[base + 8u] < 0 || spec[base + 8u] > 4096 ||
                 spec[base + 9u] < 0 || spec[base + 9u] > 4096))
                return TETRA_INVALID;
            if (opcode == 6 && ((uint32_t)spec[base + 5u] >> 24u) != 255u) return TETRA_INVALID;
            if (opcode == 7 && spec[base + 5u] != 0) return TETRA_INVALID;
        } else if (opcode == 3 && spec[base + 10u] == 1) {
            uint32_t matching_restore = (uint32_t)spec[base + 9u];
            uint32_t jump_depth = 1u;
            uint32_t jump_large_shadows = 0u;
            if (spec[base + 1u] < 0 || spec[base + 2u] < 0 || spec[base + 3u] <= 0 ||
                spec[base + 4u] <= 0 || spec[base + 1u] > width - spec[base + 3u] ||
                spec[base + 2u] > height - spec[base + 4u] || spec[base + 5u] != 0 ||
                spec[base + 6u] != 0 || spec[base + 7u] != 0 || spec[base + 8u] < 0 ||
                spec[base + 8u] > 4 || spec[base + 9u] <= (int32_t)command ||
                matching_restore >= command_count)
                return TETRA_INVALID;
            for (uint32_t jump = command + 1u; jump <= matching_restore; jump++) {
                uint32_t jump_base = 3u + jump * 11u;
                int32_t jump_opcode = spec[jump_base];
                if (jump_opcode == 3)
                    jump_depth++;
                else if (jump_opcode == 4) {
                    if (jump_depth == 0u) return TETRA_INVALID;
                    jump_depth--;
                    if (jump_depth == 0u && jump != matching_restore) return TETRA_INVALID;
                } else if (jump_opcode == 17 && spec[jump_base + 10u] / 256 > 10) {
                    jump_large_shadows++;
                }
            }
            if (jump_depth != 0u || spec[3u + matching_restore * 11u] != 4 ||
                jump_large_shadows != (uint32_t)spec[base + 8u])
                return TETRA_INVALID;
        } else if (opcode <= 4 &&
                   (spec[rect_base] != 0 || spec[rect_base + 1u] != 0 ||
                    spec[rect_base + 2u] != 0 || spec[rect_base + 3u] != 0 ||
                    spec[rect_base + 4u] != 0 || spec[base + 6u] != 0 || spec[base + 7u] != 0 ||
                    spec[base + 8u] != 0 || spec[base + 9u] != 0 || spec[base + 10u] != 0)) {
            return TETRA_INVALID;
        } else if (opcode == 5) {
            if (spec[base + 1u] < -1048576 || spec[base + 1u] > 1048576 ||
                spec[base + 2u] < -1048576 || spec[base + 2u] > 1048576 || spec[base + 3u] < 1 ||
                spec[base + 3u] > 8 || spec[base + 4u] < 1 || spec[base + 4u] > 8 ||
                spec[base + 5u] != 0 || spec[base + 6u] != 0 || spec[base + 7u] != 0 ||
                spec[base + 8u] != 0 || spec[base + 9u] != 0 || spec[base + 10u] != 0 ||
                ((spec[base + 3u] != 1 || spec[base + 4u] != 1) && scale_transform_seen != 0u))
                return TETRA_INVALID;
            if (spec[base + 3u] != 1 || spec[base + 4u] != 1) scale_transform_seen = 1u;
        } else if (opcode == 8) {
            int32_t rect_x = spec[base + 1u], rect_y = spec[base + 2u],
                    rect_width = spec[base + 3u], rect_height = spec[base + 4u];
            int32_t x0 = spec[base + 5u], y0 = spec[base + 6u], x1 = spec[base + 7u],
                    y1 = spec[base + 8u];
            if (rect_x < -1048576 || rect_x > 1048576 || rect_y < -1048576 || rect_y > 1048576 ||
                rect_width < 0 || rect_width > 1048576 || rect_height < 0 ||
                rect_height > 1048576 || x0 < -1048576 || x0 > 1048576 || x1 < -1048576 ||
                x1 > 1048576 || y0 != y1 || x1 <= x0 ||
                ((uint32_t)spec[base + 9u] & 255u) != 255u ||
                ((uint32_t)spec[base + 10u] & 255u) != 255u)
                return TETRA_INVALID;
        } else if (opcode == 9) {
            if (spec[base + 1u] < -1048576 || spec[base + 1u] > 1048576 ||
                spec[base + 2u] < -1048576 || spec[base + 2u] > 1048576 || spec[base + 3u] < 0 ||
                spec[base + 3u] > 1048576 || spec[base + 4u] < 0 || spec[base + 4u] > 1048576 ||
                spec[base + 6u] < 0 || spec[base + 6u] > 4096 || spec[base + 7u] < 0 ||
                spec[base + 7u] > 4096 || spec[base + 8u] < 0 || spec[base + 8u] > 4096 ||
                spec[base + 9u] < 0 || spec[base + 9u] > 4096 || spec[base + 10u] < 0 ||
                spec[base + 10u] > 4096)
                return TETRA_INVALID;
        } else if (opcode == 10) {
            int32_t path_x = spec[base + 1u], path_y = spec[base + 2u],
                    path_width = spec[base + 3u], path_height = spec[base + 4u];
            int32_t resource_offset = spec[base + 7u], resource_count = spec[base + 8u];
            if (path_x < -1048576 || path_x > 1048576 || path_y < -1048576 || path_y > 1048576 ||
                path_width <= 0 || path_width > 1048576 || path_height <= 0 ||
                path_height > 1048576 || ((uint32_t)spec[base + 5u] >> 24u) != 255u)
                return TETRA_INVALID;
            if (resource_count == 0) {
                if (affine_scope_depth == 0u || spec[base + 6u] < 0 || spec[base + 6u] > 4096 ||
                    spec[base + 7u] < 0 || spec[base + 7u] > 4096 || spec[base + 9u] < 0 ||
                    spec[base + 9u] > 4096 || spec[base + 10u] < 0 || spec[base + 10u] > 4096)
                    return TETRA_INVALID;
            } else {
                if (spec[base + 6u] < 1 || spec[base + 6u] > 2 || resource_offset < 0 ||
                    resource_count < 8 || resource_count > 1024 || spec[base + 9u] != 0 ||
                    spec[base + 10u] != 0)
                    return TETRA_INVALID;
                if ((uint32_t)resource_offset > 65536u - (uint32_t)resource_count)
                    return TETRA_INVALID;
                uint32_t resource_end = (uint32_t)resource_offset + (uint32_t)resource_count;
                if (resource_end > resource_words) resource_words = resource_end;
            }
        } else if (opcode == 11) {
            int32_t path_x = spec[base + 1u], path_y = spec[base + 2u],
                    path_width = spec[base + 3u], path_height = spec[base + 4u];
            int32_t resource_offset = spec[base + 7u], resource_count = spec[base + 8u];
            if (path_x < -1048576 || path_x > 1048576 || path_y < -1048576 || path_y > 1048576 ||
                path_width <= 0 || path_width > 1048576 || path_height <= 0 ||
                path_height > 1048576 || ((uint32_t)spec[base + 5u] >> 24u) != 255u ||
                spec[base + 6u] <= 0 || spec[base + 6u] > 65536 || resource_offset < 0 ||
                resource_count < 8 || resource_count > 1024 || spec[base + 9u] != 0 ||
                spec[base + 10u] != 0)
                return TETRA_INVALID;
            if ((uint32_t)resource_offset > 65536u - (uint32_t)resource_count) return TETRA_INVALID;
            uint32_t resource_end = (uint32_t)resource_offset + (uint32_t)resource_count;
            if (resource_end > resource_words) resource_words = resource_end;
        } else if (opcode == 12) {
            int32_t path_x = spec[base + 1u], path_y = spec[base + 2u],
                    path_width = spec[base + 3u], path_height = spec[base + 4u];
            int32_t resource_offset = spec[base + 7u], resource_count = spec[base + 8u];
            if (path_x < -1048576 || path_x > 1048576 || path_y < -1048576 || path_y > 1048576 ||
                path_width <= 0 || path_width > 1048576 || path_height <= 0 ||
                path_height > 1048576 || spec[base + 6u] < 1 || spec[base + 6u] > 2 ||
                resource_offset < 0 || resource_count < 8 || resource_count > 1024 ||
                spec[base + 9u] != 0 || spec[base + 10u] != 0)
                return TETRA_INVALID;
            if ((uint32_t)resource_offset > 65536u - (uint32_t)resource_count) return TETRA_INVALID;
            uint32_t resource_end = (uint32_t)resource_offset + (uint32_t)resource_count;
            if (resource_end > resource_words) resource_words = resource_end;
        } else if (opcode == 13) {
            int32_t image_x = spec[base + 1u], image_y = spec[base + 2u],
                    image_width = spec[base + 3u], image_height = spec[base + 4u];
            int32_t resource_offset = spec[base + 5u], resource_count = spec[base + 6u];
            if (image_x < -1048576 || image_x > 1048576 || image_y < -1048576 ||
                image_y > 1048576 || image_width <= 0 || image_width > 1048576 ||
                image_height <= 0 || image_height > 1048576 || resource_offset < 0 ||
                resource_count < 6 || resource_count > 1024 || spec[base + 7u] <= 0 ||
                spec[base + 7u] > 32768 || spec[base + 8u] <= 0 || spec[base + 8u] > 32768 ||
                spec[base + 9u] != spec[base + 7u] * 4 || spec[base + 10u] != 0)
                return TETRA_INVALID;
            if ((uint32_t)resource_offset > 65536u - (uint32_t)resource_count) return TETRA_INVALID;
            uint32_t resource_end = (uint32_t)resource_offset + (uint32_t)resource_count;
            if (resource_end > resource_words) resource_words = resource_end;
        } else if (opcode == 14) {
            int32_t glyph_x = spec[base + 1u], glyph_y = spec[base + 2u],
                    glyph_width = spec[base + 3u], glyph_height = spec[base + 4u];
            int32_t resource_offset = spec[base + 6u], resource_count = spec[base + 7u];
            if (glyph_x < -1048576 || glyph_x > 1048576 || glyph_y < -1048576 ||
                glyph_y > 1048576 || glyph_width < 0 || glyph_width > 32768 || glyph_height < 0 ||
                glyph_height > 32768 || resource_offset < 0 || resource_count < 7 ||
                resource_count > 1024 || spec[base + 8u] != glyph_width ||
                spec[base + 9u] != glyph_height || spec[base + 10u] < glyph_width)
                return TETRA_INVALID;
            if ((uint32_t)resource_offset > 65536u - (uint32_t)resource_count) return TETRA_INVALID;
            uint32_t resource_end = (uint32_t)resource_offset + (uint32_t)resource_count;
            if (resource_end > resource_words) resource_words = resource_end;
        }
    }
    if (opacity_depth != 0u || scope_depth != 0u || affine_scope_depth != 0u) return TETRA_INVALID;
    if (mode == 2u && (resource_words > 65536u ||
                       spec_capacity < 3 + (int32_t)(command_count * 11u + resource_words)))
        return TETRA_INVALID;
    if (mode == 2u && resource_words > 0u) {
        uint32_t resource_base = 3u + command_count * 11u;
        for (uint32_t command = 0; command < command_count; command++) {
            uint32_t base = 3u + command * 11u;
            if (spec[base] != 10 && spec[base] != 11 && spec[base] != 12) continue;
            if (spec[base] == 10 && spec[base + 8u] == 0) continue;
            uint32_t blob_count = (uint32_t)spec[base + 8u];
            uint32_t blob_base = resource_base + (uint32_t)spec[base + 7u];
            if (spec[blob_base] != 826429524 || spec[blob_base + 1u] != 1 ||
                spec[blob_base + 4u] <= 0 || spec[blob_base + 5u] <= 0 ||
                spec[blob_base + 6u] <= 0 || spec[blob_base + 6u] > 256 ||
                spec[blob_base + 7u] != (int32_t)blob_count)
                return TETRA_INVALID;
            uint32_t cursor = 8u;
            for (uint32_t path_command = 0; path_command < (uint32_t)spec[blob_base + 6u];
                 path_command++) {
                if (cursor > blob_count - 2u) return TETRA_INVALID;
                int32_t path_opcode = spec[blob_base + cursor];
                int32_t arg_count = spec[blob_base + cursor + 1u];
                if (((path_opcode == 1 || path_opcode == 2) && arg_count != 2) ||
                    (path_opcode == 3 && arg_count != 4) || (path_opcode == 4 && arg_count != 6) ||
                    (path_opcode == 6 && arg_count != 0) ||
                    (path_opcode != 1 && path_opcode != 2 && path_opcode != 3 && path_opcode != 4 &&
                     path_opcode != 6) ||
                    arg_count < 0 || (uint32_t)arg_count > blob_count - cursor - 2u)
                    return TETRA_INVALID;
                cursor += 2u + (uint32_t)arg_count;
            }
            if (cursor != blob_count) return TETRA_INVALID;
        }
        for (uint32_t command = 0; command < command_count; command++) {
            uint32_t base = 3u + command * 11u;
            if (spec[base] != 13) continue;
            uint32_t record_count = (uint32_t)spec[base + 6u];
            uint32_t record_base = resource_base + (uint32_t)spec[base + 5u];
            int32_t source_width = spec[record_base + 1u], source_height = spec[record_base + 2u],
                    source_stride = spec[record_base + 3u], byte_length = spec[record_base + 4u];
            int64_t expected_byte_length = (int64_t)source_stride * (int64_t)source_height;
            if (spec[record_base] != 1229801298 || source_width != spec[base + 7u] ||
                source_height != spec[base + 8u] || source_stride != spec[base + 9u] ||
                source_width <= 0 || source_height <= 0 || source_stride != source_width * 4 ||
                byte_length <= 0 || expected_byte_length != (int64_t)byte_length ||
                (byte_length & 3) != 0 || record_count != 5u + (uint32_t)byte_length / 4u)
                return TETRA_INVALID;
        }
        for (uint32_t command = 0; command < command_count; command++) {
            uint32_t base = 3u + command * 11u;
            if (spec[base] != 14) continue;
            uint32_t record_count = (uint32_t)spec[base + 7u];
            uint32_t record_base = resource_base + (uint32_t)spec[base + 6u];
            int32_t mask_width = spec[record_base + 1u], mask_height = spec[record_base + 2u],
                    mask_stride = spec[record_base + 3u], byte_length = spec[record_base + 6u];
            int64_t expected_byte_length = (int64_t)mask_stride * (int64_t)mask_height;
            if (spec[record_base] != 1196181831 || mask_width != spec[base + 8u] ||
                mask_height != spec[base + 9u] || mask_stride != spec[base + 10u] ||
                mask_width < 0 || mask_height < 0 || mask_stride < mask_width || byte_length < 0 ||
                expected_byte_length < 0 || expected_byte_length > (int64_t)byte_length ||
                record_count != 7u + ((uint32_t)byte_length + 3u) / 4u)
                return TETRA_INVALID;
        }
    }
    int64_t pixel_count_64 = (int64_t)width * (int64_t)height;
    uint32_t pixel_count = (uint32_t)pixel_count_64;
    uint32_t header_words = mode == 1u ? 8u : 4u + command_count * 11u + resource_words;
    uint64_t shadow_scratch_words = (uint64_t)large_shadow_count * pixel_count;
    uint64_t byte_count = ((uint64_t)pixel_count + shadow_scratch_words + header_words) * 4u;
    if (large_shadow_count > 0u && byte_count > 16777216u) return TETRA_UNSUPPORTED;
    if (large_shadow_count > 0u) {
        dispatch_left = 0u;
        dispatch_top = 0u;
        dispatch_right = (uint32_t)width;
        dispatch_bottom = (uint32_t)height;
        damage_tile_size = 0u;
        damage_tile_columns = 0u;
    }

    scene->width = (uint32_t)width;
    scene->height = (uint32_t)height;
    scene->mode = mode;
    scene->pixel_count = pixel_count;
    scene->header_words = header_words;
    scene->command_count = command_count;
    scene->resource_words = resource_words;
    scene->large_shadow_count = large_shadow_count;
    scene->byte_count = byte_count;
    scene->phase[0] = 0;
    scene->phase[1] = 0;
    scene->phase[2] = dispatch_left;
    scene->phase[3] = dispatch_top;
    scene->phase[4] = dispatch_right - dispatch_left;
    scene->phase[5] = dispatch_bottom - dispatch_top;
    scene->phase[6] = damage_tile_size;
    scene->phase[7] = damage_tile_columns;
    for (uint32_t i = 0; i < 16; ++i) scene->phase[8 + i] = damage_mask[i];
    scene->phase[24] = resource_words;
    return TETRA_OK;
}

static void upload_scene(uint32_t *mapped, const int32_t *spec, const SurfaceScene *scene) {
    mapped[0] = scene->mode;
    mapped[1] = scene->width;
    mapped[2] = scene->height;
    if (scene->mode == 1u) {
        for (uint32_t i = 0; i < 5; ++i) mapped[3 + i] = (uint32_t)spec[2 + i];
    } else {
        mapped[3] = scene->command_count;
        for (uint32_t i = 0; i < scene->command_count * 11 + scene->resource_words; ++i) {
            mapped[4 + i] = (uint32_t)spec[3 + i];
        }
    }
}

#endif
