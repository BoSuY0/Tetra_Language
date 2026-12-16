#define _DEFAULT_SOURCE
#include <X11/Xlib.h>
#include <X11/extensions/XTest.h>
#include <errno.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <sys/resource.h>
#include <sys/wait.h>
#include <unistd.h>

static int number(const char *value) {
    char *end;
    long parsed = strtol(value, &end, 10);
    if (end == value || *end || parsed < 0 || parsed > 10000000) exit(2);
    return (int)parsed;
}

static int run(const char *limit, char **argv) {
    int budget = number(limit);
    pid_t pid = fork();
    if (pid < 0) return 2;
    if (!pid) {
        execvp(argv[0], argv);
        _exit(127);
    }
    struct rusage usage;
    int status;
    while (wait4(pid, &status, 0, &usage) < 0) {
        if (errno != EINTR) return 2;
    }
    printf("Raw wait4 high-water mark: %ld KiB (limit: %d KiB)\n", usage.ru_maxrss, budget);
    if (!WIFEXITED(status)) return 128 + WTERMSIG(status);
    if (WEXITSTATUS(status)) return WEXITSTATUS(status);
    return usage.ru_maxrss >= budget;
}

static FILE *image(const char *path, int *w, int *h) {
    FILE *file = fopen(path, "rb");
    if (!file) exit(2);
    int max;
    if (fscanf(file, "P6 %d %d %d", w, h, &max) != 3 ||
        fgetc(file) != '\n' || *w < 1 || *h < 1 || max != 255)
        exit(2);
    return file;
}

static unsigned pixel(const char *path, int x, int y) {
    int w, h;
    FILE *file = image(path, &w, &h);
    if (x >= w || y >= h) exit(2);
    long at = (long)y * w + x;
    if (fseek(file, 3 * at, SEEK_CUR)) exit(2);
    unsigned char rgb[3];
    if (fread(rgb, 1, 3, file) != 3) exit(2);
    fclose(file);
    return (unsigned)rgb[0] << 16 | (unsigned)rgb[1] << 8 | rgb[2];
}

static int ink_edges(char **argv) {
    int w, h;
    FILE *file = image(argv[2], &w, &h);
    int x = number(argv[3]), y = number(argv[4]);
    int width = number(argv[5]), height = number(argv[6]);
    if (x + width > w || y + height > h) return 2;
    int solid = 0, gray = 0;
    for (int j = y; j < y + height; j++) {
        long pos = ftell(file);
        if (pos < 0 || fseek(file, pos + 3 * ((long)j * w + x), SEEK_SET)) return 2;
        for (int i = 0; i < width; i++) {
            int red = fgetc(file);
            if (red < 0 || fgetc(file) < 0 || fgetc(file) < 0) return 2;
            if (red >= 233) solid++;
            else if (red >= 50) gray++;
        }
        if (fseek(file, pos, SEEK_SET)) return 2;
    }
    fclose(file);
    if (solid >= 40 && gray >= 40) return 0;
    fprintf(stderr, "Font crop has %d solid pixels and %d antialiased pixels\n", solid, gray);
    return 1;
}

static int glyphs(const char *path) {
    int w, h;
    FILE *file = image(path, &w, &h);
    if (w < 350 || h < 140) return 2;
    int yellow = 0, faded = 0, outside = 0;
    for (int y = 0; y < 140; y++) {
        for (int x = 0; x < w; x++) {
            int r = fgetc(file), g = fgetc(file), b = fgetc(file);
            if (b < 0) return 2;
            if (x < 140 || x >= 350 || b > 80 || r < 95 || g < 60) continue;
            if (y < 30 || y >= 100 || (x >= 210 && x < 250) || x >= 310) outside++;
            else if (x < 210 && r > 190 && g > 120) yellow++;
            else if (x >= 250 && r <= 129 && g <= 129 && b <= 40) faded++;
        }
    }
    fclose(file);
    if (yellow >= 100 && faded >= 100 && outside == 0) return 0;
    fprintf(stderr, "Emoji pixels: %d yellow, %d half opacity, %d outside\n", yellow, faded,
            outside);
    return 1;
}

static int golden(int argc, char **argv) {
    unsigned found = pixel(argv[2], number(argv[3]), number(argv[4]));
    if (argc == 5) {
        printf("%06x\n", found);
        return 0;
    }
    unsigned want = (unsigned)strtoul(argv[5], NULL, 16);
    int tolerance = number(argv[6]);
    for (unsigned shift = 0; shift < 24; shift += 8) {
        int have = (int)((found >> shift) & 255);
        int expected = (int)((want >> shift) & 255);
        if (abs(have - expected) > tolerance) {
            fprintf(stderr, "%s (%s,%s): expected %06x ± %d, got %06x\n",
                    argv[2], argv[3], argv[4], want, tolerance, found);
            return 1;
        }
    }
    return 0;
}

