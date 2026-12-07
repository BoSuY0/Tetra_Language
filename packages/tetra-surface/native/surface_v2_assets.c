#include <stddef.h>
#include <stdint.h>
#include <stdlib.h>

#define STBI_NO_STDIO
#define STBI_NO_HDR
#define STBI_NO_LINEAR
#define STBI_NO_GIF
#define STBI_NO_BMP
#define STBI_NO_PSD
#define STBI_NO_TGA
#define STBI_NO_PIC
#define STBI_NO_PNM
#define STBI_NO_THREAD_LOCALS
#define STBI_FAILURE_USERMSG
#define STBI_MAX_DIMENSIONS 32768
#define STB_IMAGE_IMPLEMENTATION
#include "stb_image.h"

#include <webp/decode.h>

enum {
    TETRA_ASSET_OK = 0,
    TETRA_ASSET_INVALID_ARGUMENT = 1,
    TETRA_ASSET_UNSUPPORTED_FORMAT = 2,
    TETRA_ASSET_INVALID_DATA = 3,
    TETRA_ASSET_INSUFFICIENT_CAPACITY = 4,
    TETRA_ASSET_LIMIT_EXCEEDED = 5,
    TETRA_ASSET_BACKEND_FAILURE = 6,
    TETRA_ASSET_PNG = 1,
    TETRA_ASSET_JPEG = 2,
    TETRA_ASSET_WEBP = 3,
    TETRA_ASSET_INFO_WORDS = 6,
    TETRA_ASSET_MAX_INPUT_BYTES = 16 * 1024 * 1024,
    TETRA_ASSET_MAX_DECODED_BYTES = 16 * 1024 * 1024,
};

typedef struct {
    uint32_t state[8];
    uint64_t bits;
    uint8_t block[64];
    uint32_t used;
} tetra_sha256;

static uint32_t tetra_rotr32(uint32_t value, uint32_t count) {
    return (value >> count) | (value << (32U - count));
}

static uint32_t tetra_be32(const uint8_t *bytes) {
    return ((uint32_t)bytes[0] << 24) | ((uint32_t)bytes[1] << 16) |
           ((uint32_t)bytes[2] << 8) | (uint32_t)bytes[3];
}

static void tetra_sha256_block(tetra_sha256 *hash, const uint8_t *block) {
    static const uint32_t constants[64] = {
        0x428a2f98U, 0x71374491U, 0xb5c0fbcfU, 0xe9b5dba5U, 0x3956c25bU, 0x59f111f1U, 0x923f82a4U, 0xab1c5ed5U,
        0xd807aa98U, 0x12835b01U, 0x243185beU, 0x550c7dc3U, 0x72be5d74U, 0x80deb1feU, 0x9bdc06a7U, 0xc19bf174U,
        0xe49b69c1U, 0xefbe4786U, 0x0fc19dc6U, 0x240ca1ccU, 0x2de92c6fU, 0x4a7484aaU, 0x5cb0a9dcU, 0x76f988daU,
        0x983e5152U, 0xa831c66dU, 0xb00327c8U, 0xbf597fc7U, 0xc6e00bf3U, 0xd5a79147U, 0x06ca6351U, 0x14292967U,
        0x27b70a85U, 0x2e1b2138U, 0x4d2c6dfcU, 0x53380d13U, 0x650a7354U, 0x766a0abbU, 0x81c2c92eU, 0x92722c85U,
        0xa2bfe8a1U, 0xa81a664bU, 0xc24b8b70U, 0xc76c51a3U, 0xd192e819U, 0xd6990624U, 0xf40e3585U, 0x106aa070U,
        0x19a4c116U, 0x1e376c08U, 0x2748774cU, 0x34b0bcb5U, 0x391c0cb3U, 0x4ed8aa4aU, 0x5b9cca4fU, 0x682e6ff3U,
        0x748f82eeU, 0x78a5636fU, 0x84c87814U, 0x8cc70208U, 0x90befffaU, 0xa4506cebU, 0xbef9a3f7U, 0xc67178f2U,
    };
    uint32_t words[64];
    for (uint32_t index = 0; index < 16; ++index) words[index] = tetra_be32(block + index * 4U);
    for (uint32_t index = 16; index < 64; ++index) {
        uint32_t left = words[index - 15];
        uint32_t right = words[index - 2];
        uint32_t s0 = tetra_rotr32(left, 7) ^ tetra_rotr32(left, 18) ^ (left >> 3);
        uint32_t s1 = tetra_rotr32(right, 17) ^ tetra_rotr32(right, 19) ^ (right >> 10);
        words[index] = words[index - 16] + s0 + words[index - 7] + s1;
    }
    uint32_t a = hash->state[0], b = hash->state[1], c = hash->state[2], d = hash->state[3];
    uint32_t e = hash->state[4], f = hash->state[5], g = hash->state[6], h = hash->state[7];
    for (uint32_t index = 0; index < 64; ++index) {
        uint32_t s1 = tetra_rotr32(e, 6) ^ tetra_rotr32(e, 11) ^ tetra_rotr32(e, 25);
        uint32_t choose = (e & f) ^ (~e & g);
        uint32_t temp1 = h + s1 + choose + constants[index] + words[index];
        uint32_t s0 = tetra_rotr32(a, 2) ^ tetra_rotr32(a, 13) ^ tetra_rotr32(a, 22);
        uint32_t majority = (a & b) ^ (a & c) ^ (b & c);
        uint32_t temp2 = s0 + majority;
        h = g; g = f; f = e; e = d + temp1; d = c; c = b; b = a; a = temp1 + temp2;
    }
    hash->state[0] += a; hash->state[1] += b; hash->state[2] += c; hash->state[3] += d;
    hash->state[4] += e; hash->state[5] += f; hash->state[6] += g; hash->state[7] += h;
}

