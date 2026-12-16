#include "surface_linux_vulkan.h"
#include "surface_linux_device.h"

#include <stdlib.h>
#include <string.h>

VkFormat surface_vk_format(int format) {
    switch (format) {
    case SURFACE_R8:
        return VK_FORMAT_R8_UNORM;
    case SURFACE_RG8:
        return VK_FORMAT_R8G8_UNORM;
    case SURFACE_RGBA8:
        return VK_FORMAT_R8G8B8A8_UNORM;
    case SURFACE_BGRA8:
        return VK_FORMAT_B8G8R8A8_UNORM;
    case SURFACE_RGBA8_SRGB:
        return VK_FORMAT_R8G8B8A8_SRGB;
    case SURFACE_BGRA8_SRGB:
        return VK_FORMAT_B8G8R8A8_SRGB;
    case SURFACE_RGBA16_FLOAT:
        return VK_FORMAT_R16G16B16A16_SFLOAT;
    case SURFACE_R32_FLOAT:
        return VK_FORMAT_R32_SFLOAT;
    case SURFACE_DEPTH16:
        return VK_FORMAT_D16_UNORM;
    case SURFACE_DEPTH32_FLOAT:
        return VK_FORMAT_D32_SFLOAT;
    case SURFACE_DEPTH24_STENCIL8:
        return VK_FORMAT_D24_UNORM_S8_UINT;
    default:
        return VK_FORMAT_UNDEFINED;
    }
}

uint32_t surface_memory_type(const SurfaceLinux *h, uint32_t bits, VkMemoryPropertyFlags need,
                             VkMemoryPropertyFlags prefer) {
    uint32_t fallback = UINT32_MAX;
    for (uint32_t i = 0; i < h->memory.memoryTypeCount; i++) {
        VkMemoryPropertyFlags flags = h->memory.memoryTypes[i].propertyFlags;
        if (!(bits & (1u << i)) || (flags & need) != need) continue;
        if ((flags & prefer) == prefer) return i;
        fallback = i;
    }
    return fallback;
}

void surface_buffer_destroy(SurfaceLinux *h, SurfaceBuffer *b) {
    if (b->data) vkUnmapMemory(h->device, b->memory);
    if (b->buffer) vkDestroyBuffer(h->device, b->buffer, NULL);
    if (b->memory) vkFreeMemory(h->device, b->memory, NULL);
    *b = (SurfaceBuffer){0};
}

bool surface_buffer_create(SurfaceLinux *h, VkDeviceSize size, VkBufferUsageFlags use,
                           SurfaceBuffer *out) {
    VkBufferCreateInfo info = {
        .sType = VK_STRUCTURE_TYPE_BUFFER_CREATE_INFO,
        .size = size,
        .usage = use,
    };
    if (vkCreateBuffer(h->device, &info, NULL, &out->buffer) != VK_SUCCESS) return false;
    VkMemoryRequirements need;
    vkGetBufferMemoryRequirements(h->device, out->buffer, &need);
    uint32_t memory =
        surface_memory_type(h, need.memoryTypeBits, VK_MEMORY_PROPERTY_HOST_VISIBLE_BIT,
                            VK_MEMORY_PROPERTY_HOST_COHERENT_BIT);
    VkMemoryAllocateInfo allocate = {
        .sType = VK_STRUCTURE_TYPE_MEMORY_ALLOCATE_INFO,
        .allocationSize = need.size,
        .memoryTypeIndex = memory,
    };
    if (memory == UINT32_MAX ||
        vkAllocateMemory(h->device, &allocate, NULL, &out->memory) != VK_SUCCESS ||
        vkBindBufferMemory(h->device, out->buffer, out->memory, 0) != VK_SUCCESS ||
        vkMapMemory(h->device, out->memory, 0, VK_WHOLE_SIZE, 0, &out->data) != VK_SUCCESS) {
        surface_buffer_destroy(h, out);
        return false;
    }
    out->size = size;
    out->flags = h->memory.memoryTypes[memory].propertyFlags;
    return true;
}

bool surface_buffer_sync(SurfaceLinux *h, SurfaceBuffer *b, bool read) {
    if (b->flags & VK_MEMORY_PROPERTY_HOST_COHERENT_BIT) return true;
    VkMappedMemoryRange range = {
        .sType = VK_STRUCTURE_TYPE_MAPPED_MEMORY_RANGE,
        .memory = b->memory,
        .size = VK_WHOLE_SIZE,
    };
    return (read ? vkInvalidateMappedMemoryRanges(h->device, 1, &range)
                 : vkFlushMappedMemoryRanges(h->device, 1, &range)) == VK_SUCCESS;
}

