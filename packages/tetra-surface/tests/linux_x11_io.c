#include "surface_linux_window.h"

#include <X11/Xatom.h>
#include <X11/Xlib.h>
#include <X11/extensions/XTest.h>
#include <X11/keysym.h>
#include <assert.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>

static const uint8_t ukrainian[] = "ї";
static const uint8_t clip_text[] = "Українська";
static const uint8_t uris[] =
    "# A local file and a remote URI\r\nfile:///tmp/green%20screen.png\r\n"
    "file://remote/tmp/ignore.png\r\n";

static void sync_peer(Display *peer) { XSync(peer, False); }

static void send_message(Display *peer, Window target, Atom message, Window source, long a, long b,
                         long c, long d) {
    XEvent e = {0};
    e.xclient = (XClientMessageEvent){
        .type = ClientMessage,
        .display = peer,
        .window = target,
        .message_type = message,
        .format = 32,
        .data.l = {(long)source, a, b, c, d},
    };
    assert(XSendEvent(peer, target, False, 0, &e));
}

static void reply_selection(Display *peer, XSelectionRequestEvent *req, const uint8_t *data,
                            size_t length) {
    XChangeProperty(peer, req->requestor, req->property, req->target, 8, PropModeReplace, data,
                    (int)length);
    XEvent e = {0};
    e.xselection = (XSelectionEvent){
        .type = SelectionNotify,
        .display = peer,
        .requestor = req->requestor,
        .selection = req->selection,
        .target = req->target,
        .property = req->property,
        .time = req->time,
    };
    assert(XSendEvent(peer, req->requestor, False, 0, &e));
    sync_peer(peer);
}

static void test_input(SurfaceWindow *w, Display *peer) {
    Window target = w->x11_window;
    XResizeWindow(peer, target, 260, 150);
    XSetInputFocus(peer, target, RevertToParent, CurrentTime);
    XWarpPointer(peer, None, target, 0, 0, 0, 0, 10, 20);
    KeyCode key = XKeysymToKeycode(peer, XK_Ukrainian_yi);
    assert(key);
    assert(XTestFakeKeyEvent(peer, key, True, CurrentTime));
    assert(XTestFakeKeyEvent(peer, key, False, CurrentTime));
    assert(XTestFakeButtonEvent(peer, 5, True, CurrentTime));
    assert(XTestFakeButtonEvent(peer, 5, False, CurrentTime));
    sync_peer(peer);
    assert(w->ops->cursor(w, SURFACE_CURSOR_HAND) == SURFACE_OK);
    unsigned seen = 0;
    for (int i = 0; i < 100 && seen != 31u; i++) {
        assert(w->ops->poll(w, 10) == SURFACE_OK);
        int32_t words[SURFACE_EVENT_WORDS];
        uint8_t text[128];
        while (surface_window_next(w, words, text, sizeof(text)) == SURFACE_OK) {
            if (words[0] == SURFACE_RESIZE && w->pixel_width == 260 && w->pixel_height == 150 &&
                words[3] == 150)
                seen |= 1u;
            if (words[0] == SURFACE_KEY && words[2] == XK_Ukrainian_yi && words[3] == 1) seen |= 2u;
            if (words[0] == SURFACE_TEXT && words[5] == sizeof(ukrainian) - 1 &&
                memcmp(text, ukrainian, sizeof(ukrainian) - 1) == 0)
                seen |= 4u;
            if (words[0] == SURFACE_SCROLL && words[2] == 120 && words[3] == SURFACE_SCROLL_WHEEL)
                seen |= 8u;
            if (words[0] == SURFACE_POINTER && words[3] == 1) seen |= 16u;
        }
    }
    if (seen != 31u) fprintf(stderr, "X11 input checks: %#x of %#x\n", seen, 31u);
    assert(seen == 31u);
}

static void test_scale_change(SurfaceWindow *w, Display *peer) {
    const uint8_t resource[] = "Xft.dpi: 144\n";
    XChangeProperty(peer, DefaultRootWindow(peer), XA_RESOURCE_MANAGER, XA_STRING, 8,
                    PropModeReplace, resource, (int)sizeof(resource) - 1);
    sync_peer(peer);
    for (int i = 0; i < 100; i++) {
        assert(w->ops->poll(w, 10) == SURFACE_OK);
        int32_t words[SURFACE_EVENT_WORDS];
        uint8_t text[128];
        while (surface_window_next(w, words, text, sizeof(text)) == SURFACE_OK) {
            if (words[0] == SURFACE_RESIZE && words[3] == 180) {
                assert(w->pixel_width == 260 && w->pixel_height == 150);
                assert(w->width == 173 && w->height == 100);
                return;
            }
        }
    }
    assert(!"X11 did not report the DPI change");
}