static void tetra_sha256_init(tetra_sha256 *hash) {
    static const uint32_t initial[8] = {
        0x6a09e667U, 0xbb67ae85U, 0x3c6ef372U, 0xa54ff53aU,
        0x510e527fU, 0x9b05688cU, 0x1f83d9abU, 0x5be0cd19U,
    };
    for (uint32_t index = 0; index < 8; ++index) hash->state[index] = initial[index];
    hash->bits = 0;
    hash->used = 0;
}

static void tetra_sha256_update(tetra_sha256 *hash, const uint8_t *bytes, uint32_t length) {
    hash->bits += (uint64_t)length * 8U;
    while (length > 0) {
        uint32_t available = 64U - hash->used;
        uint32_t take = length < available ? length : available;
        for (uint32_t index = 0; index < take; ++index) hash->block[hash->used + index] = bytes[index];
        hash->used += take;
        bytes += take;
        length -= take;
        if (hash->used == 64U) {
            tetra_sha256_block(hash, hash->block);
            hash->used = 0;
        }
    }
}

static void tetra_sha256_finish(tetra_sha256 *hash, int32_t *out_words) {
    hash->block[hash->used++] = 0x80;
    if (hash->used > 56U) {
        while (hash->used < 64U) hash->block[hash->used++] = 0;
        tetra_sha256_block(hash, hash->block);
        hash->used = 0;
    }
    while (hash->used < 56U) hash->block[hash->used++] = 0;
    for (uint32_t index = 0; index < 8; ++index) {
        hash->block[56U + index] = (uint8_t)(hash->bits >> (56U - index * 8U));
    }
    tetra_sha256_block(hash, hash->block);
    for (uint32_t index = 0; index < 8; ++index) out_words[index] = (int32_t)hash->state[index];
}

int32_t __tetra_surface_v2_asset_capabilities(void) {
    return 15;
}

int32_t __tetra_surface_v2_asset_sha256(
    const uint8_t *bytes, int32_t length, int32_t *out_words, int32_t out_capacity
) {
    if ((bytes == NULL && length != 0) || length < 0 || length > TETRA_ASSET_MAX_INPUT_BYTES ||
        out_words == NULL || out_capacity < 8) return TETRA_ASSET_INVALID_ARGUMENT;
    tetra_sha256 hash;
    tetra_sha256_init(&hash);
    if (length > 0) tetra_sha256_update(&hash, bytes, (uint32_t)length);
    tetra_sha256_finish(&hash, out_words);
    return TETRA_ASSET_OK;
}

static int tetra_asset_magic_matches(const uint8_t *bytes, int32_t length, int32_t format) {
    if (format == TETRA_ASSET_PNG) {
        static const uint8_t signature[8] = {137, 80, 78, 71, 13, 10, 26, 10};
        if (length < 8) return 0;
        for (int32_t index = 0; index < 8; ++index) if (bytes[index] != signature[index]) return 0;
        return 1;
    }
    if (format == TETRA_ASSET_JPEG) return length >= 3 && bytes[0] == 0xff && bytes[1] == 0xd8 && bytes[2] == 0xff;
    if (format == TETRA_ASSET_WEBP) {
        return length >= 12 && bytes[0] == 'R' && bytes[1] == 'I' && bytes[2] == 'F' && bytes[3] == 'F' &&
               bytes[8] == 'W' && bytes[9] == 'E' && bytes[10] == 'B' && bytes[11] == 'P';
    }
    return 0;
}

