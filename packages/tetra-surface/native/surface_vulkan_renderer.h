#ifndef TETRA_SURFACE_VULKAN_RENDERER_H
#define TETRA_SURFACE_VULKAN_RENDERER_H

#include <stdbool.h>

#include "surface_v2_vulkan_probe_spv.h"
#include "surface_vulkan_scene.h"

// The caller supplies Vulkan declarations and owns the device, queue and command buffer.
typedef struct {
    VkDescriptorSetLayout descriptors;
    VkPipelineLayout layout;
    VkPipeline pipeline;
} SurfaceScenePipeline;

typedef struct {
    VkBuffer buffer;
    VkDeviceMemory memory;
    VkDescriptorPool pool;
    VkDescriptorSet descriptors;
    uint32_t *mapped;
    VkDeviceSize capacity;
} SurfaceSceneBuffer;

static void destroy_scene_pipeline(VkDevice device, SurfaceScenePipeline *pipeline) {
    vkDestroyPipeline(device, pipeline->pipeline, NULL);
    vkDestroyPipelineLayout(device, pipeline->layout, NULL);
    vkDestroyDescriptorSetLayout(device, pipeline->descriptors, NULL);
    *pipeline = (SurfaceScenePipeline){0};
}

static bool create_scene_pipeline(VkDevice device, SurfaceScenePipeline *pipeline) {
    VkDescriptorSetLayoutBinding binding = {
        .binding = 0, .descriptorType = VK_DESCRIPTOR_TYPE_STORAGE_BUFFER,
        .descriptorCount = 1, .stageFlags = VK_SHADER_STAGE_COMPUTE_BIT,
    };
    VkDescriptorSetLayoutCreateInfo descriptors = {
        .sType = VK_STRUCTURE_TYPE_DESCRIPTOR_SET_LAYOUT_CREATE_INFO,
        .bindingCount = 1, .pBindings = &binding,
    };
    if (vkCreateDescriptorSetLayout(device, &descriptors, NULL, &pipeline->descriptors) !=
            VK_SUCCESS) return false;
    VkPushConstantRange phase = {
        .stageFlags = VK_SHADER_STAGE_COMPUTE_BIT, .size = sizeof(((SurfaceScene *)0)->phase),
    };
    VkPipelineLayoutCreateInfo layout = {
        .sType = VK_STRUCTURE_TYPE_PIPELINE_LAYOUT_CREATE_INFO,
        .setLayoutCount = 1, .pSetLayouts = &pipeline->descriptors,
        .pushConstantRangeCount = 1, .pPushConstantRanges = &phase,
    };
    if (vkCreatePipelineLayout(device, &layout, NULL, &pipeline->layout) != VK_SUCCESS) {
        goto fail;
    }
    VkShaderModuleCreateInfo shader_info = {
        .sType = VK_STRUCTURE_TYPE_SHADER_MODULE_CREATE_INFO,
        .codeSize = sizeof(tetra_vulkan_probe_spv), .pCode = tetra_vulkan_probe_spv,
    };
    VkShaderModule shader = VK_NULL_HANDLE;
    if (vkCreateShaderModule(device, &shader_info, NULL, &shader) != VK_SUCCESS) goto fail;
    VkComputePipelineCreateInfo create = {
        .sType = VK_STRUCTURE_TYPE_COMPUTE_PIPELINE_CREATE_INFO, .layout = pipeline->layout,
        .stage = {
            .sType = VK_STRUCTURE_TYPE_PIPELINE_SHADER_STAGE_CREATE_INFO,
            .stage = VK_SHADER_STAGE_COMPUTE_BIT, .module = shader, .pName = "main",
        },
    };
    VkResult result = vkCreateComputePipelines(device, VK_NULL_HANDLE, 1, &create, NULL,
        &pipeline->pipeline);
    vkDestroyShaderModule(device, shader, NULL);
    if (result == VK_SUCCESS) return true;
fail:
    destroy_scene_pipeline(device, pipeline);
    return false;
}

static void destroy_scene_buffer(VkDevice device, SurfaceSceneBuffer *target) {
    vkDestroyDescriptorPool(device, target->pool, NULL);
    if (target->mapped != NULL) vkUnmapMemory(device, target->memory);
    vkDestroyBuffer(device, target->buffer, NULL);
    vkFreeMemory(device, target->memory, NULL);
    *target = (SurfaceSceneBuffer){0};
}

