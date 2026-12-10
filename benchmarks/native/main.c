#include <signal.h>
#include <stdbool.h>
#include <stdint.h>
#include <stdlib.h>
#include <string.h>
#include <unistd.h>

enum { side = 96, cells = side * side, chunk = 16384 };

static uint32_t next_random(uint32_t state) {
    return state * 1664525u + 1013904223u;
}

static uint32_t load32(const uint8_t *p) {
    return p[0] | (uint32_t)p[1] << 8 | (uint32_t)p[2] << 16 | (uint32_t)p[3] << 24;
}

static bool read_exact(uint8_t *p, size_t n) {
    while (n) {
        ssize_t got = read(0, p, n);
        if (got <= 0) return false;
        p += got;
        n -= got;
    }
    return true;
}

static bool write_all(const uint8_t *p, size_t n) {
    while (n) {
        ssize_t sent = write(1, p, n);
        if (sent <= 0) return false;
        p += sent;
        n -= sent;
    }
    return true;
}

static bool echo(uint8_t *p) {
    for (;;) {
        ssize_t n = read(0, p, chunk);
        if (n <= 0) return n == 0;
        if (!write_all(p, n)) return false;
    }
}

static uint64_t matrix(uint32_t repeats, uint32_t state) {
    int32_t a[cells], b[cells], c[cells];
    for (int i = 0; i < cells; ++i) {
        state = next_random(state);
        a[i] = (state >> 16) & 127;
        state = next_random(state);
        b[i] = (state >> 16) & 127;
    }
    uint64_t digest = 0;
    for (uint32_t round = 0; round < repeats; ++round) {
        a[round & 63] = (digest ^ round) & 127;
        for (int row = 0; row < cells; row += side)
            for (int col = 0; col < cells; col += side) {
                int sum = 0;
                for (int k = 0; k < side; ++k) sum += a[row + k] * b[col + k];
                c[row + col / side] = sum;
            }
        for (int i = 0; i < cells; ++i) digest += (uint64_t)c[i] * (i + 1);
    }
    return digest;
}

static bool json_array(const uint8_t *p, size_t n, uint64_t *digest) {
    int state = 0, value = 0, sign = 1;
    const uint64_t whitespace = UINT64_C(0x100002600);
    for (size_t i = 0; i < n; ++i) {
        uint8_t byte = p[i];
        uint32_t digit = (uint32_t)byte - '0';
        if (state == 4) {
            if (digit <= 9) {
                if (value > 99999) return false;
                value = value * 10 + (int)digit;
                continue;
            }
            *digest = (*digest * UINT64_C(1099511628211)) ^ (uint64_t)(sign * value + 999999);
            sign = 1;
            state = 5;
        }
        if (byte <= 32) {
            if (((whitespace >> byte) & 1) == 0 || state == 3) return false;
            continue;
        }
        if (state == 0 && byte == '[') state = 1;
        else if ((state == 1 || state == 5) && byte == ']') state = 6;
        else if (state == 5 && byte == ',') state = 2;
        else if ((state == 1 || state == 2) && byte == '-') {
            state = 3;
            sign = -1;
        } else if (state >= 1 && state <= 3 && digit <= 9) {
            if (digit == 0) {
                *digest = (*digest * UINT64_C(1099511628211)) ^ UINT64_C(999999);
                sign = 1;
                state = 5;
            } else {
                value = (int)digit;
                state = 4;
            }
        } else return false;
    }
    return state == 6;
}

static size_t request_length(void) {
    static const char prefix[] = "POST /ingest HTTP/1.1\r\nHost: localhost\r\nContent-Length: ";
    const size_t prefix_size = sizeof(prefix) - 1;
    uint8_t header[sizeof(prefix) - 1 + 8];
    if (!read_exact(header, sizeof(header)) || memcmp(header, prefix, prefix_size) != 0 ||
        memcmp(header + prefix_size + 4, "\r\n\r\n", 4) != 0) return 0;
    size_t length = 0;
    for (size_t i = 0; i < 4; ++i) {
        unsigned digit = (unsigned)header[prefix_size + i] - '0';
        if (digit > 9) return 0;
        length = length * 10 + digit;
    }
    return length;
}

