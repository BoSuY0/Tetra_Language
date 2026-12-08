#ifdef TETRA_SURFACE_MANAGED_WAYLAND
#define VK_USE_PLATFORM_WAYLAND_KHR
#include "surface_vulkan_wayland.h"
#else
#define VK_USE_PLATFORM_XCB_KHR
#include <xcb/xcb.h>
#include <stdio.h>
#endif

#include <vulkan/vulkan.h>
#include <stdbool.h>
#include <stdint.h>
#include <stdlib.h>
#include <string.h>

#include "surface_vulkan_renderer.h"

typedef struct {
    int32_t x, y, width, height;
    uint32_t rgba;
} Rectangle;

typedef struct {
    VkImage native;
#ifndef TETRA_SURFACE_MANAGED_WAYLAND
    VkImageView view;
    VkFramebuffer framebuffer;
#endif
    VkSemaphore drawn;
} PresentImage;

typedef struct SurfaceCanvas {
#ifdef TETRA_SURFACE_MANAGED_WAYLAND
    struct wl_display *display;
    struct wl_surface *window;
#else
    xcb_connection_t *connection;
    xcb_window_t window;
#endif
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
#ifndef TETRA_SURFACE_MANAGED_WAYLAND
    VkRenderPass pass;
#endif
    VkExtent2D extent;
    PresentImage *images;
    uint32_t image_count;
    uint32_t width, height;
    bool scenes;
    bool dirty;
    bool failed;
    SurfaceScenePipeline pipeline;
    SurfaceSceneBuffer target;
} Canvas;

typedef struct {
    const int32_t *words;
    uint32_t background, count;
    SurfaceScene *scene;
} CanvasFrame;

static void discard_images(Canvas *c) {
    for (uint32_t i = 0; i < c->image_count; ++i) {
        PresentImage image = c->images[i];
        vkDestroySemaphore(c->device, image.drawn, NULL);
#ifndef TETRA_SURFACE_MANAGED_WAYLAND
        vkDestroyFramebuffer(c->device, image.framebuffer, NULL);
        vkDestroyImageView(c->device, image.view, NULL);
#endif
    }
    free(c->images);
    c->images = NULL;
    c->image_count = 0;
#ifndef TETRA_SURFACE_MANAGED_WAYLAND
    vkDestroyRenderPass(c->device, c->pass, NULL);
    c->pass = VK_NULL_HANDLE;
#endif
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
#ifndef TETRA_SURFACE_MANAGED_WAYLAND
    if (c->connection != NULL) {
        if (c->window != XCB_WINDOW_NONE) xcb_destroy_window(c->connection, c->window);
        xcb_disconnect(c->connection);
    }
#endif
    free(c);
}

#ifndef TETRA_SURFACE_MANAGED_WAYLAND
static bool open_window(Canvas *c, const char *title, uint32_t title_bytes) {
    int monitor = 0;
    c->connection = xcb_connect(NULL, &monitor);
    if (c->connection == NULL || xcb_connection_has_error(c->connection)) return false;
    xcb_screen_iterator_t iter = xcb_setup_roots_iterator(xcb_get_setup(c->connection));
    while (monitor-- > 0 && iter.rem > 0) xcb_screen_next(&iter);
    if (iter.rem == 0) return false;
    xcb_screen_t *screen = iter.data;
    c->window = xcb_generate_id(c->connection);
    uint32_t event_mask = XCB_EVENT_MASK_STRUCTURE_NOTIFY;
    xcb_void_cookie_t opened = xcb_create_window_checked(c->connection, XCB_COPY_FROM_PARENT,
        c->window, screen->root, 0, 0, (uint16_t)c->width, (uint16_t)c->height, 0,
        XCB_WINDOW_CLASS_INPUT_OUTPUT, screen->root_visual, XCB_CW_EVENT_MASK, &event_mask);
    xcb_generic_error_t *error = xcb_request_check(c->connection, opened);
    if (error != NULL) {
        free(error);
        return false;
    }
    xcb_change_property(c->connection, XCB_PROP_MODE_REPLACE, c->window, XCB_ATOM_WM_NAME,
        XCB_ATOM_STRING, 8, title_bytes, title);
    xcb_map_window(c->connection, c->window);
    return xcb_flush(c->connection) > 0;
}
#endif

