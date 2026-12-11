#define _POSIX_C_SOURCE 200809L
#include "surface_linux_window.h"

#include <stdlib.h>
#include <string.h>
#include <time.h>

uint64_t surface_linux_now(void) {
    struct timespec ts;
    if (clock_gettime(CLOCK_MONOTONIC, &ts) != 0) return 0;
    return (uint64_t)ts.tv_sec * 1000000000u + (uint64_t)ts.tv_nsec;
}

bool surface_utf8(const uint8_t *p, size_t size) {
    while (size) {
        unsigned c = *p++;
        size--;
        if (c < 0x80) continue;
        unsigned n = c < 0xe0 ? 1 : c < 0xf0 ? 2 : 3;
        if (c < 0xc2 || c > 0xf4 || size < n) return false;
        if ((c == 0xe0 && p[0] < 0xa0) || (c == 0xed && p[0] >= 0xa0) ||
            (c == 0xf0 && p[0] < 0x90) || (c == 0xf4 && p[0] >= 0x90))
            return false;
        size -= n;
        while (n--)
            if ((*p++ & 0xc0) != 0x80) return false;
    }
    return true;
}

bool surface_utf8_boundary(const uint8_t *p, size_t n, int offset) {
    return offset >= 0 && (size_t)offset <= n &&
           ((size_t)offset == n || (p[offset] & 0xc0) != 0x80);
}

bool surface_window_event(SurfaceWindow *w, int type, int a, int b, int c, int d, const void *text,
                          size_t length) {
    if (w->count && (type == SURFACE_RESIZE || type == SURFACE_POINTER)) {
        unsigned last = (w->first + w->count - 1) % SURFACE_EVENTS;
        if (w->events[last].words[0] == type &&
            (type != SURFACE_POINTER || w->events[last].words[3] == c))
            w->count--;
    }
    if (w->count == SURFACE_EVENTS || length > SURFACE_TEXT_LIMIT - w->text_bytes) {
        w->overflow = true;
        return false;
    }
    uint8_t *copy = length ? malloc(length) : NULL;
    if (length && !copy) {
        w->overflow = true;
        return false;
    }
    if (length) memcpy(copy, text, length);
    uint64_t now = surface_linux_now();
    SurfaceEvent *event = &w->events[(w->first + w->count++) % SURFACE_EVENTS];
    *event = (SurfaceEvent){
        .words = {type, a, b, c, d, (int32_t)length, (int32_t)(uint32_t)now,
                  (int32_t)(uint32_t)(now >> 32)},
        .text = copy,
    };
    w->text_bytes += length;
    return true;
}

int surface_window_next(SurfaceWindow *w, int32_t *words, uint8_t *text, size_t capacity) {
    if (!w->count && w->overflow) {
        w->overflow = false;
        surface_window_event(w, SURFACE_OVERFLOW, 0, 0, 0, 0, NULL, 0);
    }
    if (!w->count) return SURFACE_RETRY;
    SurfaceEvent *event = &w->events[w->first];
    size_t size = (size_t)event->words[5];
    memcpy(words, event->words, sizeof(event->words));
    if (size > capacity) return SURFACE_LIMIT;
    if (size) memcpy(text, event->text, size);
    free(event->text);
    w->text_bytes -= size;
    w->first = (w->first + 1) % SURFACE_EVENTS;
    w->count--;
    return SURFACE_OK;
}

void surface_window_size(SurfaceWindow *w, int width, int height, int scale, int refresh) {
    if (width < 1 || height < 1 || width > 65535 || height > 65535 || scale < 1 || scale > 1920)
        return;
    if (w->width == width && w->height == height && w->scale == scale && w->refresh == refresh)
        return;
    w->width = width;
    w->height = height;
    w->scale = scale;
    w->refresh = refresh;
    surface_window_event(w, SURFACE_RESIZE, width, height, scale, refresh, NULL, 0);
}

void surface_window_close(SurfaceWindow *w) {
    if (w->ops) w->ops->close(w);
    while (w->count) {
        free(w->events[w->first].text);
        w->first = (w->first + 1) % SURFACE_EVENTS;
        w->count--;
    }
}

static int hex(uint8_t c) {
    if (c >= '0' && c <= '9') return c - '0';
    if ((c | 32) >= 'a' && (c | 32) <= 'f') return (c | 32) - 'a' + 10;
    return -1;
}

static void drop_uri(SurfaceWindow *w, const uint8_t *text, size_t length) {
    if (length <= 7 || memcmp(text, "file://", 7) != 0) return;
    text += 7;
    length -= 7;
    if (length > 10 && memcmp(text, "localhost/", 10) == 0) {
        text += 9;
        length -= 9;
    }
    if (text[0] != '/' || length > 16384) return;
    uint8_t path[16384];
    size_t used = 0;
    for (size_t i = 0; i < length; i++) {
        uint8_t c = text[i];
        if (c == '%') {
            if (length - i < 3) return;
            int hi = hex(text[i + 1]), lo = hex(text[i + 2]);
            if (hi < 0 || lo < 0) return;
            c = (uint8_t)(hi * 16 + lo);
            i += 2;
        }
        if (c == 0) return;
        path[used++] = c;
    }
    surface_window_event(w, SURFACE_DROP, 0, 0, 0, 0, path, used);
}

void surface_window_drop_uris(SurfaceWindow *w, const uint8_t *text, size_t length) {
    while (length) {
        const uint8_t *end = memchr(text, '\n', length);
        size_t line = end ? (size_t)(end - text) : length;
        size_t next = line + (end != NULL);
        if (line && text[line - 1] == '\r') line--;
        if (line) drop_uri(w, text, line);
        text += next;
        length -= next;
    }
}