static bool create_scene_buffer(VkDevice device, VkPhysicalDevice physical, VkDeviceSize bytes,
        VkFlags additional_usage, const SurfaceScenePipeline *pipeline,
        SurfaceSceneBuffer *target) {
    VkBufferCreateInfo create = {
        .sType = VK_STRUCTURE_TYPE_BUFFER_CREATE_INFO, .size = bytes,
        .usage = VK_BUFFER_USAGE_STORAGE_BUFFER_BIT | additional_usage,
        .sharingMode = VK_SHARING_MODE_EXCLUSIVE,
    };
    if (vkCreateBuffer(device, &create, NULL, &target->buffer) != VK_SUCCESS) return false;
    VkMemoryRequirements requirements;
    VkPhysicalDeviceMemoryProperties memory;
    vkGetBufferMemoryRequirements(device, target->buffer, &requirements);
    vkGetPhysicalDeviceMemoryProperties(physical, &memory);
    uint32_t type = UINT32_MAX;
    for (uint32_t i = 0; i < memory.memoryTypeCount; ++i) {
        VkMemoryPropertyFlags wanted = VK_MEMORY_PROPERTY_HOST_VISIBLE_BIT |
            VK_MEMORY_PROPERTY_HOST_COHERENT_BIT;
        VkMemoryPropertyFlags flags = memory.memoryTypes[i].propertyFlags;
        if (!(requirements.memoryTypeBits & (1u << i)) || (flags & wanted) != wanted) continue;
        if (type == UINT32_MAX) type = i;
        if (flags & VK_MEMORY_PROPERTY_HOST_CACHED_BIT) {
            type = i;
            break;
        }
    }
    if (type == UINT32_MAX) goto fail;
    VkMemoryAllocateInfo allocate = {
        .sType = VK_STRUCTURE_TYPE_MEMORY_ALLOCATE_INFO,
        .allocationSize = requirements.size, .memoryTypeIndex = type,
    };
    if (vkAllocateMemory(device, &allocate, NULL, &target->memory) != VK_SUCCESS ||
        vkBindBufferMemory(device, target->buffer, target->memory, 0) != VK_SUCCESS) goto fail;

    void *mapped = NULL;
    if (vkMapMemory(device, target->memory, 0, bytes, 0, &mapped) != VK_SUCCESS) goto fail;
    target->mapped = mapped;
    VkDescriptorPoolSize size = {.type = VK_DESCRIPTOR_TYPE_STORAGE_BUFFER, .descriptorCount = 1};
    VkDescriptorPoolCreateInfo pool = {
        .sType = VK_STRUCTURE_TYPE_DESCRIPTOR_POOL_CREATE_INFO,
        .maxSets = 1, .poolSizeCount = 1, .pPoolSizes = &size,
    };
    if (vkCreateDescriptorPool(device, &pool, NULL, &target->pool) != VK_SUCCESS) goto fail;
    VkDescriptorSetAllocateInfo set = {
        .sType = VK_STRUCTURE_TYPE_DESCRIPTOR_SET_ALLOCATE_INFO, .descriptorPool = target->pool,
        .descriptorSetCount = 1, .pSetLayouts = &pipeline->descriptors,
    };
    if (vkAllocateDescriptorSets(device, &set, &target->descriptors) != VK_SUCCESS) goto fail;
    VkDescriptorBufferInfo descriptor = {.buffer = target->buffer, .range = bytes};
    VkWriteDescriptorSet write = {
        .sType = VK_STRUCTURE_TYPE_WRITE_DESCRIPTOR_SET, .dstSet = target->descriptors,
        .descriptorCount = 1, .descriptorType = VK_DESCRIPTOR_TYPE_STORAGE_BUFFER,
        .pBufferInfo = &descriptor,
    };
    vkUpdateDescriptorSets(device, 1, &write, 0, NULL);
    target->capacity = bytes;
    return true;
fail:
    destroy_scene_buffer(device, target);
    return false;
}

static void record_scene(VkCommandBuffer command, const SurfaceScenePipeline *pipeline,
        const SurfaceSceneBuffer *target, SurfaceScene *scene) {
    vkCmdBindPipeline(command, VK_PIPELINE_BIND_POINT_COMPUTE, pipeline->pipeline);
    vkCmdBindDescriptorSets(command, VK_PIPELINE_BIND_POINT_COMPUTE, pipeline->layout, 0, 1,
        &target->descriptors, 0, NULL);
    uint32_t *phase = scene->phase;
    const uint32_t x_groups = (phase[4] + 7u) / 8u, y_groups = (phase[5] + 7u) / 8u;
    if (scene->large_shadow_count > 0u) {
        phase[0] = 1u;
        for (uint32_t shadow = 0; shadow < scene->large_shadow_count; ++shadow) {
            phase[1] = shadow;
            vkCmdPushConstants(command, pipeline->layout, VK_SHADER_STAGE_COMPUTE_BIT, 0,
                sizeof(scene->phase), phase);
            vkCmdDispatch(command, x_groups, y_groups, 1);
        }
        VkBufferMemoryBarrier barrier = {
            .sType = VK_STRUCTURE_TYPE_BUFFER_MEMORY_BARRIER,
            .srcAccessMask = VK_ACCESS_SHADER_WRITE_BIT, .dstAccessMask = VK_ACCESS_SHADER_READ_BIT,
            .srcQueueFamilyIndex = VK_QUEUE_FAMILY_IGNORED,
            .dstQueueFamilyIndex = VK_QUEUE_FAMILY_IGNORED,
            .buffer = target->buffer, .size = scene->byte_count,
        };
        vkCmdPipelineBarrier(command, VK_PIPELINE_STAGE_COMPUTE_SHADER_BIT,
            VK_PIPELINE_STAGE_COMPUTE_SHADER_BIT, 0, 0, NULL, 1, &barrier, 0, NULL);
        phase[0] = 0u;
        phase[1] = 0u;
    }
    vkCmdPushConstants(command, pipeline->layout, VK_SHADER_STAGE_COMPUTE_BIT, 0,
        sizeof(scene->phase), phase);
    vkCmdDispatch(command, x_groups, y_groups, 1);
}

#endif