static int32_t tetra_asset_probe_internal(
    const uint8_t *bytes, int32_t length, int32_t format,
    int32_t max_input, int32_t max_width, int32_t max_height,
    int32_t max_decoded, int32_t max_millis, int32_t *out_info
) {
    if (bytes == NULL || length <= 0 || max_input <= 0 || max_input > TETRA_ASSET_MAX_INPUT_BYTES ||
        max_width <= 0 || max_width > 32768 || max_height <= 0 || max_height > 32768 ||
        max_decoded <= 0 || max_decoded > TETRA_ASSET_MAX_DECODED_BYTES || max_millis <= 0 || max_millis > 1000 ||
        out_info == NULL) return TETRA_ASSET_INVALID_ARGUMENT;
    if (length > max_input) return TETRA_ASSET_LIMIT_EXCEEDED;
    if (format < TETRA_ASSET_PNG || format > TETRA_ASSET_WEBP) return TETRA_ASSET_UNSUPPORTED_FORMAT;
    if (!tetra_asset_magic_matches(bytes, length, format)) return TETRA_ASSET_INVALID_DATA;
    int width = 0, height = 0, channels = 0;
    int valid = format == TETRA_ASSET_WEBP
        ? WebPGetInfo(bytes, (size_t)length, &width, &height)
        : stbi_info_from_memory(bytes, length, &width, &height, &channels);
    if (!valid || width <= 0 || height <= 0) return TETRA_ASSET_INVALID_DATA;
    if (width > max_width || height > max_height || width > 0x1fffffff / height) return TETRA_ASSET_LIMIT_EXCEEDED;
    int32_t decoded = width * height * 4;
    if (decoded <= 0 || decoded > max_decoded) return TETRA_ASSET_LIMIT_EXCEEDED;
    int64_t work_bytes = (int64_t)length + decoded;
    if (work_bytes > (int64_t)max_millis * 1024 * 1024) return TETRA_ASSET_LIMIT_EXCEEDED;
    out_info[0] = width;
    out_info[1] = height;
    out_info[2] = decoded;
    out_info[3] = format;
    out_info[4] = channels;
    out_info[5] = (int32_t)(work_bytes > 0x7fffffff ? 0x7fffffff : work_bytes);
    return TETRA_ASSET_OK;
}

int32_t __tetra_surface_v2_asset_probe(
    const uint8_t *bytes, int32_t length, int32_t format,
    int32_t max_input, int32_t max_width, int32_t max_height,
    int32_t max_decoded, int32_t max_millis, int32_t *out_info, int32_t out_info_capacity
) {
    if (out_info_capacity < TETRA_ASSET_INFO_WORDS) return TETRA_ASSET_INVALID_ARGUMENT;
    return tetra_asset_probe_internal(bytes, length, format, max_input, max_width, max_height,
                                      max_decoded, max_millis, out_info);
}

static void tetra_asset_rgba_to_bgra_premultiplied(uint8_t *pixels, int32_t pixel_count) {
    for (int32_t index = 0; index < pixel_count; ++index) {
        uint8_t *pixel = pixels + index * 4;
        uint32_t red = pixel[0], green = pixel[1], blue = pixel[2], alpha = pixel[3];
        pixel[0] = (uint8_t)((blue * alpha + 127U) / 255U);
        pixel[1] = (uint8_t)((green * alpha + 127U) / 255U);
        pixel[2] = (uint8_t)((red * alpha + 127U) / 255U);
        pixel[3] = (uint8_t)alpha;
    }
}

int32_t __tetra_surface_v2_asset_decode(
    const uint8_t *bytes, int32_t length, int32_t format,
    int32_t max_input, int32_t max_width, int32_t max_height,
    int32_t max_decoded, int32_t max_millis,
    uint8_t *out_pixels, int32_t out_pixel_capacity,
    int32_t *out_info, int32_t out_info_capacity,
    int32_t *out_required, int32_t out_required_capacity
) {
    if (out_required == NULL || out_required_capacity < 1 || out_info == NULL ||
        out_info_capacity < TETRA_ASSET_INFO_WORDS || out_pixel_capacity < 0 ||
        (out_pixel_capacity > 0 && out_pixels == NULL)) return TETRA_ASSET_INVALID_ARGUMENT;
    int32_t status = tetra_asset_probe_internal(bytes, length, format, max_input, max_width, max_height,
                                                max_decoded, max_millis, out_info);
    if (status != TETRA_ASSET_OK) return status;
    int32_t required = out_info[2];
    *out_required = required;
    if (out_pixel_capacity < required) return TETRA_ASSET_INSUFFICIENT_CAPACITY;
    if (format == TETRA_ASSET_WEBP) {
        if (WebPDecodeRGBAInto(bytes, (size_t)length, out_pixels, (size_t)out_pixel_capacity,
                              out_info[0] * 4) == NULL) return TETRA_ASSET_INVALID_DATA;
    } else {
        int width = 0, height = 0, channels = 0;
        stbi_uc *decoded = stbi_load_from_memory(bytes, length, &width, &height, &channels, 4);
        if (decoded == NULL || width != out_info[0] || height != out_info[1]) {
            if (decoded != NULL) stbi_image_free(decoded);
            return TETRA_ASSET_INVALID_DATA;
        }
        for (int32_t index = 0; index < required; ++index) out_pixels[index] = decoded[index];
        stbi_image_free(decoded);
    }
    tetra_asset_rgba_to_bgra_premultiplied(out_pixels, out_info[0] * out_info[1]);
    return TETRA_ASSET_OK;
}