static bool select_queue(Canvas *c, VkPhysicalDevice device) {
    uint32_t count = 0;
    vkGetPhysicalDeviceQueueFamilyProperties(device, &count, NULL);
    VkQueueFamilyProperties *families = calloc(count, sizeof(*families));
    if (families == NULL) return false;
    vkGetPhysicalDeviceQueueFamilyProperties(device, &count, families);
    VkQueueFlags required = VK_QUEUE_GRAPHICS_BIT;
    if (c->scenes) required |= VK_QUEUE_COMPUTE_BIT;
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
    const char *extensions[] = {
        VK_KHR_SURFACE_EXTENSION_NAME,
#ifdef TETRA_SURFACE_MANAGED_WAYLAND
        VK_KHR_WAYLAND_SURFACE_EXTENSION_NAME,
#else
        VK_KHR_XCB_SURFACE_EXTENSION_NAME,
#endif
    };
    VkInstanceCreateInfo instance = {
        .sType = VK_STRUCTURE_TYPE_INSTANCE_CREATE_INFO,
        .enabledExtensionCount = 2, .ppEnabledExtensionNames = extensions,
    };
    if (vkCreateInstance(&instance, NULL, &c->instance) != VK_SUCCESS) return false;
#ifdef TETRA_SURFACE_MANAGED_WAYLAND
    VkWaylandSurfaceCreateInfoKHR surface = {
        .sType = VK_STRUCTURE_TYPE_WAYLAND_SURFACE_CREATE_INFO_KHR,
        .display = c->display, .surface = c->window,
    };
    if (vkCreateWaylandSurfaceKHR(c->instance, &surface, NULL, &c->surface) != VK_SUCCESS) {
        return false;
    }
#else
    VkXcbSurfaceCreateInfoKHR surface = {
        .sType = VK_STRUCTURE_TYPE_XCB_SURFACE_CREATE_INFO_KHR,
        .connection = c->connection, .window = c->window,
    };
    if (vkCreateXcbSurfaceKHR(c->instance, &surface, NULL, &c->surface) != VK_SUCCESS) return false;
#endif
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
        (!c->scenes || create_scene_pipeline(c->device, &c->pipeline));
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
    if (result == VK_SUCCESS && c->scenes) {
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
    } else if (result == VK_SUCCESS && count != 0) {
        *selected = formats[0];
        for (uint32_t i = 0; i < count; ++i) {
            if (formats[i].format == VK_FORMAT_B8G8R8A8_UNORM ||
                    formats[i].format == VK_FORMAT_R8G8B8A8_UNORM) {
                *selected = formats[i];
                break;
            }
        }
        if (selected->format == VK_FORMAT_UNDEFINED) selected->format = VK_FORMAT_B8G8R8A8_UNORM;
        found = true;
    }
    free(formats);
    return found;
}

#ifndef TETRA_SURFACE_MANAGED_WAYLAND
static bool create_pass(Canvas *c, VkFormat format) {
    VkAttachmentDescription attachment = {
        .format = format, .samples = VK_SAMPLE_COUNT_1_BIT,
        .loadOp = VK_ATTACHMENT_LOAD_OP_CLEAR, .storeOp = VK_ATTACHMENT_STORE_OP_STORE,
        .stencilLoadOp = VK_ATTACHMENT_LOAD_OP_DONT_CARE,
        .stencilStoreOp = VK_ATTACHMENT_STORE_OP_DONT_CARE,
        .initialLayout = VK_IMAGE_LAYOUT_UNDEFINED,
        .finalLayout = VK_IMAGE_LAYOUT_PRESENT_SRC_KHR,
    };
    VkAttachmentReference color = {0, VK_IMAGE_LAYOUT_COLOR_ATTACHMENT_OPTIMAL};
    VkSubpassDescription subpass = {
        .pipelineBindPoint = VK_PIPELINE_BIND_POINT_GRAPHICS,
        .colorAttachmentCount = 1, .pColorAttachments = &color,
    };
    VkSubpassDependency acquire = {
        .srcSubpass = VK_SUBPASS_EXTERNAL, .dstSubpass = 0,
        .srcStageMask = VK_PIPELINE_STAGE_COLOR_ATTACHMENT_OUTPUT_BIT,
        .dstStageMask = VK_PIPELINE_STAGE_COLOR_ATTACHMENT_OUTPUT_BIT,
        .dstAccessMask = VK_ACCESS_COLOR_ATTACHMENT_WRITE_BIT,
    };
    VkRenderPassCreateInfo pass = {
        .sType = VK_STRUCTURE_TYPE_RENDER_PASS_CREATE_INFO,
        .attachmentCount = 1, .pAttachments = &attachment, .subpassCount = 1,
        .pSubpasses = &subpass, .dependencyCount = 1, .pDependencies = &acquire,
    };
    return vkCreateRenderPass(c->device, &pass, NULL, &c->pass) == VK_SUCCESS;
}
#endif

