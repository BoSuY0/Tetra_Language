#ifndef TETRA_SHADER_RUNTIME_H
#define TETRA_SHADER_RUNTIME_H

#include <float.h>
#include <math.h>
#include <stdbool.h>
#include <stddef.h>
#include <stdint.h>
#include <string.h>

_Static_assert(sizeof(float) == 4 && FLT_RADIX == 2 && FLT_MANT_DIG == 24 && FLT_MAX_EXP == 128,
               "Tetra shaders require IEEE binary32 floats");

typedef struct { float lane[2]; } tetra_shader_vec2;
typedef struct { float lane[3]; } tetra_shader_vec3;
typedef struct { float lane[4]; } tetra_shader_vec4;
typedef struct { uint32_t lane[3]; } tetra_shader_uvec3;
typedef struct { float lane[16]; } tetra_shader_mat4;

typedef struct {
    const float *pixels;  /* Linear RGBA32F. */
    size_t count, stride; /* Both in floats. */
    uint32_t width, height;
} tetra_shader_texture;

typedef struct {
    float *pixels;
    size_t count, stride;
    uint32_t width, height;
} tetra_shader_frame;

typedef struct {
    const void *data;
    size_t size, stride; /* Both in bytes. */
} tetra_shader_varyings;

typedef enum { TETRA_SHADER_NEAREST, TETRA_SHADER_LINEAR } tetra_shader_filter;

typedef struct {
    void *data;
    size_t size;
    tetra_shader_texture texture;
    tetra_shader_filter filter;
} tetra_shader_binding;

typedef struct {
    const tetra_shader_binding *bindings; /* In RenderIR binding order. */
    size_t count;
    const void *push;
    size_t push_size;
} tetra_shader_resources;

static inline bool tetra_shader_span(
    uint32_t width, uint32_t height, size_t stride, size_t size, size_t lanes
) {
    if (width == 0 || height == 0 || lanes == 0 || width > SIZE_MAX / lanes) return false;
    size_t row = (size_t)width * lanes;
    return stride >= row && size >= row && (height - 1) <= (size - row) / stride;
}

static inline bool tetra_shader_valid_texture(const tetra_shader_texture *t) {
    return t->pixels && tetra_shader_span(t->width, t->height, t->stride, t->count, 4);
}

static inline int32_t tetra_shader_signed(uint32_t x) {
    return x <= INT32_MAX ? (int32_t)x : -(int32_t)(UINT32_MAX - x) - 1;
}

static inline int32_t tetra_shader_idiv(int32_t a, int32_t b) {
    if (b == 0) return 0;
    if (a == INT32_MIN && b == -1) return INT32_MIN;
    return a / b;
}

static inline int32_t tetra_shader_irem(int32_t a, int32_t b) {
    if (b == 0 || (a == INT32_MIN && b == -1)) return 0;
    return a % b;
}

static inline float tetra_shader_mix(float a, float b, float t) {
    return a * (1.0f - t) + b * t;
}

static inline float tetra_shader_smooth(float a, float b, float x) {
    float t = fminf(fmaxf((x - a) / (b - a), 0.0f), 1.0f);
    return t * t * (3.0f - 2.0f * t);
}

static inline size_t tetra_shader_texel(int64_t i, uint32_t size) {
    if (i < 0) return 0;
    return (uint64_t)i < size ? (size_t)i : size - 1;
}

static inline const float *tetra_shader_pixel(const tetra_shader_texture *t, int64_t x, int64_t y) {
    return t->pixels + tetra_shader_texel(y, t->height) * t->stride +
           tetra_shader_texel(x, t->width) * 4;
}

static inline tetra_shader_vec4 tetra_shader_sample(
    const tetra_shader_binding *image, const tetra_shader_binding *sampler, tetra_shader_vec2 uv
) {
    const tetra_shader_texture *t = &image->texture;
    float x = fminf(fmaxf(uv.lane[0], 0.0f), 1.0f) * (float)t->width;
    float y = fminf(fmaxf(uv.lane[1], 0.0f), 1.0f) * (float)t->height;
    tetra_shader_vec4 out;
    if (sampler->filter == TETRA_SHADER_NEAREST) {
        memcpy(out.lane, tetra_shader_pixel(t, (int64_t)floorf(x), (int64_t)floorf(y)),
               sizeof out.lane);
        return out;
    }
    x -= 0.5f;
    y -= 0.5f;
    float x0 = floorf(x), y0 = floorf(y);
    const float *a = tetra_shader_pixel(t, (int64_t)x0, (int64_t)y0);
    const float *b = tetra_shader_pixel(t, (int64_t)x0 + 1, (int64_t)y0);
    const float *c = tetra_shader_pixel(t, (int64_t)x0, (int64_t)y0 + 1);
    const float *d = tetra_shader_pixel(t, (int64_t)x0 + 1, (int64_t)y0 + 1);
    for (unsigned i = 0; i < 4; ++i) {
        out.lane[i] = tetra_shader_mix(tetra_shader_mix(a[i], b[i], x - x0),
                                      tetra_shader_mix(c[i], d[i], x - x0), y - y0);
    }
    return out;
}
#endif