static bool device_queue(SurfaceLinux *h, VkPhysicalDevice gpu, uint32_t *family) {
    uint32_t count = 0;
    vkGetPhysicalDeviceQueueFamilyProperties(gpu, &count, NULL);
    if (!count || count > 4096) return false;
    VkQueueFamilyProperties *families = calloc(count, sizeof(*families));
    if (!families) return false;
    vkGetPhysicalDeviceQueueFamilyProperties(gpu, &count, families);
    const VkQueueFlags required = VK_QUEUE_GRAPHICS_BIT | VK_QUEUE_COMPUTE_BIT;
    bool found = false;
    for (uint32_t i = 0; i < count; i++) {
        if (!families[i].queueCount || (families[i].queueFlags & required) != required) continue;
        VkBool32 present = VK_TRUE;
        if (h->surface &&
            (vkGetPhysicalDeviceSurfaceSupportKHR(gpu, i, h->surface, &present) != VK_SUCCESS ||
             !present))
            continue;
        *family = i;
        found = true;
        break;
    }
    free(families);
    return found;
}

static bool swapchain_supported(SurfaceLinux *h, VkPhysicalDevice gpu) {
    if (!h->surface) return true;
    uint32_t count = 0;
    if (vkEnumerateDeviceExtensionProperties(gpu, NULL, &count, NULL) != VK_SUCCESS || !count ||
        count > 4096)
        return false;
    VkExtensionProperties *ext = calloc(count, sizeof(*ext));
    if (!ext) return false;
    bool found = false;
    if (vkEnumerateDeviceExtensionProperties(gpu, NULL, &count, ext) == VK_SUCCESS) {
        for (uint32_t i = 0; i < count; i++) {
            if (strcmp(ext[i].extensionName, VK_KHR_SWAPCHAIN_EXTENSION_NAME) == 0) found = true;
        }
    }
    free(ext);
    return found;
}

static bool select_device(SurfaceLinux *h) {
    uint32_t count = 0;
    if (vkEnumeratePhysicalDevices(h->instance, &count, NULL) != VK_SUCCESS || !count ||
        count > 256)
        return false;
    VkPhysicalDevice *gpus = calloc(count, sizeof(*gpus));
    if (!gpus) return false;
    int best = 0;
    if (vkEnumeratePhysicalDevices(h->instance, &count, gpus) == VK_SUCCESS) {
        for (uint32_t i = 0; i < count; i++) {
            VkPhysicalDeviceProperties p;
            vkGetPhysicalDeviceProperties(gpus[i], &p);
            if (p.apiVersion < VK_API_VERSION_1_3) continue;
            VkPhysicalDeviceVulkan13Features modern = {
                .sType = VK_STRUCTURE_TYPE_PHYSICAL_DEVICE_VULKAN_1_3_FEATURES,
            };
            VkPhysicalDeviceFeatures2 features = {
                .sType = VK_STRUCTURE_TYPE_PHYSICAL_DEVICE_FEATURES_2,
                .pNext = &modern,
            };
            vkGetPhysicalDeviceFeatures2(gpus[i], &features);
            if (!modern.dynamicRendering || !modern.synchronization2) continue;
            uint32_t family;
            if (!device_queue(h, gpus[i], &family) || !swapchain_supported(h, gpus[i])) continue;
            int score = p.deviceType == VK_PHYSICAL_DEVICE_TYPE_DISCRETE_GPU     ? 3
                        : p.deviceType == VK_PHYSICAL_DEVICE_TYPE_INTEGRATED_GPU ? 2
                                                                                 : 1;
            if (score <= best) continue;
            h->properties = p;
            h->features = features.features;
            h->gpu = gpus[i];
            h->family = family;
            best = score;
        }
    }
    free(gpus);
    return best != 0;
}

