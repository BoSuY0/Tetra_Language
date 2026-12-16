#ifndef TETRA_SURFACE_LINUX_VULKAN_H
#define TETRA_SURFACE_LINUX_VULKAN_H

#define VK_NO_PROTOTYPES
#define VK_USE_PLATFORM_WAYLAND_KHR
#define VK_USE_PLATFORM_XLIB_KHR
#include <vulkan/vulkan.h>
#include <stdbool.h>

// Fixed entry points only. A missing platform extension must not disable other backends.
#define SURFACE_VK_ENTRIES(X) \
    X(BASE, vkAcquireNextImageKHR) \
    X(BASE, vkAllocateCommandBuffers) \
    X(BASE, vkAllocateDescriptorSets) \
    X(BASE, vkAllocateMemory) \
    X(BASE, vkBeginCommandBuffer) \
    X(BASE, vkBindBufferMemory) \
    X(BASE, vkCmdBindDescriptorSets) \
    X(BASE, vkCmdBindPipeline) \
    X(BASE, vkCmdClearColorImage) \
    X(BASE, vkCmdCopyBufferToImage) \
    X(BASE, vkCmdDispatch) \
    X(BASE, vkCmdPushConstants) \
    X(BASE, vkCreateBuffer) \
    X(BASE, vkCreateCommandPool) \
    X(BASE, vkCreateComputePipelines) \
    X(BASE, vkCreateDescriptorPool) \
    X(BASE, vkCreateDescriptorSetLayout) \
    X(BASE, vkCreateDevice) \
    X(BASE, vkCreateFence) \
    X(BASE, vkCreateInstance) \
    X(BASE, vkCreatePipelineLayout) \
    X(BASE, vkCreateSemaphore) \
    X(BASE, vkCreateShaderModule) \
    X(BASE, vkCreateSwapchainKHR) \
    X(WSI, vkCreateWaylandSurfaceKHR) \
    X(BASE, vkDestroyBuffer) \
    X(BASE, vkDestroyCommandPool) \
    X(BASE, vkDestroyDescriptorPool) \
    X(BASE, vkDestroyDescriptorSetLayout) \
    X(BASE, vkDestroyDevice) \
    X(BASE, vkDestroyFence) \
    X(BASE, vkDestroyInstance) \
    X(BASE, vkDestroyPipeline) \
    X(BASE, vkDestroyPipelineLayout) \
    X(BASE, vkDestroySemaphore) \
    X(BASE, vkDestroyShaderModule) \
    X(BASE, vkDestroySurfaceKHR) \
    X(BASE, vkDestroySwapchainKHR) \
    X(BASE, vkDeviceWaitIdle) \
    X(BASE, vkEndCommandBuffer) \
    X(BASE, vkEnumeratePhysicalDevices) \
    X(BASE, vkFreeMemory) \
    X(BASE, vkGetBufferMemoryRequirements) \
    X(BASE, vkGetDeviceQueue) \
    X(BASE, vkGetPhysicalDeviceMemoryProperties) \
    X(BASE, vkGetPhysicalDeviceQueueFamilyProperties) \
    X(BASE, vkGetPhysicalDeviceSurfaceCapabilitiesKHR) \
    X(BASE, vkGetPhysicalDeviceSurfaceFormatsKHR) \
    X(BASE, vkGetPhysicalDeviceSurfaceSupportKHR) \
    X(BASE, vkGetSwapchainImagesKHR) \
    X(BASE, vkMapMemory) \
    X(BASE, vkQueuePresentKHR) \
    X(BASE, vkResetFences) \
    X(BASE, vkUnmapMemory) \
    X(BASE, vkUpdateDescriptorSets) \
    X(BASE, vkWaitForFences) \
    X(CANVAS, vkCmdFillBuffer) \
    X(CANVAS, vkCmdPipelineBarrier) \
    X(CANVAS, vkQueueSubmit) \
    X(CANVAS, vkResetCommandBuffer) \
    X(GRAPH, vkBindImageMemory) \
    X(GRAPH, vkCmdBeginRendering) \
    X(GRAPH, vkCmdBindVertexBuffers) \
    X(GRAPH, vkCmdBlitImage) \
    X(GRAPH, vkCmdCopyImageToBuffer) \
    X(GRAPH, vkCmdDraw) \
    X(GRAPH, vkCmdEndRendering) \
    X(GRAPH, vkCmdPipelineBarrier2) \
    X(GRAPH, vkCmdSetScissor) \
    X(GRAPH, vkCmdSetViewport) \
    X(GRAPH, vkCreateGraphicsPipelines) \
    X(GRAPH, vkCreateImage) \
    X(GRAPH, vkCreateImageView) \
    X(GRAPH, vkCreateSampler) \
    X(WSI, vkCreateXlibSurfaceKHR) \
    X(GRAPH, vkDestroyImage) \
    X(GRAPH, vkDestroyImageView) \
    X(GRAPH, vkDestroySampler) \
    X(GRAPH, vkEnumerateDeviceExtensionProperties) \
    X(GRAPH, vkFlushMappedMemoryRanges) \
    X(GRAPH, vkGetImageMemoryRequirements) \
    X(GRAPH, vkGetPhysicalDeviceFeatures2) \
    X(GRAPH, vkGetPhysicalDeviceFormatProperties) \
    X(GRAPH, vkGetPhysicalDeviceImageFormatProperties) \
    X(GRAPH, vkGetPhysicalDeviceProperties) \
    X(GRAPH, vkInvalidateMappedMemoryRanges) \
    X(GRAPH, vkQueueSubmit2) \
    X(GRAPH, vkResetCommandPool)

#define DECLARE_ENTRY(group, name) extern PFN_##name name __attribute__((visibility("hidden")));
SURFACE_VK_ENTRIES(DECLARE_ENTRY)
#undef DECLARE_ENTRY

bool surface_vulkan_load(bool graph);

#endif
