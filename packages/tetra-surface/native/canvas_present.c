#include "surface_linux_vulkan.h"
#include "surface_vulkan_wayland.h"

#include <stdbool.h>
#include <stdint.h>
#include <stdlib.h>
#include <string.h>

#include "surface_vulkan_renderer.h"

typedef struct {
    VkImage native;
    VkSemaphore drawn;
} PresentImage;

typedef struct SurfaceCanvas {
    struct wl_display *display;
    struct wl_surface *window;
    VkSurfaceKHR surface;
    VkInstance instance;
    VkPhysicalDevice adapter;
    VkDevice device;
    VkQueue queue;
    uint32_t family;
    VkCommandPool pool;
    VkCommandBuffer command;
    VkFence submitted;
    VkSemaphore acquired;
    VkSwapchainKHR chain;
    VkExtent2D extent;
    PresentImage *images;
    uint32_t image_count;
    uint32_t width, height;
    bool dirty;
    bool failed;
    SurfaceScenePipeline pipeline;
    SurfaceSceneBuffer target;
} Canvas;

typedef struct {
    const int32_t *words;
    SurfaceScene *scene;
} CanvasFrame;

static void discard_images(Canvas *c) {
    for (uint32_t i = 0; i < c->image_count; ++i) {
        PresentImage image = c->images[i];
        vkDestroySemaphore(c->device, image.drawn, NULL);
    }
    free(c->images);
    c->images = NULL;
    c->image_count = 0;
    vkDestroySwapchainKHR(c->device, c->chain, NULL);
    c->chain = VK_NULL_HANDLE;
}

static void close_canvas(Canvas *c) {
    if (c == NULL) return;
    if (c->device != VK_NULL_HANDLE) {
        (void)vkDeviceWaitIdle(c->device);
        discard_images(c);
        destroy_scene_buffer(c->device, &c->target);
        destroy_scene_pipeline(c->device, &c->pipeline);
        vkDestroyFence(c->device, c->submitted, NULL);
        vkDestroySemaphore(c->device, c->acquired, NULL);
        vkDestroyCommandPool(c->device, c->pool, NULL);
        vkDestroyDevice(c->device, NULL);
    }
    if (c->instance != VK_NULL_HANDLE) {
        vkDestroySurfaceKHR(c->instance, c->surface, NULL);
        vkDestroyInstance(c->instance, NULL);
    }
    free(c);
}


static bool select_queue(Canvas *c, VkPhysicalDevice device) {
    uint32_t count = 0;
    vkGetPhysicalDeviceQueueFamilyProperties(device, &count, NULL);
    VkQueueFamilyProperties *families = calloc(count, sizeof(*families));
    if (families == NULL) return false;
    vkGetPhysicalDeviceQueueFamilyProperties(device, &count, families);
    VkQueueFlags required = VK_QUEUE_GRAPHICS_BIT | VK_QUEUE_COMPUTE_BIT;
    for (uint32_t i = 0; i < count; ++i) {
        VkBool32 present = VK_FALSE;
        if (families[i].queueCount == 0 || (families[i].queueFlags & required) != required) {
            continue;
        }
        if (vkGetPhysicalDeviceSurfaceSupportKHR(device, i, c->surface, &present) == VK_SUCCESS &&
                present) {
            c->adapter = device;
            c->family = i;
            break;
        }
    }
    free(families);
    return c->adapter != VK_NULL_HANDLE;
}