static bool create_flight(SurfaceLinux *h, SurfaceFlight *f) {
    VkCommandPoolCreateInfo pool = {
        .sType = VK_STRUCTURE_TYPE_COMMAND_POOL_CREATE_INFO,
        .queueFamilyIndex = h->family,
        .flags = VK_COMMAND_POOL_CREATE_TRANSIENT_BIT,
    };
    if (vkCreateCommandPool(h->device, &pool, NULL, &f->pool) != VK_SUCCESS) return false;
    VkCommandBufferAllocateInfo cmd = {
        .sType = VK_STRUCTURE_TYPE_COMMAND_BUFFER_ALLOCATE_INFO,
        .commandPool = f->pool,
        .level = VK_COMMAND_BUFFER_LEVEL_PRIMARY,
        .commandBufferCount = 1,
    };
    VkFenceCreateInfo fence = {
        .sType = VK_STRUCTURE_TYPE_FENCE_CREATE_INFO,
        .flags = VK_FENCE_CREATE_SIGNALED_BIT,
    };
    VkSemaphoreCreateInfo semaphore = {.sType = VK_STRUCTURE_TYPE_SEMAPHORE_CREATE_INFO};
    return vkAllocateCommandBuffers(h->device, &cmd, &f->command) == VK_SUCCESS &&
           vkCreateFence(h->device, &fence, NULL, &f->done) == VK_SUCCESS &&
           (!h->surface ||
            vkCreateSemaphore(h->device, &semaphore, NULL, &f->acquire) == VK_SUCCESS);
}

static bool create_device(SurfaceLinux *h) {
    if (!surface_vulkan_load(true) ||
        (h->window.backend == SURFACE_WAYLAND && !vkCreateWaylandSurfaceKHR) ||
        (h->window.backend == SURFACE_X11 && !vkCreateXlibSurfaceKHR))
        return false;
    const char *extensions[] = {VK_KHR_SURFACE_EXTENSION_NAME,
                                h->window.backend == SURFACE_WAYLAND
                                    ? VK_KHR_WAYLAND_SURFACE_EXTENSION_NAME
                                    : VK_KHR_XLIB_SURFACE_EXTENSION_NAME};
    bool windowed = h->window.backend != SURFACE_HEADLESS;
    VkApplicationInfo app = {
        .sType = VK_STRUCTURE_TYPE_APPLICATION_INFO,
        .pEngineName = "Tetra Surface",
        .apiVersion = VK_API_VERSION_1_3,
    };
    VkInstanceCreateInfo instance = {
        .sType = VK_STRUCTURE_TYPE_INSTANCE_CREATE_INFO,
        .pApplicationInfo = &app,
        .enabledExtensionCount = windowed ? 2u : 0u,
        .ppEnabledExtensionNames = extensions,
    };
    if (vkCreateInstance(&instance, NULL, &h->instance) != VK_SUCCESS) return false;
    if (h->window.backend == SURFACE_WAYLAND) {
        VkWaylandSurfaceCreateInfoKHR s = {
            .sType = VK_STRUCTURE_TYPE_WAYLAND_SURFACE_CREATE_INFO_KHR,
            .display = h->window.display,
            .surface = h->window.wayland_surface,
        };
        if (vkCreateWaylandSurfaceKHR(h->instance, &s, NULL, &h->surface) != VK_SUCCESS)
            return false;
    } else if (h->window.backend == SURFACE_X11) {
        VkXlibSurfaceCreateInfoKHR s = {
            .sType = VK_STRUCTURE_TYPE_XLIB_SURFACE_CREATE_INFO_KHR,
            .dpy = h->window.display,
            .window = h->window.x11_window,
        };
        if (vkCreateXlibSurfaceKHR(h->instance, &s, NULL, &h->surface) != VK_SUCCESS) return false;
    }
    if (!select_device(h)) return false;
    float priority = 1;
    VkDeviceQueueCreateInfo queue = {
        .sType = VK_STRUCTURE_TYPE_DEVICE_QUEUE_CREATE_INFO,
        .queueFamilyIndex = h->family,
        .queueCount = 1,
        .pQueuePriorities = &priority,
    };
    VkPhysicalDeviceVulkan13Features modern = {
        .sType = VK_STRUCTURE_TYPE_PHYSICAL_DEVICE_VULKAN_1_3_FEATURES,
        .dynamicRendering = VK_TRUE,
        .synchronization2 = VK_TRUE,
    };
    const char *swapchain = VK_KHR_SWAPCHAIN_EXTENSION_NAME;
    VkDeviceCreateInfo device = {
        .sType = VK_STRUCTURE_TYPE_DEVICE_CREATE_INFO,
        .pNext = &modern,
        .queueCreateInfoCount = 1,
        .pQueueCreateInfos = &queue,
        .enabledExtensionCount = windowed ? 1u : 0u,
        .ppEnabledExtensionNames = &swapchain,
        .pEnabledFeatures = &h->features,
    };
    if (vkCreateDevice(h->gpu, &device, NULL, &h->device) != VK_SUCCESS) return false;
    vkGetDeviceQueue(h->device, h->family, 0, &h->queue);
    vkGetPhysicalDeviceMemoryProperties(h->gpu, &h->memory);
    for (int format = SURFACE_R8; format <= SURFACE_DEPTH24_STENCIL8; format <<= 1) {
        VkFormatProperties p;
        vkGetPhysicalDeviceFormatProperties(h->gpu, surface_vk_format(format), &p);
        if (p.optimalTilingFeatures) h->formats |= format;
    }
    for (uint32_t i = 0; i < h->memory.memoryHeapCount; i++) {
        if (h->memory.memoryHeaps[i].flags & VK_MEMORY_HEAP_DEVICE_LOCAL_BIT) {
            h->heap_bytes = h->memory.memoryHeaps[i].size;
            break;
        }
    }
    for (unsigned i = 0; i < SURFACE_FLIGHTS; i++) {
        if (!create_flight(h, &h->flights[i])) return false;
    }
    VkSamplerCreateInfo sampler = {
        .sType = VK_STRUCTURE_TYPE_SAMPLER_CREATE_INFO,
        .addressModeU = VK_SAMPLER_ADDRESS_MODE_CLAMP_TO_EDGE,
        .addressModeV = VK_SAMPLER_ADDRESS_MODE_CLAMP_TO_EDGE,
        .addressModeW = VK_SAMPLER_ADDRESS_MODE_CLAMP_TO_EDGE,
    };
    if (vkCreateSampler(h->device, &sampler, NULL, &h->nearest) != VK_SUCCESS) return false;
    sampler.magFilter = sampler.minFilter = VK_FILTER_LINEAR;
    return vkCreateSampler(h->device, &sampler, NULL, &h->linear) == VK_SUCCESS;
}