static int difference(char **argv) {
    int x = number(argv[4]), y = number(argv[5]);
    unsigned a = pixel(argv[2], x, y), b = pixel(argv[3], x, y);
    int minimum = number(argv[6]), distance = 0;
    for (unsigned shift = 0; shift < 24; shift += 8)
        distance += abs((int)((a >> shift) & 255) - (int)((b >> shift) & 255));
    if (distance >= minimum) return 0;
    fprintf(stderr, "(%d,%d): %06x to %06x changed by %d, expected at least %d\n",
            x, y, a, b, distance, minimum);
    return 1;
}

static Window nested_window(Display *d, Window root, XWindowAttributes *view) {
    Window parent, root_out, *children = NULL;
    unsigned count = 0;
    if (!XQueryTree(d, root, &root_out, &parent, &children, &count)) return 0;
    Window found = None;
    for (unsigned i = 0; i < count; i++) {
        XWindowAttributes a;
        char *title = NULL;
        if (!XGetWindowAttributes(d, children[i], &a) || a.map_state != IsViewable ||
            a.width < 600 || a.height < 400)
            continue;
        XFetchName(d, children[i], &title);
        if (title && strstr(title, "niri")) {
            Window sub;
            XTranslateCoordinates(d, children[i], root, 0, 0, &a.x, &a.y, &sub);
            *view = a;
            found = children[i];
        }
        if (title) XFree(title);
        if (found) break;
    }
    if (children) XFree(children);
    return found;
}

static void motion(Display *d, XWindowAttributes v, int x, int y, unsigned long delay) {
    XTestFakeMotionEvent(d, DefaultScreen(d), v.x + x, v.y + y, delay);
}

static void key(Display *d, const char *name, Bool down) {
    KeyCode code = XKeysymToKeycode(d, XStringToKeysym(name));
    if (!code) exit(2);
    XTestFakeKeyEvent(d, code, down, 35);
}

static int input(int argc, char **argv) {
    Display *d = XOpenDisplay(NULL);
    XWindowAttributes view;
    if (!d) return 2;
    Window window = nested_window(d, DefaultRootWindow(d), &view);
    if (!window) return 2;
    if (!strcmp(argv[1], "resize") && argc == 4) {
        XResizeWindow(d, window, (unsigned)number(argv[2]), (unsigned)number(argv[3]));
    } else if (!strcmp(argv[1], "move") && argc == 4) {
        motion(d, view, number(argv[2]), number(argv[3]), 0);
    } else if (!strcmp(argv[1], "key") && (argc == 3 || argc == 4)) {
        XSetInputFocus(d, window, RevertToPointerRoot, CurrentTime);
        if (argc == 4) key(d, argv[3], True);
        key(d, argv[2], True);
        key(d, argv[2], False);
        if (argc == 4) key(d, argv[3], False);
    } else if (!strcmp(argv[1], "click") && argc == 5) {
        int button = number(argv[4]);
        motion(d, view, number(argv[2]), number(argv[3]), 0);
        XTestFakeButtonEvent(d, (unsigned)button, True, 0);
        XTestFakeButtonEvent(d, (unsigned)button, False, 32);
    } else if (!strcmp(argv[1], "drag") && argc == 6) {
        int x = number(argv[2]), y = number(argv[3]);
        int dx = number(argv[4]) - x, dy = number(argv[5]) - y;
        motion(d, view, x, y, 0);
        XTestFakeButtonEvent(d, 1, True, 0);
        for (int i = 1; i <= 8; i++) motion(d, view, x + dx * i / 8, y + dy * i / 8, 15);
        XTestFakeButtonEvent(d, 1, False, 0);
    } else {
        XCloseDisplay(d);
        return 2;
    }
    XSync(d, False);
    XCloseDisplay(d);
    return 0;
}

int main(int argc, char **argv) {
    if (argc >= 4 && !strcmp(argv[1], "run")) return run(argv[2], argv + 3);
    if ((argc == 5 || argc == 7) && !strcmp(argv[1], "pixel")) return golden(argc, argv);
    if (argc == 7 && !strcmp(argv[1], "delta")) return difference(argv);
    if (argc == 7 && !strcmp(argv[1], "ink")) return ink_edges(argv);
    if (argc == 3 && !strcmp(argv[1], "glyphs")) return glyphs(argv[2]);
    if (argc == 3 && !strcmp(argv[1], "size")) {
        int w, h;
        fclose(image(argv[2], &w, &h));
        printf("%dx%d\n", w, h);
        return 0;
    }
    if (argc > 1) return input(argc, argv);
    return 2;
}