static bool open_device(Canvas *c) {
    if (!surface_vulkan_load(false)) return false;
    const char *extensions[] = {
        VK_KHR_SURFACE_EXTENSION_NAME,
        VK_KHR_WAYLAND_SURFACE_EXTENSION_NAME,
    };
    VkInstanceCreateInfo instance = {
        .sType = VK_STRUCTURE_TYPE_INSTANCE_CREATE_INFO,
        .enabledExtensionCount = 2, .ppEnabledExtensionNames = extensions,
    };
    if (vkCreateInstance(&instance, NULL, &c->instance) != VK_SUCCESS) return false;
    VkWaylandSurfaceCreateInfoKHR surface = {
        .sType = VK_STRUCTURE_TYPE_WAYLAND_SURFACE_CREATE_INFO_KHR,
        .display = c->display, .surface = c->window,
    };
    if (vkCreateWaylandSurfaceKHR(c->instance, &surface, NULL, &c->surface) != VK_SUCCESS) {
        return false;
    }
    uint32_t count = 0;
    if (vkEnumeratePhysicalDevices(c->instance, &count, NULL) != VK_SUCCESS) return false;
    VkPhysicalDevice *devices = calloc(count, sizeof(*devices));
    if (devices == NULL) return false;
    if (vkEnumeratePhysicalDevices(c->instance, &count, devices) == VK_SUCCESS) {
        for (uint32_t i = 0; i < count && !select_queue(c, devices[i]); ++i) {}
    }
    free(devices);
    if (c->adapter == VK_NULL_HANDLE) return false;

    const float priority = 1.0f;
    VkDeviceQueueCreateInfo queue = {
        .sType = VK_STRUCTURE_TYPE_DEVICE_QUEUE_CREATE_INFO,
        .queueFamilyIndex = c->family, .queueCount = 1, .pQueuePriorities = &priority,
    };
    const char *swapchain = VK_KHR_SWAPCHAIN_EXTENSION_NAME;
    VkDeviceCreateInfo device = {
        .sType = VK_STRUCTURE_TYPE_DEVICE_CREATE_INFO,
        .queueCreateInfoCount = 1, .pQueueCreateInfos = &queue,
        .enabledExtensionCount = 1, .ppEnabledExtensionNames = &swapchain,
    };
    if (vkCreateDevice(c->adapter, &device, NULL, &c->device) != VK_SUCCESS) return false;
    vkGetDeviceQueue(c->device, c->family, 0, &c->queue);
    VkCommandPoolCreateInfo pool = {
        .sType = VK_STRUCTURE_TYPE_COMMAND_POOL_CREATE_INFO,
        .queueFamilyIndex = c->family, .flags = VK_COMMAND_POOL_CREATE_RESET_COMMAND_BUFFER_BIT,
    };
    if (vkCreateCommandPool(c->device, &pool, NULL, &c->pool) != VK_SUCCESS) return false;
    VkCommandBufferAllocateInfo commands = {
        .sType = VK_STRUCTURE_TYPE_COMMAND_BUFFER_ALLOCATE_INFO, .commandPool = c->pool,
        .commandBufferCount = 1, .level = VK_COMMAND_BUFFER_LEVEL_PRIMARY,
    };
    if (vkAllocateCommandBuffers(c->device, &commands, &c->command) != VK_SUCCESS) return false;
    VkFenceCreateInfo fence = {
        .sType = VK_STRUCTURE_TYPE_FENCE_CREATE_INFO, .flags = VK_FENCE_CREATE_SIGNALED_BIT,
    };
    VkSemaphoreCreateInfo semaphore = {.sType = VK_STRUCTURE_TYPE_SEMAPHORE_CREATE_INFO};
    return vkCreateFence(c->device, &fence, NULL, &c->submitted) == VK_SUCCESS &&
        vkCreateSemaphore(c->device, &semaphore, NULL, &c->acquired) == VK_SUCCESS &&
        create_scene_pipeline(c->device, &c->pipeline);
}

static uint32_t clamp(uint32_t value, uint32_t low, uint32_t high) {
    return value < low ? low : (value > high ? high : value);
}

static bool select_format(Canvas *c, VkSurfaceFormatKHR *selected) {
    uint32_t count = 0;
    if (vkGetPhysicalDeviceSurfaceFormatsKHR(c->adapter, c->surface, &count, NULL) != VK_SUCCESS ||
            count == 0) return false;
    VkSurfaceFormatKHR *formats = calloc(count, sizeof(*formats));
    if (formats == NULL) return false;
    VkResult result = vkGetPhysicalDeviceSurfaceFormatsKHR(c->adapter, c->surface, &count, formats);
    bool found = false;
    if (result == VK_SUCCESS) {
        // The shared scene shader emits four bytes per pixel in BGRA order.
        for (uint32_t i = 0; i < count; ++i) {
            if (formats[i].format == VK_FORMAT_B8G8R8A8_UNORM ||
                    formats[i].format == VK_FORMAT_B8G8R8A8_SRGB ||
                    formats[i].format == VK_FORMAT_UNDEFINED) {
                *selected = formats[i];
                if (selected->format == VK_FORMAT_UNDEFINED) {
                    selected->format = VK_FORMAT_B8G8R8A8_UNORM;
                }
                found = true;
                if (selected->format == VK_FORMAT_B8G8R8A8_UNORM) break;
            }
        }
    }
    free(formats);
    return found;
}

static bool set_image(Canvas *c, PresentImage *image, VkImage native) {
    image->native = native;
    VkSemaphoreCreateInfo drawn = {.sType = VK_STRUCTURE_TYPE_SEMAPHORE_CREATE_INFO};
    if (vkCreateSemaphore(c->device, &drawn, NULL, &image->drawn) != VK_SUCCESS) return false;
    return true;
}