static int pixels(int logical, int scale) { return (logical * scale + 60) / 120; }

static int window_width(const SurfaceWindow *w) {
    return w->pixel_width ? w->pixel_width : pixels(w->width, w->scale);
}

static int window_height(const SurfaceWindow *w) {
    return w->pixel_height ? w->pixel_height : pixels(w->height, w->scale);
}

static void discard_swapchain(SurfaceLinux *h) {
    if (h->images) {
        for (uint32_t i = 0; i < h->image_count; i++) {
            if (h->images[i].ready) vkDestroySemaphore(h->device, h->images[i].ready, NULL);
        }
    }
    free(h->images);
    if (h->chain) vkDestroySwapchainKHR(h->device, h->chain, NULL);
    h->images = NULL;
    h->image_count = 0;
    h->chain = VK_NULL_HANDLE;
}

static int choose_format(SurfaceLinux *h, VkSurfaceFormatKHR *format) {
    uint32_t count = 0;
    if (vkGetPhysicalDeviceSurfaceFormatsKHR(h->gpu, h->surface, &count, NULL) != VK_SUCCESS ||
        !count || count > 4096)
        return SURFACE_UNAVAILABLE;
    VkSurfaceFormatKHR *formats = calloc(count, sizeof(*formats));
    if (!formats) return SURFACE_LIMIT;
    int score = 0;
    if (vkGetPhysicalDeviceSurfaceFormatsKHR(h->gpu, h->surface, &count, formats) == VK_SUCCESS) {
        for (uint32_t i = 0; i < count; i++) {
            VkSurfaceFormatKHR candidate = formats[i];
            if (candidate.colorSpace != VK_COLOR_SPACE_SRGB_NONLINEAR_KHR) continue;
            if (candidate.format == VK_FORMAT_UNDEFINED)
                candidate.format = VK_FORMAT_B8G8R8A8_UNORM;
            int rank = 0;
            if (candidate.format == VK_FORMAT_B8G8R8A8_UNORM ||
                candidate.format == VK_FORMAT_R8G8B8A8_UNORM)
                rank = 2;
            if (candidate.format == VK_FORMAT_B8G8R8A8_SRGB ||
                candidate.format == VK_FORMAT_R8G8B8A8_SRGB)
                rank = 1;
            if (rank <= score) continue;
            VkFormatProperties properties;
            vkGetPhysicalDeviceFormatProperties(h->gpu, candidate.format, &properties);
            if (!(properties.optimalTilingFeatures & VK_FORMAT_FEATURE_BLIT_DST_BIT)) continue;
            *format = candidate;
            score = rank;
        }
    }
    free(formats);
    return score ? SURFACE_OK : SURFACE_UNAVAILABLE;
}

