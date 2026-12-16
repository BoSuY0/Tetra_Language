#include "surface_linux_vulkan.h"

#include <dlfcn.h>
#include <pthread.h>

#define DEFINE_ENTRY(group, name) PFN_##name name;
SURFACE_VK_ENTRIES(DEFINE_ENTRY)
#undef DEFINE_ENTRY

enum { BASE, CANVAS, GRAPH, WSI };
static bool missing[4];
static pthread_once_t once = PTHREAD_ONCE_INIT;

static void resolve_loader(void) {
    // Keep one reference for the process. A device may still be active on another window.
    void *library = dlopen("libvulkan.so.1", RTLD_NOW | RTLD_LOCAL);
    if (!library) {
        missing[BASE] = true;
        return;
    }
#define LOAD_ENTRY(group, name)                        \
    name = (PFN_##name)dlsym(library, #name);           \
    if (!name) missing[group] = true;
    SURFACE_VK_ENTRIES(LOAD_ENTRY)
#undef LOAD_ENTRY
}

bool surface_vulkan_load(bool graph) {
    if (pthread_once(&once, resolve_loader) != 0 || missing[BASE]) return false;
    // The graph backend can also open X11 or headless. Check its WSI symbol at use.
    if (graph) return !missing[GRAPH];
    return !missing[CANVAS] && vkCreateWaylandSurfaceKHR != NULL;
}