static bool island_http(uint32_t repeats, uint64_t seed) {
    static const char status[] = "HTTP/1.1 200 OK\r\nContent-Length: 8\r\n\r\n";
    const size_t prefix = sizeof(status) - 1;
    uint8_t response[sizeof(status) - 1 + 8];
    memcpy(response, status, prefix);
    for (uint32_t i = 0; i < repeats; ++i) {
        const size_t length = request_length();
        if (length < 2) return false;
        uint8_t *payload = malloc(length);
        if (payload == NULL) return false;
        uint64_t digest = seed;
        bool ok = read_exact(payload, length) && json_array(payload, length, &digest);
        free(payload);
        if (!ok) return false;
        for (int byte = 0; byte < 8; ++byte)
            response[prefix + byte] = (uint8_t)(digest >> (byte * 8));
        if (!write_all(response, sizeof(response))) return false;
    }
    return true;
}

static uint32_t mix(uint32_t key) {
    uint32_t x = (key ^ (key >> 16)) * 2246822507u;
    return x ^ (x >> 13);
}

static uint64_t hash_table(uint32_t repeats, uint32_t state) {
    enum { capacity = 1 << 20, mask = capacity - 1 };
    uint32_t *keys = calloc(capacity, sizeof(*keys));
    uint32_t *values = calloc(capacity, sizeof(*values));
    if (!keys || !values) exit(2);
    for (uint32_t key = 1; key <= capacity / 2; ++key) {
        uint32_t slot = mix(key) & mask;
        while (keys[slot] != 0) slot = (slot + 1) & mask;
        keys[slot] = key;
        values[slot] = (key ^ 54671) + 1;
    }
    uint64_t digest = 0;
    for (uint32_t round = 0; round < repeats; ++round)
        for (int i = 0; i < 65536; ++i) {
            state = next_random(state);
            uint32_t key = (state >> 12) + 1;
            uint32_t slot = mix(key) & mask;
            uint32_t current = keys[slot];
            while (current != 0 && current != key) {
                slot = (slot + 1) & mask;
                current = keys[slot];
            }
            if (current == key) {
                uint32_t value = values[slot];
                digest += value;
                state ^= value;
            }
        }
    free(keys);
    free(values);
    return digest;
}

static void quick_sort(uint32_t *data, int left, int right) {
    int lo = left, hi = right;
    const uint32_t pivot = data[left + (right - left) / 2];
    while (lo <= hi) {
        while (data[lo] < pivot) ++lo;
        while (data[hi] > pivot) --hi;
        if (lo <= hi) {
            uint32_t tmp = data[lo];
            data[lo++] = data[hi];
            data[hi--] = tmp;
        }
    }
    if (left < hi) quick_sort(data, left, hi);
    if (lo < right) quick_sort(data, lo, right);
}

static uint64_t sort_work(uint32_t repeats, uint32_t state) {
    enum { count = 32768 };
    uint32_t data[count];
    uint64_t digest = 0;
    for (uint32_t round = 0; round < repeats; ++round) {
        for (int i = 0; i < count; ++i) data[i] = (state = next_random(state)) >> 1;
        quick_sort(data, 0, count - 1);
        for (int i = 0; i < count; ++i) digest += (uint64_t)data[i] * (i + 1);
    }
    return digest;
}

static uint64_t rotl(uint64_t x, int n) {
    return (x << n) | (x >> (64 - n));
}