static uint32_t clamp(uint32_t v, uint32_t low, uint32_t high) {
    return v < low ? low : v > high ? high : v;
}

static int create_swapchain(SurfaceLinux *h, int w, int height) {
    VkSurfaceCapabilitiesKHR caps;
    if (vkGetPhysicalDeviceSurfaceCapabilitiesKHR(h->gpu, h->surface, &caps) != VK_SUCCESS)
        return SURFACE_DEVICE_ERROR;
    if (!(caps.supportedUsageFlags & VK_IMAGE_USAGE_TRANSFER_DST_BIT)) return SURFACE_UNAVAILABLE;
    VkExtent2D extent = caps.currentExtent;
    if (extent.width == UINT32_MAX) {
        extent.width = clamp(w, caps.minImageExtent.width, caps.maxImageExtent.width);
        extent.height = clamp(height, caps.minImageExtent.height, caps.maxImageExtent.height);
    }
    if (!extent.width || !extent.height) return SURFACE_RETRY;
    VkSurfaceFormatKHR format;
    int status = choose_format(h, &format);
    if (status != SURFACE_OK) return status;
    uint32_t alpha = caps.supportedCompositeAlpha;
    uint32_t image_count = caps.minImageCount < 3u ? 3u : caps.minImageCount;
    if (caps.maxImageCount && image_count > caps.maxImageCount) image_count = caps.maxImageCount;
    VkSwapchainCreateInfoKHR info = {
        .sType = VK_STRUCTURE_TYPE_SWAPCHAIN_CREATE_INFO_KHR,
        .surface = h->surface,
        .minImageCount = image_count,
        .imageFormat = format.format,
        .imageColorSpace = format.colorSpace,
        .imageExtent = extent,
        .imageArrayLayers = 1,
        .imageUsage = VK_IMAGE_USAGE_TRANSFER_DST_BIT,
        .preTransform = caps.currentTransform,
        .compositeAlpha = alpha & (0u - alpha),
        .presentMode = VK_PRESENT_MODE_FIFO_KHR,
        .clipped = VK_TRUE,
        .oldSwapchain = h->chain,
    };
    if (h->chain && vkDeviceWaitIdle(h->device) != VK_SUCCESS) return SURFACE_DEVICE_ERROR;
    VkSwapchainKHR chain = VK_NULL_HANDLE;
    VkResult result = vkCreateSwapchainKHR(h->device, &info, NULL, &chain);
    // oldSwapchain is retired even if creation fails.
    discard_swapchain(h);
    if (result != VK_SUCCESS)
        return result == VK_ERROR_OUT_OF_DATE_KHR ? SURFACE_RETRY : SURFACE_DEVICE_ERROR;
    h->chain = chain;
    status = SURFACE_DEVICE_ERROR;
    if (vkGetSwapchainImagesKHR(h->device, chain, &h->image_count, NULL) != VK_SUCCESS ||
        !h->image_count || h->image_count > 256)
        goto fail;
    VkImage handles[256];
    if (vkGetSwapchainImagesKHR(h->device, chain, &h->image_count, handles) != VK_SUCCESS)
        goto fail;
    h->images = calloc(h->image_count, sizeof(*h->images));
    if (!h->images) goto fail;
    VkSemaphoreCreateInfo sem = {.sType = VK_STRUCTURE_TYPE_SEMAPHORE_CREATE_INFO};
    for (uint32_t i = 0; i < h->image_count; i++) {
        h->images[i].image = handles[i];
        if (vkCreateSemaphore(h->device, &sem, NULL, &h->images[i].ready) != VK_SUCCESS) goto fail;
    }
    h->extent = extent;
    h->requested_width = w;
    h->requested_height = height;
    h->dirty = false;
    return SURFACE_OK;
fail:
    discard_swapchain(h);
    return status;
}