static bool set_image(Canvas *c, PresentImage *image, VkImage native, VkFormat format) {
    image->native = native;
    VkSemaphoreCreateInfo drawn = {.sType = VK_STRUCTURE_TYPE_SEMAPHORE_CREATE_INFO};
    if (vkCreateSemaphore(c->device, &drawn, NULL, &image->drawn) != VK_SUCCESS) return false;
#ifdef TETRA_SURFACE_MANAGED_WAYLAND
    (void)format;
    return true;
#else
    if (c->scenes) return true;
    VkImageViewCreateInfo view = {
        .sType = VK_STRUCTURE_TYPE_IMAGE_VIEW_CREATE_INFO, .image = native,
        .viewType = VK_IMAGE_VIEW_TYPE_2D, .format = format,
        .subresourceRange = {VK_IMAGE_ASPECT_COLOR_BIT, 0, 1, 0, 1},
    };
    if (vkCreateImageView(c->device, &view, NULL, &image->view) != VK_SUCCESS) return false;
    VkFramebufferCreateInfo framebuffer = {
        .sType = VK_STRUCTURE_TYPE_FRAMEBUFFER_CREATE_INFO,
        .renderPass = c->pass, .attachmentCount = 1, .pAttachments = &image->view,
        .width = c->extent.width, .height = c->extent.height, .layers = 1,
    };
    return vkCreateFramebuffer(c->device, &framebuffer, NULL, &image->framebuffer) == VK_SUCCESS;
#endif
}

static bool create_chain(Canvas *c) {
    VkSurfaceCapabilitiesKHR caps;
    VkImageUsageFlags usage = c->scenes ? VK_IMAGE_USAGE_TRANSFER_DST_BIT :
        VK_IMAGE_USAGE_COLOR_ATTACHMENT_BIT;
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
#ifndef TETRA_SURFACE_MANAGED_WAYLAND
    if (!c->scenes && !create_pass(c, format.format)) return false;
#endif
    if (vkGetSwapchainImagesKHR(c->device, c->chain, &count, NULL) != VK_SUCCESS ||
            count == 0) return false;
    VkImage *native = calloc(count, sizeof(*native));
    c->images = calloc(count, sizeof(*c->images));
    bool ok = native != NULL && c->images != NULL &&
        vkGetSwapchainImagesKHR(c->device, c->chain, &count, native) == VK_SUCCESS;
    if (ok) {
        c->image_count = count;
        for (uint32_t i = 0; ok && i < count; ++i) {
            ok = set_image(c, &c->images[i], native[i], format.format);
        }
    }
    free(native);
    return ok;
}

#ifndef TETRA_SURFACE_MANAGED_WAYLAND
static Canvas *open_canvas(uint32_t width, uint32_t height,
        const char *title, uint32_t title_bytes, bool scenes) {
    Canvas *c = calloc(1, sizeof(*c));
    if (c == NULL) return NULL;
    c->width = width;
    c->height = height;
    c->scenes = scenes;
    if (!open_window(c, title, title_bytes) || !open_device(c) || !create_chain(c)) {
        close_canvas(c);
        return NULL;
    }
    return c;
}
#endif

static VkClearColorValue rgba(uint32_t color) {
    return (VkClearColorValue){.float32 = {
        (float)(color >> 24) / 255.0f, (float)((color >> 16) & 255) / 255.0f,
        (float)((color >> 8) & 255) / 255.0f, (float)(color & 255) / 255.0f,
    }};
}

#ifndef TETRA_SURFACE_MANAGED_WAYLAND
static void record_rectangles(Canvas *c, PresentImage *image, const CanvasFrame *frame) {
    VkClearValue clear = {.color = rgba(frame->background)};
    VkRenderPassBeginInfo pass = {
        .sType = VK_STRUCTURE_TYPE_RENDER_PASS_BEGIN_INFO,
        .renderPass = c->pass, .framebuffer = image->framebuffer,
        .renderArea = {{0, 0}, c->extent}, .clearValueCount = 1, .pClearValues = &clear,
    };
    vkCmdBeginRenderPass(c->command, &pass, VK_SUBPASS_CONTENTS_INLINE);
    for (uint32_t i = 0; i < frame->count; ++i) {
        const int32_t *words = frame->words + 5 * i;
        const Rectangle r = {words[0], words[1], words[2], words[3], (uint32_t)words[4]};
        int64_t left = r.x < 0 ? 0 : r.x, top = r.y < 0 ? 0 : r.y;
        int64_t right = (int64_t)r.x + r.width, bottom = (int64_t)r.y + r.height;
        if (right > c->extent.width) right = c->extent.width;
        if (bottom > c->extent.height) bottom = c->extent.height;
        if (right <= left || bottom <= top) continue;
        VkClearAttachment fill = {VK_IMAGE_ASPECT_COLOR_BIT, 0, {.color = rgba(r.rgba)}};
        VkClearRect clip = {{{(int32_t)left, (int32_t)top},
            {(uint32_t)(right-left), (uint32_t)(bottom-top)}}, 0, 1};
        vkCmdClearAttachments(c->command, 1, &fill, 1, &clip);
    }
    vkCmdEndRenderPass(c->command);
}
#endif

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
#ifndef TETRA_SURFACE_MANAGED_WAYLAND
    if (frame->scene == NULL) record_rectangles(c, image, frame);
    else