static uint64_t sip_hash(const uint32_t *data, int count, uint64_t key_delta) {
    uint64_t k0 = UINT64_C(0x0706050403020100) ^ key_delta;
    const uint64_t k1 = UINT64_C(0x0f0e0d0c0b0a0908);
    uint64_t a = UINT64_C(0x736f6d6570736575) ^ k0;
    uint64_t b = UINT64_C(0x646f72616e646f6d) ^ k1;
    uint64_t c = UINT64_C(0x6c7967656e657261) ^ k0;
    uint64_t d = UINT64_C(0x7465646279746573) ^ k1;
    for (int i = 0; i <= count + 2; i += 2) {
        uint64_t word = 0;
        int rounds = 2;
        if (i < count) word = data[i] | ((uint64_t)data[i + 1] << 32);
        else if (i == count) word = ((uint64_t)count * 4 & 255) << 56;
        else {
            c ^= 255;
            rounds = 4;
        }
        d ^= word;
        for (int r = 0; r < rounds; ++r) {
            a += b;
            b = rotl(b, 13) ^ a;
            a = rotl(a, 32);
            c += d;
            d = rotl(d, 16) ^ c;
            a += d;
            d = rotl(d, 21) ^ a;
            c += b;
            b = rotl(b, 17) ^ c;
            c = rotl(c, 32);
        }
        a ^= word;
    }
    return a ^ b ^ c ^ d;
}

static uint64_t hash_work(uint32_t repeats, uint32_t state) {
    uint32_t data[1024];
    for (int i = 0; i < 1024; ++i) data[i] = (state = next_random(state)) >> 1;
    uint64_t digest = 0;
    for (uint32_t i = 0; i < repeats; ++i) digest = sip_hash(data, 1024, digest ^ i);
    return digest;
}

struct particle {
    int32_t x, y, dx, dy;
    uint64_t stamp;
    uint8_t group;
};

static bool ecs(uint32_t repeats, uint32_t seed, uint64_t *digest) {
    enum { count = 1000000 };
    struct particle *particles = malloc(sizeof(*particles) * count);
    if (!particles) return false;
    for (uint32_t i = 0; i < count; ++i) {
        uint32_t key = seed + i * UINT32_C(2654435761);
        particles[i] = (struct particle){
            (int32_t)(key & 65535), (int32_t)(key >> 16),
            (int32_t)(key & 7) - 3, (int32_t)((key >> 8) & 7) - 3,
            (uint64_t)key << 32 | i, (uint8_t)(key >> 24),
        };
    }
    for (uint32_t round = 0; round < repeats; ++round) {
        for (size_t i = 0; i < count; ++i) {
            struct particle *row = &particles[i];
            row->x = (row->x + row->dx + (row->y & 7)) & 65535;
            row->y = (row->y + row->dy + (row->x & 3)) & 65535;
        }
    }
    for (size_t i = 0; i < count; ++i) {
        struct particle row = particles[i];
        uint64_t position = (uint64_t)row.x | (uint64_t)row.y << 16;
        *digest = (*digest ^ (position + row.stamp)) * UINT64_C(1099511628211) + row.group;
    }
    free(particles);
    return true;
}

static bool run(void) {
    uint8_t scratch[chunk];
    if (!read_exact(scratch, 13)) return false;
    uint32_t repeats = load32(scratch + 1);
    uint32_t seed = load32(scratch + 5);
    uint32_t length = load32(scratch + 9);
    uint64_t digest = seed;
    if (scratch[0] == 6) return echo(scratch);
    if (repeats == 0 || repeats > INT32_MAX) return false;
    if (scratch[0] == 7) return island_http(repeats, seed);
    switch (scratch[0]) {
    case 1: digest = matrix(repeats, seed); break;
    case 2:
        if (length > chunk || !read_exact(scratch, length)) return false;
        for (uint32_t i = 0; i < repeats; ++i) {
            digest ^= i;
            if (!json_array(scratch, length, &digest)) return false;
        }
        break;
    case 3: digest = hash_table(repeats, seed); break;
    case 4: digest = sort_work(repeats, seed); break;
    case 5: digest = hash_work(repeats, seed); break;
    case 9:
        if (length != 0 || !ecs(repeats, seed, &digest)) return false;
        break;
    default: return false;
    }
    for (int i = 0; i < 8; ++i) scratch[i] = (uint8_t)(digest >> (i * 8));
    return write_all(scratch, 8);
}

int main(void) {
    if (!run()) return 2;
    return raise(SIGSTOP) == 0 ? 0 : 2;
}