int surface_swapchain_acquire(SurfaceLinux *h, SurfaceFlight *f, uint32_t *index) {
    if (h->window.closed) return SURFACE_CLOSED;
    int w = window_width(&h->window);
    int height = window_height(&h->window);
    if (!h->chain || h->dirty || w != h->requested_width || height != h->requested_height) {
        int status = create_swapchain(h, w, height);
        if (status != SURFACE_OK) return status;
    }
    VkResult result =
        vkAcquireNextImageKHR(h->device, h->chain, 50000000, f->acquire, VK_NULL_HANDLE, index);
    if (result == VK_SUBOPTIMAL_KHR || result == VK_ERROR_OUT_OF_DATE_KHR) h->dirty = true;
    if (result == VK_SUCCESS || result == VK_SUBOPTIMAL_KHR) return SURFACE_OK;
    if (result == VK_ERROR_OUT_OF_DATE_KHR || result == VK_TIMEOUT || result == VK_NOT_READY)
        return SURFACE_RETRY;
    return SURFACE_DEVICE_ERROR;
}

int surface_swapchain_present(SurfaceLinux *h, uint32_t index) {
    // The acquire wait protects the same image's previous present wait semaphore.
    VkPresentInfoKHR info = {
        .sType = VK_STRUCTURE_TYPE_PRESENT_INFO_KHR,
        .waitSemaphoreCount = 1,
        .pWaitSemaphores = &h->images[index].ready,
        .swapchainCount = 1,
        .pSwapchains = &h->chain,
        .pImageIndices = &index,
    };
    VkResult result = vkQueuePresentKHR(h->queue, &info);
    if (result == VK_SUBOPTIMAL_KHR || result == VK_ERROR_OUT_OF_DATE_KHR) h->dirty = true;
    if (result == VK_ERROR_OUT_OF_DATE_KHR) return SURFACE_RETRY;
    return result == VK_SUCCESS || result == VK_SUBOPTIMAL_KHR ? SURFACE_OK : SURFACE_DEVICE_ERROR;
}

static SurfaceLinux *open_backend(int mode, int width, int height, const char *title) {
    int backend = mode == SURFACE_AUTO ? SURFACE_WAYLAND : mode;
    SurfaceLinux *h = calloc(1, sizeof(*h));
    if (!h) return NULL;
    h->window = (SurfaceWindow){.backend = backend, .width = width, .height = height, .scale = 120};
    bool opened = backend == SURFACE_HEADLESS ||
                  (backend == SURFACE_WAYLAND ? surface_wayland_window(&h->window, title)
                                              : surface_x11_window(&h->window, title));
    h->adaptive = mode == SURFACE_AUTO && h->window.wayland_shm;
    if (opened && (h->adaptive || surface_require_device(h))) return h;
    surface_linux_close(h);
    return NULL;
}

int surface_linux_open(int mode, int w, int h, const uint8_t *title, size_t bytes,
                       SurfaceLinux **out) {
    if (!out || mode < SURFACE_AUTO || mode > SURFACE_HEADLESS || w < 1 || h < 1 || w > 65535 ||
        h > 65535 || bytes > 4096 ||
        (bytes && (!title || memchr(title, 0, bytes) || !surface_utf8(title, bytes))))
        return SURFACE_INVALID;
    char name[4097];
    if (bytes) memcpy(name, title, bytes);
    name[bytes] = 0;
    *out = open_backend(mode, w, h, name);
    if (!*out && mode == SURFACE_AUTO) *out = open_backend(SURFACE_X11, w, h, name);
    return *out ? SURFACE_OK : SURFACE_UNAVAILABLE;
}

static void release_device(SurfaceLinux *h) {
    if (h->device) {
        while (h->graphs) surface_graph_destroy(h->graphs);
        vkDeviceWaitIdle(h->device);
        discard_swapchain(h);
        for (unsigned i = 0; i < SURFACE_FLIGHTS; i++) {
            SurfaceFlight *f = &h->flights[i];
            if (f->pool) vkDestroyCommandPool(h->device, f->pool, NULL);
            if (f->done) vkDestroyFence(h->device, f->done, NULL);
            if (f->acquire) vkDestroySemaphore(h->device, f->acquire, NULL);
        }
        if (h->linear) vkDestroySampler(h->device, h->linear, NULL);
        if (h->nearest) vkDestroySampler(h->device, h->nearest, NULL);
        vkDestroyDevice(h->device, NULL);
    }
    if (h->surface) vkDestroySurfaceKHR(h->instance, h->surface, NULL);
    if (h->instance) vkDestroyInstance(h->instance, NULL);
    // Keep the configured window, input state and outstanding clipboard transfers.
    memset(&h->instance, 0, sizeof(*h) - offsetof(SurfaceLinux, instance));
}