static void test_copy(SurfaceWindow *w, Display *peer, Window owner, Atom clip, Atom utf8,
                      Atom incr, Atom storage) {
    enum { LENGTH = 96 * 1024 };
    static uint8_t text[LENGTH];
    for (size_t i = 0; i < LENGTH; i += sizeof(ukrainian) - 1)
        memcpy(text + i, ukrainian, sizeof(ukrainian) - 1);
    assert(w->ops->copy(w, text, LENGTH) == SURFACE_OK);
    XSelectInput(peer, owner, PropertyChangeMask);
    XConvertSelection(peer, clip, utf8, storage, owner, CurrentTime);
    sync_peer(peer);
    size_t got = 0;
    bool active = false, done = false;
    for (int i = 0; i < 300 && !done; i++) {
        assert(w->ops->poll(w, 5) == SURFACE_OK);
        while (XPending(peer)) {
            XEvent e;
            XNextEvent(peer, &e);
            if (!active && e.type == SelectionNotify) {
                assert(e.xselection.property == storage);
            } else if (!(active && e.type == PropertyNotify && e.xproperty.atom == storage &&
                         e.xproperty.state == PropertyNewValue))
                continue;
            Atom kind;
            int format;
            unsigned long count, remaining;
            unsigned char *data;
            assert(XGetWindowProperty(peer, owner, storage, 0, LENGTH / 4, True, AnyPropertyType,
                                      &kind, &format, &count, &remaining, &data) == Success);
            assert(remaining == 0);
            if (!active) {
                assert(kind == incr && format == 32 && count == 1);
                assert(*(unsigned long *)data == LENGTH);
                active = true;
            } else {
                assert(kind == utf8 && format == 8 && count <= LENGTH - got);
                assert(memcmp(text + got, data, count) == 0);
                got += count;
                done = count == 0;
            }
            XFree(data);
        }
    }
    assert(done && got == LENGTH);
}

static void test_receive(SurfaceWindow *w, Display *peer, bool drag) {
    const char *selection = drag ? "XdndSelection" : "CLIPBOARD";
    const char *type = drag ? "text/uri-list" : "UTF8_STRING";
    Atom selection_atom = XInternAtom(peer, selection, False);
    Atom target_atom = XInternAtom(peer, type, False);
    Window owner = XCreateSimpleWindow(peer, DefaultRootWindow(peer), 0, 0, 1, 1, 0, 0, 0);
    XSetSelectionOwner(peer, selection_atom, owner, CurrentTime);
    sync_peer(peer);
    if (drag) {
        Atom copy = XInternAtom(peer, "XdndActionCopy", False);
        Window target = w->x11_window;
        send_message(peer, target, XInternAtom(peer, "XdndEnter", False), owner, 5L << 24,
                     (long)target_atom, 0, 0);
        send_message(peer, target, XInternAtom(peer, "XdndPosition", False), owner, 0, 0, 0,
                     (long)copy);
        send_message(peer, target, XInternAtom(peer, "XdndDrop", False), owner, 0, 0, 0, 0);
        sync_peer(peer);
    } else {
        // Wait for SelectionClear before asking the host to paste.
        assert(w->ops->poll(w, 10) == SURFACE_OK);
        assert(w->ops->paste(w) == SURFACE_OK);
    }
    bool accepted = false, finished = !drag;
    for (int i = 0; i < 100 && (!accepted || !finished); i++) {
        assert(w->ops->poll(w, 10) == SURFACE_OK);
        while (XPending(peer)) {
            XEvent e;
            XNextEvent(peer, &e);
            if (e.type == SelectionRequest) {
                assert(e.xselectionrequest.selection == selection_atom &&
                       e.xselectionrequest.target == target_atom);
                reply_selection(peer, &e.xselectionrequest, drag ? uris : clip_text,
                                drag ? sizeof(uris) - 1 : sizeof(clip_text) - 1);
            } else if (e.type == ClientMessage &&
                       e.xclient.message_type == XInternAtom(peer, "XdndFinished", True)) {
                assert(e.xclient.data.l[1] == 1);
                finished = true;
            }
        }
        int32_t words[SURFACE_EVENT_WORDS];
        uint8_t text[256];
        const char *path = "/tmp/green screen.png";
        while (surface_window_next(w, words, text, sizeof(text)) == SURFACE_OK) {
            assert(words[0] != SURFACE_TRANSFER_FAILED);
            if (words[0] != (drag ? SURFACE_DROP : SURFACE_CLIPBOARD)) continue;
            assert(!accepted);
            size_t length = drag ? strlen(path) : sizeof(clip_text) - 1;
            assert((size_t)words[5] == length);
            assert(memcmp(text, drag ? (const void *)path : clip_text, length) == 0);
            accepted = true;
        }
    }
    assert(accepted && finished);
    XDestroyWindow(peer, owner);
    sync_peer(peer);
}

int main(void) {
    SurfaceWindow window = {.backend = SURFACE_X11, .width = 160, .height = 96, .scale = 120};
    assert(surface_x11_window(&window, "Surface input test"));
    Display *peer = XOpenDisplay(NULL);
    assert(peer);
    test_input(&window, peer);
    test_scale_change(&window, peer);
    Window owner = XCreateSimpleWindow(peer, DefaultRootWindow(peer), 0, 0, 1, 1, 0, 0, 0);
    test_copy(&window, peer, owner, XInternAtom(peer, "CLIPBOARD", False),
              XInternAtom(peer, "UTF8_STRING", False), XInternAtom(peer, "INCR", False),
              XInternAtom(peer, "TETRA_TEST_SELECTION", False));
    test_receive(&window, peer, false);
    test_receive(&window, peer, true);
    XCloseDisplay(peer);
    surface_window_close(&window);
    puts("X11 fractional scale, resize, UTF-8 input, scroll, clipboard, and file drop passed");
}