static bool create_chain(Canvas *c) {
    VkSurfaceCapabilitiesKHR caps;
    VkImageUsageFlags usage = VK_IMAGE_USAGE_TRANSFER_DST_BIT;
    if (vkGetPhysicalDeviceSurfaceCapabilitiesKHR(c->adapter, c->surface, &caps) != VK_SUCCESS ||
            !(caps.supportedUsageFlags & usage)) return false;
    VkSurfaceFormatKHR format;
    if (!select_format(c, &format)) return false;
    c->extent = caps.currentExtent;
    if (c->extent.width == UINT32_MAX) {
        c->extent.width = clamp(c->width, caps.minImageExtent.width, caps.maxImageExtent.width);
        c->extent.height = clamp(c->height, caps.minImageExtent.height, caps.maxImageExtent.height);
    }
    if (c->extent.width == 0 || c->extent.height == 0) return false;
    uint32_t count = caps.minImageCount + 1;
    if (caps.maxImageCount != 0) count = clamp(count, caps.minImageCount, caps.maxImageCount);
    VkCompositeAlphaFlagBitsKHR alpha = VK_COMPOSITE_ALPHA_OPAQUE_BIT_KHR;
    if (!(caps.supportedCompositeAlpha & alpha)) {
        alpha = (VkCompositeAlphaFlagBitsKHR)(caps.supportedCompositeAlpha &
            (0u - caps.supportedCompositeAlpha));
    }
    VkSwapchainCreateInfoKHR create = {
        .sType = VK_STRUCTURE_TYPE_SWAPCHAIN_CREATE_INFO_KHR, .surface = c->surface,
        .minImageCount = count, .imageFormat = format.format, .imageColorSpace = format.colorSpace,
        .imageExtent = c->extent, .imageArrayLayers = 1,
        .imageUsage = usage,
        .imageSharingMode = VK_SHARING_MODE_EXCLUSIVE, .preTransform = caps.currentTransform,
        .compositeAlpha = alpha, .presentMode = VK_PRESENT_MODE_FIFO_KHR, .clipped = VK_TRUE,
    };
    if (vkCreateSwapchainKHR(c->device, &create, NULL, &c->chain) != VK_SUCCESS) return false;
    if (vkGetSwapchainImagesKHR(c->device, c->chain, &count, NULL) != VK_SUCCESS ||
            count == 0) return false;
    VkImage *native = calloc(count, sizeof(*native));
    c->images = calloc(count, sizeof(*c->images));
    bool ok = native != NULL && c->images != NULL &&
        vkGetSwapchainImagesKHR(c->device, c->chain, &count, native) == VK_SUCCESS;
    if (ok) {
        c->image_count = count;
        for (uint32_t i = 0; ok && i < count; ++i) {
            ok = set_image(c, &c->images[i], native[i]);
        }
    }
    free(native);
    return ok;
}

static VkClearColorValue rgba(uint32_t color) {
    return (VkClearColorValue){.float32 = {
        (float)(color >> 24) / 255.0f, (float)((color >> 16) & 255) / 255.0f,
        (float)((color >> 8) & 255) / 255.0f, (float)(color & 255) / 255.0f,
    }};
}

