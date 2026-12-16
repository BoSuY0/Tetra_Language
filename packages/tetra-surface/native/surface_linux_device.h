#ifndef TETRA_SURFACE_LINUX_DEVICE_H
#define TETRA_SURFACE_LINUX_DEVICE_H

#include "surface_linux_window.h"

#include <vulkan/vulkan.h>

enum { SURFACE_FLIGHTS = 3 };

typedef struct {
    VkCommandPool pool;
    VkCommandBuffer command;
    VkFence done;
    VkSemaphore acquire;
} SurfaceFlight;

typedef struct {
    VkImage image;
    VkSemaphore ready;
} SurfaceSwapImage;

typedef struct {
    VkBuffer buffer;
    VkDeviceMemory memory;
    void *data;
    VkDeviceSize size;
    VkMemoryPropertyFlags flags;
} SurfaceBuffer;

struct SurfaceLinux {
    SurfaceWindow window;
    bool adaptive;
    VkInstance instance;
    VkSurfaceKHR surface;
    VkPhysicalDevice gpu;
    VkPhysicalDeviceProperties properties;
    VkPhysicalDeviceMemoryProperties memory;
    VkPhysicalDeviceFeatures features;
    VkDevice device;
    VkQueue queue;
    uint32_t family;
    int formats;
    uint64_t heap_bytes;
    VkSampler nearest, linear;
    VkSwapchainKHR chain;
    VkExtent2D extent;
    SurfaceSwapImage *images;
    uint32_t image_count;
    int requested_width, requested_height;
    bool dirty, failed;
    unsigned frame;
    SurfaceFlight flights[SURFACE_FLIGHTS];
    SurfaceGraph *graphs, *recording;
};

bool surface_require_device(SurfaceLinux *);
bool surface_use_batch(SurfaceLinux *);
VkFormat surface_vk_format(int format);
uint32_t surface_memory_type(const SurfaceLinux *, uint32_t, VkMemoryPropertyFlags,
                             VkMemoryPropertyFlags);
bool surface_buffer_create(SurfaceLinux *, VkDeviceSize, VkBufferUsageFlags, SurfaceBuffer *);
void surface_buffer_destroy(SurfaceLinux *, SurfaceBuffer *);
bool surface_buffer_sync(SurfaceLinux *, SurfaceBuffer *, bool);
int surface_swapchain_acquire(SurfaceLinux *, SurfaceFlight *, uint32_t *);
int surface_swapchain_present(SurfaceLinux *, uint32_t);

#endif