bool surface_require_device(SurfaceLinux *h) {
    if (h->device) return !h->failed;
    if (create_device(h) &&
        (!h->surface ||
         create_swapchain(h, window_width(&h->window), window_height(&h->window)) >= 0))
        return true;
    release_device(h);
    return false;
}

bool surface_use_batch(SurfaceLinux *h) {
    if (!h->adaptive || h->graphs) return false;
    if (h->instance) release_device(h);
    return true;
}

void surface_linux_close(SurfaceLinux *h) {
    if (!h) return;
    release_device(h);
    surface_window_close(&h->window);
    free(h);
}

void surface_linux_info(SurfaceLinux *h, int32_t *out) {
    SurfaceWindow *w = &h->window;
    uint64_t time = surface_linux_now(), budget = h->heap_bytes;
    int width = window_width(w), height = window_height(w);
    if (h->chain && h->requested_width == width && h->requested_height == height) {
        width = (int)h->extent.width;
        height = (int)h->extent.height;
    }
    int32_t info[SURFACE_INFO_WORDS] = {
        w->backend,
        w->width,
        w->height,
        width,
        height,
        w->scale,
        w->refresh,
        (int32_t)(uint32_t)time,
        (int32_t)(uint32_t)(time >> 32),
        (int32_t)h->properties.limits.maxImageDimension2D,
        h->formats,
        (int32_t)(uint32_t)budget,
        (int32_t)(uint32_t)(budget >> 32),
        w->closed,
        h->chain ? (int32_t)h->extent.width : 0,
        h->chain ? (int32_t)h->extent.height : 0,
    };
    memcpy(out, info, sizeof(info));
}

int surface_linux_poll(SurfaceLinux *h, int timeout_ms) {
    SurfaceWindow *w = &h->window;
    if (w->closed) return SURFACE_CLOSED;
    if (timeout_ms < -1) return SURFACE_INVALID;
    if (w->count || w->overflow) timeout_ms = 0;
    return w->ops ? w->ops->poll(w, timeout_ms) : SURFACE_OK;
}

int surface_linux_event(SurfaceLinux *h, int32_t *words, uint8_t *text, size_t capacity) {
    return surface_window_next(&h->window, words, text, capacity);
}

int surface_linux_cursor(SurfaceLinux *h, int shape) {
    if (shape < SURFACE_CURSOR_DEFAULT || shape > SURFACE_CURSOR_NONE) return SURFACE_INVALID;
    SurfaceWindow *w = &h->window;
    return w->ops ? w->ops->cursor(w, shape) : SURFACE_UNAVAILABLE;
}

int surface_linux_copy(SurfaceLinux *h, const uint8_t *text, size_t bytes) {
    if (bytes > SURFACE_TEXT_LIMIT || !surface_utf8(text, bytes)) return SURFACE_INVALID;
    SurfaceWindow *w = &h->window;
    return w->ops ? w->ops->copy(w, text, bytes) : SURFACE_UNAVAILABLE;
}

int surface_linux_paste(SurfaceLinux *h) {
    SurfaceWindow *w = &h->window;
    return w->ops ? w->ops->paste(w) : SURFACE_UNAVAILABLE;
}

int surface_linux_ime(SurfaceLinux *h, bool enable, const uint8_t *text, size_t bytes, int cursor,
                      int anchor, const int32_t rect[4]) {
    if (bytes > 4000 || (bytes && memchr(text, 0, bytes)) || !surface_utf8(text, bytes) ||
        !surface_utf8_boundary(text, bytes, cursor) ||
        !surface_utf8_boundary(text, bytes, anchor) || rect[2] < 0 || rect[3] < 0)
        return SURFACE_INVALID;
    SurfaceWindow *w = &h->window;
    return w->ops ? w->ops->ime(w, enable, text, bytes, cursor, anchor, rect) : SURFACE_UNAVAILABLE;
}