static bool record_scene_frame(Canvas *c, VkImage image, const CanvasFrame *frame) {
    SurfaceScene *scene = frame->scene;
    if (c->target.capacity < scene->byte_count) {
        destroy_scene_buffer(c->device, &c->target);
        VkBufferUsageFlags usage = VK_BUFFER_USAGE_TRANSFER_SRC_BIT |
            VK_BUFFER_USAGE_TRANSFER_DST_BIT;
        if (!create_scene_buffer(c->device, c->adapter, scene->byte_count, usage,
                &c->pipeline, &c->target)) return false;
    }
    upload_scene(c->target.mapped, frame->words, scene);

    VkDeviceSize pixel_offset = (VkDeviceSize)scene->header_words * sizeof(uint32_t);
    VkDeviceSize pixel_bytes = (VkDeviceSize)scene->pixel_count * sizeof(uint32_t);
    vkCmdFillBuffer(c->command, c->target.buffer, pixel_offset, pixel_bytes, 0);
    VkBufferMemoryBarrier pixels = {
        .sType = VK_STRUCTURE_TYPE_BUFFER_MEMORY_BARRIER,
        .srcAccessMask = VK_ACCESS_TRANSFER_WRITE_BIT,
        .dstAccessMask = VK_ACCESS_SHADER_READ_BIT | VK_ACCESS_SHADER_WRITE_BIT,
        .srcQueueFamilyIndex = VK_QUEUE_FAMILY_IGNORED,
        .dstQueueFamilyIndex = VK_QUEUE_FAMILY_IGNORED,
        .buffer = c->target.buffer, .offset = pixel_offset, .size = pixel_bytes,
    };
    vkCmdPipelineBarrier(c->command, VK_PIPELINE_STAGE_TRANSFER_BIT,
        VK_PIPELINE_STAGE_COMPUTE_SHADER_BIT, 0, 0, NULL, 1, &pixels, 0, NULL);
    record_scene(c->command, &c->pipeline, &c->target, scene);

    VkImageMemoryBarrier swap = {
        .sType = VK_STRUCTURE_TYPE_IMAGE_MEMORY_BARRIER,
        .dstAccessMask = VK_ACCESS_TRANSFER_WRITE_BIT,
        .oldLayout = VK_IMAGE_LAYOUT_UNDEFINED, .newLayout = VK_IMAGE_LAYOUT_TRANSFER_DST_OPTIMAL,
        .srcQueueFamilyIndex = VK_QUEUE_FAMILY_IGNORED,
        .dstQueueFamilyIndex = VK_QUEUE_FAMILY_IGNORED,
        .image = image, .subresourceRange = {VK_IMAGE_ASPECT_COLOR_BIT, 0, 1, 0, 1},
    };
    pixels.srcAccessMask = VK_ACCESS_TRANSFER_WRITE_BIT | VK_ACCESS_SHADER_WRITE_BIT;
    pixels.dstAccessMask = VK_ACCESS_TRANSFER_READ_BIT;
    vkCmdPipelineBarrier(c->command, VK_PIPELINE_STAGE_TRANSFER_BIT |
        VK_PIPELINE_STAGE_COMPUTE_SHADER_BIT, VK_PIPELINE_STAGE_TRANSFER_BIT,
        0, 0, NULL, 1, &pixels, 1, &swap);
    const uint32_t width = c->extent.width < scene->width ? c->extent.width : scene->width;
    const uint32_t height = c->extent.height < scene->height ? c->extent.height : scene->height;
    if (width < c->extent.width || height < c->extent.height) {
        VkClearColorValue black = rgba(0x000000ff);
        vkCmdClearColorImage(c->command, image, swap.newLayout, &black, 1, &swap.subresourceRange);
        swap.oldLayout = swap.newLayout;
        swap.srcAccessMask = VK_ACCESS_TRANSFER_WRITE_BIT;
        vkCmdPipelineBarrier(c->command, VK_PIPELINE_STAGE_TRANSFER_BIT,
            VK_PIPELINE_STAGE_TRANSFER_BIT, 0, 0, NULL, 0, NULL, 1, &swap);
    }
    VkBufferImageCopy copies = {
        .bufferOffset = pixel_offset, .bufferRowLength = scene->width,
        .imageSubresource = {VK_IMAGE_ASPECT_COLOR_BIT, 0, 0, 1},
        .imageExtent = {width, height, 1},
    };
    vkCmdCopyBufferToImage(c->command, c->target.buffer, image, swap.newLayout, 1, &copies);
    swap.oldLayout = swap.newLayout;
    swap.newLayout = VK_IMAGE_LAYOUT_PRESENT_SRC_KHR;
    swap.srcAccessMask = VK_ACCESS_TRANSFER_WRITE_BIT;
    swap.dstAccessMask = 0;
    vkCmdPipelineBarrier(c->command, VK_PIPELINE_STAGE_TRANSFER_BIT,
        VK_PIPELINE_STAGE_BOTTOM_OF_PIPE_BIT, 0, 0, NULL, 0, NULL, 1, &swap);
    return true;
}

static bool record(Canvas *c, PresentImage *image, const CanvasFrame *frame) {
    if (vkResetCommandBuffer(c->command, 0) != VK_SUCCESS) return false;
    VkCommandBufferBeginInfo begin = {
        .sType = VK_STRUCTURE_TYPE_COMMAND_BUFFER_BEGIN_INFO,
        .flags = VK_COMMAND_BUFFER_USAGE_ONE_TIME_SUBMIT_BIT,
    };
    if (vkBeginCommandBuffer(c->command, &begin) != VK_SUCCESS) return false;
    if (!record_scene_frame(c, image->native, frame)) return false;
    return vkEndCommandBuffer(c->command) == VK_SUCCESS;
}