#endif
    if (!record_scene_frame(c, image->native, frame)) return false;
    return vkEndCommandBuffer(c->command) == VK_SUCCESS;
}

#ifndef TETRA_SURFACE_MANAGED_WAYLAND
static void check_window(Canvas *c) {
    xcb_generic_event_t *event;
    while ((event = xcb_poll_for_event(c->connection)) != NULL) {
        uint8_t kind = event->response_type & 0x7f;
        if (kind == XCB_CONFIGURE_NOTIFY) {
            xcb_configure_notify_event_t *size = (void *)event;
            if (size->width != c->width || size->height != c->height) {
                c->width = size->width;
                c->height = size->height;
                c->dirty = true;
            }
        } else if (kind == XCB_DESTROY_NOTIFY) {
            c->failed = true;
        }
        free(event);
    }
}
#endif

static int32_t present_canvas(Canvas *c, const CanvasFrame *frame,
        bool (*before_present)(void *), void *context) {
    if (c->failed) return -1;
#ifndef TETRA_SURFACE_MANAGED_WAYLAND
    check_window(c);
    if (c->failed) return -1;
#endif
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
    VkPipelineStageFlags stage = c->scenes ? VK_PIPELINE_STAGE_TRANSFER_BIT :
        VK_PIPELINE_STAGE_COLOR_ATTACHMENT_OUTPUT_BIT;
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

#ifdef TETRA_SURFACE_MANAGED_WAYLAND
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
    canvas->scenes = true;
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
#else
// The Capsule uses this C boundary to keep the OS linker away from the
// authenticated memory runtime. Transfer only draw commands, never pixels.
int32_t tetra_canvas_serve(void) {
    uint32_t header[4];
    if (fread(header, sizeof(header), 1, stdin) != 1) return 1;
    const bool scenes = header[0] == 0x32534354;
    const uint32_t max_axis = scenes ? SURFACE_SCENE_MAX_AXIS : UINT16_MAX;
    if ((!scenes && header[0] != 0x31534354) || header[1] == 0 || header[1] > max_axis ||
            header[2] == 0 || header[2] > max_axis || header[3] > UINT16_MAX) return 1;
    char *title = malloc((size_t)header[3] + 1);
    if (title == NULL) return 2;
    if (fread(title, 1, header[3], stdin) != header[3]) {
        free(title);
        return 1;
    }
    const char *mode = getenv("TETRA_SURFACE_HEADLESS");
    const bool headless = mode != NULL && strcmp(mode, "1") == 0;
    Canvas *canvas = headless ? NULL : open_canvas(header[1], header[2], title, header[3], scenes);
    free(title);
    if (canvas == NULL && !headless) return 2;
    const size_t max_words = scenes ? SURFACE_SCENE_MAX_WORDS : 5u * 65536u;
    int32_t *words = malloc(max_words * sizeof(*words));
    bool presented = false;
    int32_t status = words == NULL ? 2 : 0;
    while (status == 0) {
        SurfaceScene scene;
        CanvasFrame frame = {.words = words};
        uint32_t prefix[2];
        size_t prefix_size = scenes ? sizeof(uint32_t) : sizeof(prefix);
        size_t size = fread(prefix, 1, prefix_size, stdin);
        if (size == 0 && feof(stdin)) break;
        if (size != prefix_size || (scenes && (prefix[0] < 3 || prefix[0] > max_words)) ||
                (!scenes && prefix[1] > 65536)) {
            status = 1;
            break;
        }
        uint32_t count = scenes ? prefix[0] : 5u * prefix[1];
        if (fread(words, sizeof(*words), count, stdin) != count) {
            status = 1;
            break;
        }
        if (scenes) {
            if (prepare_scene(words, (int32_t)count, 2u, NULL, 0, &scene) != TETRA_OK ||
                    scene.width != header[1] || scene.height != header[2] ||
                    scene.header_words != count + 1) {
                status = 1;
                break;
            }
            frame.scene = &scene;
        } else {
            frame.background = prefix[0];
            frame.count = prefix[1];
        }
        if (!headless) {
            int32_t result = 1;
            for (int attempt = 0; attempt < 8 && result == 1; ++attempt) {
                result = present_canvas(canvas, &frame, NULL, NULL);
            }
            if (result != 0) status = 3;
        }
        presented = true;
    }
    free(words);
    close_canvas(canvas);
    if (status == 0 && presented) {
        puts(headless ? "Tetra Surface headless commands OK" :
            "Tetra Surface Vulkan presentation OK");
    }
    return status;
}
#endif