static int32_t present_canvas(Canvas *c, const CanvasFrame *frame,
        bool (*before_present)(void *), void *context) {
    if (c->failed) return -1;
    if (c->dirty) {
        if (vkDeviceWaitIdle(c->device) != VK_SUCCESS) goto failed;
        discard_images(c);
        if (!create_chain(c)) goto failed;
        c->dirty = false;
    }
    VkResult result = vkWaitForFences(c->device, 1, &c->submitted, VK_TRUE, UINT64_MAX);
    if (result != VK_SUCCESS) goto failed;
    uint32_t index = 0;
    result = vkAcquireNextImageKHR(c->device, c->chain, 1000000000, c->acquired,
        VK_NULL_HANDLE, &index);
    if (result == VK_TIMEOUT) return 1;
    if (result == VK_ERROR_OUT_OF_DATE_KHR) {
        c->dirty = true;
        return 1; // retry this frame after rebuilding the swapchain
    }
    if (result == VK_SUBOPTIMAL_KHR) c->dirty = true;
    else if (result != VK_SUCCESS) goto failed;
    PresentImage *image = &c->images[index];
    if (!record(c, image, frame) ||
            vkResetFences(c->device, 1, &c->submitted) != VK_SUCCESS) goto failed;
    VkPipelineStageFlags stage = VK_PIPELINE_STAGE_TRANSFER_BIT;
    VkSubmitInfo submit = {
        .sType = VK_STRUCTURE_TYPE_SUBMIT_INFO,
        .waitSemaphoreCount = 1, .pWaitSemaphores = &c->acquired, .pWaitDstStageMask = &stage,
        .commandBufferCount = 1, .pCommandBuffers = &c->command,
        .signalSemaphoreCount = 1, .pSignalSemaphores = &image->drawn,
    };
    if (vkQueueSubmit(c->queue, 1, &submit, c->submitted) != VK_SUCCESS) goto failed;
    // Only reuse this semaphore once this image comes back from presentation.
    VkPresentInfoKHR present = {
        .sType = VK_STRUCTURE_TYPE_PRESENT_INFO_KHR,
        .waitSemaphoreCount = 1, .pWaitSemaphores = &image->drawn,
        .swapchainCount = 1, .pSwapchains = &c->chain, .pImageIndices = &index,
    };
    if (before_present != NULL && !before_present(context)) goto failed;
    result = vkQueuePresentKHR(c->queue, &present);
    if (result == VK_ERROR_OUT_OF_DATE_KHR || result == VK_SUBOPTIMAL_KHR) {
        c->dirty = true;
        return result == VK_ERROR_OUT_OF_DATE_KHR ? 1 : 0;
    }
    if (result == VK_SUCCESS) return 0;
failed:
    c->failed = true;
    return -1;
}

enum { WAYLAND_PRESENT_BUSY = 9 };

SurfaceCanvas *surface_vulkan_wayland_open(struct wl_display *display,
        struct wl_surface *surface, uint32_t width, uint32_t height) {
    if (display == NULL || surface == NULL || width == 0 || height == 0) return NULL;
    Canvas *canvas = calloc(1, sizeof(*canvas));
    if (canvas == NULL) return NULL;
    canvas->display = display;
    canvas->window = surface;
    canvas->width = width;
    canvas->height = height;
    if (!open_device(canvas) || !create_chain(canvas)) {
        close_canvas(canvas);
        return NULL;
    }
    return canvas;
}

void surface_vulkan_wayland_close(SurfaceCanvas *canvas) {
    close_canvas(canvas);
}

int32_t surface_vulkan_wayland_present(SurfaceCanvas *canvas, uint32_t width, uint32_t height,
        const int32_t *spec, int32_t words, bool (*before_present)(void *), void *context) {
    SurfaceScene scene;
    int32_t status = prepare_scene(spec, words, 2u, NULL, 0, &scene);
    if (status != TETRA_OK) return status;
    if (scene.width != width || scene.height != height ||
        scene.header_words != (uint32_t)words + 1) {
        return TETRA_INVALID;
    }
    if (canvas->width != width || canvas->height != height) {
        canvas->width = width;
        canvas->height = height;
        canvas->dirty = true;
    }
    CanvasFrame frame = {.words = spec, .scene = &scene};
    int32_t presented = present_canvas(canvas, &frame, before_present, context);
    if (presented == 0) return TETRA_OK;
    return presented > 0 ? WAYLAND_PRESENT_BUSY : TETRA_STATE;
}
