#include "surface_v2_vulkan_minimal.h"
#include "surface_vulkan_renderer.h"

static VkInstance active_instance;
static VkPhysicalDevice active_physical;
static VkDevice active_device;
static VkQueue active_queue;
static uint32_t active_family;
static int32_t active_generation;
static VkCommandPool active_command_pool;
static VkCommandBuffer active_command_buffer;
static SurfaceScenePipeline active_scene_pipeline;
static SurfaceSceneBuffer active_scene_buffer;
static int32_t active_pipeline_create_count;
static int32_t active_dispatch_count;
static int32_t active_target_create_count;
static int32_t active_target_reuse_count;
static int32_t active_last_validate_us;
static int32_t active_last_upload_us;
static int32_t active_last_submit_us;
static int32_t active_last_readback_us;
static int32_t active_last_native_us;

typedef struct {
    long seconds;
    long nanoseconds;
} tetra_vulkan_timespec;

static int64_t tetra_vulkan_monotonic_us(void) {
    tetra_vulkan_timespec value;
    long result;
    __asm__ volatile(
        "syscall"
        : "=a"(result)
        : "a"(228L), "D"(1L), "S"((long)&value)
        : "rcx", "r11", "memory"
    );
    if (result < 0) return -1;
    return (int64_t)value.seconds * 1000000 + value.nanoseconds / 1000;
}

static int32_t tetra_vulkan_duration_us(int64_t start, int64_t finish) {
    if (start < 0 || finish < start) return 0;
    int64_t duration = finish - start;
    return duration > 2147483647 ? 2147483647 : (int32_t)duration;
}

int32_t __tetra_surface_v2_vulkan_abi_version(void) { return 1; }

int32_t __tetra_surface_v2_vulkan_probe(int32_t *out_words, int32_t capacity) {
    uint32_t version = 0;
    if (!out_words || capacity < 1) return TETRA_INVALID;
    out_words[0] = 0;
    if (vkEnumerateInstanceVersion(&version) != VK_SUCCESS || version == 0) return TETRA_UNSUPPORTED;
    out_words[0] = (int32_t)version;
    return TETRA_OK;
}

int32_t __tetra_surface_v2_vulkan_device_create(int32_t *out_words, int32_t capacity) {
    VkApplicationInfo app = {VK_STRUCTURE_TYPE_APPLICATION_INFO, NULL, "Tetra Surface 2", 1, "Tetra", 1, VK_API_VERSION_1_0};
    VkInstanceCreateInfo instance_info = {VK_STRUCTURE_TYPE_INSTANCE_CREATE_INFO, NULL, 0, &app, 0, NULL, 0, NULL};
    VkPhysicalDevice physical[16];
    VkQueueFamilyProperties families[32];
    uint32_t physical_count = 16;
    uint32_t family_count = 32;
    uint32_t family = 0xffffffffu;
    float priority = 1.0f;
    VkDeviceQueueCreateInfo queue_info;
    VkDeviceCreateInfo device_info;
    VkInstance instance = NULL;
    VkDevice device = NULL;
    VkQueue queue = NULL;
    VkCommandPool command_pool = NULL;
    VkCommandBuffer command_buffer = NULL;
    if (!out_words || capacity < 4) return TETRA_INVALID;
    out_words[0] = out_words[1] = out_words[2] = out_words[3] = 0;
    if (active_device) return TETRA_STATE;
    if (vkCreateInstance(&instance_info, NULL, &instance) != VK_SUCCESS || !instance) return TETRA_UNSUPPORTED;
    if (vkEnumeratePhysicalDevices(instance, &physical_count, physical) != VK_SUCCESS || physical_count == 0 || physical_count > 16) {
        vkDestroyInstance(instance, NULL);
        return TETRA_UNSUPPORTED;
    }
    vkGetPhysicalDeviceQueueFamilyProperties(physical[0], &family_count, families);
    if (family_count == 0 || family_count > 32) {
        vkDestroyInstance(instance, NULL);
        return TETRA_UNSUPPORTED;
    }
    for (uint32_t index = 0; index < family_count; index++) {
        VkFlags required = VK_QUEUE_GRAPHICS_BIT | VK_QUEUE_COMPUTE_BIT;
        if ((families[index].queueFlags & required) == required && families[index].queueCount > 0) { family = index; break; }
    }
    if (family == 0xffffffffu) {
        vkDestroyInstance(instance, NULL);
        return TETRA_UNSUPPORTED;
    }
    queue_info = (VkDeviceQueueCreateInfo){VK_STRUCTURE_TYPE_DEVICE_QUEUE_CREATE_INFO, NULL, 0, family, 1, &priority};
    device_info = (VkDeviceCreateInfo){VK_STRUCTURE_TYPE_DEVICE_CREATE_INFO, NULL, 0, 1, &queue_info, 0, NULL, 0, NULL, NULL};
    if (vkCreateDevice(physical[0], &device_info, NULL, &device) != VK_SUCCESS || !device) {
        vkDestroyInstance(instance, NULL);
        return TETRA_UNSUPPORTED;
    }
    vkGetDeviceQueue(device, family, 0, &queue);
    if (!queue) {
        vkDestroyDevice(device, NULL);
        vkDestroyInstance(instance, NULL);
        return TETRA_UNSUPPORTED;
    }
    VkCommandPoolCreateInfo pool_info = {
        .sType = VK_STRUCTURE_TYPE_COMMAND_POOL_CREATE_INFO,
        .flags = VK_COMMAND_POOL_CREATE_RESET_COMMAND_BUFFER_BIT,
        .queueFamilyIndex = family,
    };
    if (vkCreateCommandPool(device, &pool_info, NULL, &command_pool) != VK_SUCCESS || !command_pool) {
        vkDestroyDevice(device, NULL); vkDestroyInstance(instance, NULL); return TETRA_UNSUPPORTED;
    }
    VkCommandBufferAllocateInfo allocate_info = {VK_STRUCTURE_TYPE_COMMAND_BUFFER_ALLOCATE_INFO, NULL, command_pool, 0, 1};
    if (vkAllocateCommandBuffers(device, &allocate_info, &command_buffer) != VK_SUCCESS || !command_buffer) {
        vkDestroyCommandPool(device, command_pool, NULL); vkDestroyDevice(device, NULL); vkDestroyInstance(instance, NULL); return TETRA_UNSUPPORTED;
    }
    if (!create_scene_pipeline(device, &active_scene_pipeline)) {
        vkDestroyCommandPool(device, command_pool, NULL);
        vkDestroyDevice(device, NULL);
        vkDestroyInstance(instance, NULL);
        return TETRA_UNSUPPORTED;
    }
    active_generation = active_generation == 2147483647 ? 1 : active_generation + 1;
    active_instance = instance; active_physical = physical[0]; active_device = device; active_queue = queue; active_family = family;
    active_command_pool = command_pool; active_command_buffer = command_buffer;
    active_pipeline_create_count = 1; active_dispatch_count = 0;
    out_words[0] = active_generation;
    out_words[1] = (int32_t)physical_count;
    out_words[2] = (int32_t)family;
    out_words[3] = 1;
    return TETRA_OK;
}

int32_t __tetra_surface_v2_vulkan_submit_empty(int32_t *words, int32_t capacity) {
    VkCommandBufferBeginInfo begin = {VK_STRUCTURE_TYPE_COMMAND_BUFFER_BEGIN_INFO, NULL, VK_COMMAND_BUFFER_USAGE_ONE_TIME_SUBMIT_BIT, NULL};
    VkSubmitInfo submit = {VK_STRUCTURE_TYPE_SUBMIT_INFO, NULL, 0, NULL, NULL, 1, &active_command_buffer, 0, NULL};
    if (!words || capacity < 1) return TETRA_INVALID;
    if (!active_device || !active_command_buffer || words[0] != active_generation) return TETRA_STATE;
    if (vkBeginCommandBuffer(active_command_buffer, &begin) != VK_SUCCESS) return TETRA_UNSUPPORTED;
    if (vkEndCommandBuffer(active_command_buffer) != VK_SUCCESS) return TETRA_UNSUPPORTED;
    if (vkQueueSubmit(active_queue, 1, &submit, NULL) != VK_SUCCESS) return TETRA_UNSUPPORTED;
    if (vkQueueWaitIdle(active_queue) != VK_SUCCESS) return TETRA_UNSUPPORTED;
    if (vkResetCommandBuffer(active_command_buffer, 0) != VK_SUCCESS) return TETRA_UNSUPPORTED;
    return TETRA_OK;
}

int32_t __tetra_surface_v2_vulkan_shader_probe(int32_t *words, int32_t capacity) {
    VkShaderModuleCreateInfo info = {VK_STRUCTURE_TYPE_SHADER_MODULE_CREATE_INFO, NULL, 0, sizeof(tetra_vulkan_probe_spv), tetra_vulkan_probe_spv};
    VkShaderModule module = NULL;
    if (!words || capacity < 1) return TETRA_INVALID;
    if (!active_device || words[0] != active_generation) return TETRA_STATE;
    if (vkCreateShaderModule(active_device, &info, NULL, &module) != VK_SUCCESS || !module) return TETRA_UNSUPPORTED;
    vkDestroyShaderModule(active_device, module, NULL);
    return TETRA_OK;
}

int32_t __tetra_surface_v2_vulkan_compute_probe(int32_t *words, int32_t capacity, int32_t *out_words, int32_t out_capacity) {
    VkBuffer buffer = VK_NULL_HANDLE;
    VkDeviceMemory memory = VK_NULL_HANDLE;
    VkDescriptorPool descriptor_pool = VK_NULL_HANDLE;
    VkDescriptorSet descriptor_set = VK_NULL_HANDLE;
    VkMemoryRequirements requirements;
    VkPhysicalDeviceMemoryProperties memory_properties;
    void *mapped = NULL;
    int32_t status = TETRA_UNSUPPORTED;
    if (!words || capacity < 1 || !out_words || out_capacity < 1) return TETRA_INVALID;
    if (!active_device || !active_scene_pipeline.pipeline || words[0] != active_generation) return TETRA_STATE;
    out_words[0] = 0;
    VkBufferCreateInfo buffer_info = {.sType = VK_STRUCTURE_TYPE_BUFFER_CREATE_INFO, .size = 8, .usage = VK_BUFFER_USAGE_STORAGE_BUFFER_BIT, .sharingMode = VK_SHARING_MODE_EXCLUSIVE};
    if (vkCreateBuffer(active_device, &buffer_info, NULL, &buffer) != VK_SUCCESS) goto cleanup;
    vkGetBufferMemoryRequirements(active_device, buffer, &requirements);
    vkGetPhysicalDeviceMemoryProperties(active_physical, &memory_properties);
    uint32_t memory_type = 0xffffffffu;
    for (uint32_t index = 0; index < memory_properties.memoryTypeCount; index++) {
        VkMemoryPropertyFlags wanted = VK_MEMORY_PROPERTY_HOST_VISIBLE_BIT | VK_MEMORY_PROPERTY_HOST_COHERENT_BIT;
        if ((requirements.memoryTypeBits & (1u << index)) && (memory_properties.memoryTypes[index].propertyFlags & wanted) == wanted) { memory_type = index; break; }
    }
    if (memory_type == 0xffffffffu) goto cleanup;
    VkMemoryAllocateInfo allocation = {.sType = VK_STRUCTURE_TYPE_MEMORY_ALLOCATE_INFO, .allocationSize = requirements.size, .memoryTypeIndex = memory_type};
    if (vkAllocateMemory(active_device, &allocation, NULL, &memory) != VK_SUCCESS) goto cleanup;
    if (vkBindBufferMemory(active_device, buffer, memory, 0) != VK_SUCCESS) goto cleanup;
    if (vkMapMemory(active_device, memory, 0, 8, 0, &mapped) != VK_SUCCESS || !mapped) goto cleanup;
    ((volatile uint32_t *)mapped)[0] = 3u;
    ((volatile uint32_t *)mapped)[1] = 0u;

    VkDescriptorPoolSize pool_size = {.type = VK_DESCRIPTOR_TYPE_STORAGE_BUFFER, .descriptorCount = 1};
    VkDescriptorPoolCreateInfo pool_info = {.sType = VK_STRUCTURE_TYPE_DESCRIPTOR_POOL_CREATE_INFO, .maxSets = 1, .poolSizeCount = 1, .pPoolSizes = &pool_size};
    if (vkCreateDescriptorPool(active_device, &pool_info, NULL, &descriptor_pool) != VK_SUCCESS) goto cleanup;
    VkDescriptorSetAllocateInfo set_info = {
        .sType = VK_STRUCTURE_TYPE_DESCRIPTOR_SET_ALLOCATE_INFO, .descriptorPool = descriptor_pool,
        .descriptorSetCount = 1, .pSetLayouts = &active_scene_pipeline.descriptors,
    };
    if (vkAllocateDescriptorSets(active_device, &set_info, &descriptor_set) != VK_SUCCESS) goto cleanup;
    VkDescriptorBufferInfo descriptor_buffer = {.buffer = buffer, .offset = 0, .range = 8};
    VkWriteDescriptorSet write = {.sType = VK_STRUCTURE_TYPE_WRITE_DESCRIPTOR_SET, .dstSet = descriptor_set, .dstBinding = 0, .descriptorCount = 1, .descriptorType = VK_DESCRIPTOR_TYPE_STORAGE_BUFFER, .pBufferInfo = &descriptor_buffer};
    vkUpdateDescriptorSets(active_device, 1, &write, 0, NULL);
    VkCommandBufferBeginInfo begin = {.sType = VK_STRUCTURE_TYPE_COMMAND_BUFFER_BEGIN_INFO, .flags = VK_COMMAND_BUFFER_USAGE_ONE_TIME_SUBMIT_BIT};
    if (vkBeginCommandBuffer(active_command_buffer, &begin) != VK_SUCCESS) goto cleanup;
    vkCmdBindPipeline(active_command_buffer, VK_PIPELINE_BIND_POINT_COMPUTE,
        active_scene_pipeline.pipeline);
    vkCmdBindDescriptorSets(active_command_buffer, VK_PIPELINE_BIND_POINT_COMPUTE,
        active_scene_pipeline.layout, 0, 1, &descriptor_set, 0, NULL);
    uint32_t phase[2] = {0u, 0u};
    vkCmdPushConstants(active_command_buffer, active_scene_pipeline.layout,
        VK_SHADER_STAGE_COMPUTE_BIT, 0, sizeof(phase), phase);
    vkCmdDispatch(active_command_buffer, 1, 1, 1);
    if (vkEndCommandBuffer(active_command_buffer) != VK_SUCCESS) goto cleanup;
    VkSubmitInfo submit = {.sType = VK_STRUCTURE_TYPE_SUBMIT_INFO, .commandBufferCount = 1, .pCommandBuffers = &active_command_buffer};
    if (vkQueueSubmit(active_queue, 1, &submit, VK_NULL_HANDLE) != VK_SUCCESS || vkQueueWaitIdle(active_queue) != VK_SUCCESS) goto cleanup;
    active_dispatch_count++;
    if (((volatile uint32_t *)mapped)[1] != 0x78563412u) goto cleanup;
    out_words[0] = (int32_t)0x78563412u;
    status = TETRA_OK;
cleanup:
    (void)vkResetCommandBuffer(active_command_buffer, 0);
    if (descriptor_pool) vkDestroyDescriptorPool(active_device, descriptor_pool, NULL);
    if (mapped) vkUnmapMemory(active_device, memory);
    if (memory) vkFreeMemory(active_device, memory, NULL);
    if (buffer) vkDestroyBuffer(active_device, buffer, NULL);
    return status;
}

static int32_t tetra_surface_v2_vulkan_render_bgra(int32_t *words, int32_t capacity, int32_t *spec, int32_t spec_capacity, int32_t *pixels, int32_t pixel_capacity, uint32_t mode) {
    int32_t status = TETRA_UNSUPPORTED;
    int64_t native_started_us = tetra_vulkan_monotonic_us();
    int64_t validation_done_us = -1, upload_done_us = -1, submit_done_us = -1, readback_done_us = -1;
    if (!words || capacity < 1 || !spec || !pixels || (mode != 1u && mode != 2u)) return TETRA_INVALID;
    if (!active_device || !active_scene_pipeline.pipeline || words[0] != active_generation) return TETRA_STATE;
    SurfaceScene scene;
    int32_t validation = prepare_scene(spec, spec_capacity, mode, words, capacity, &scene);
    if (validation != TETRA_OK) return validation;
    if (pixel_capacity < (int32_t)scene.pixel_count) return TETRA_INVALID;
    const VkDeviceSize byte_count = scene.byte_count;
    validation_done_us = tetra_vulkan_monotonic_us();
    if (active_scene_buffer.capacity < byte_count) {
        if (active_scene_buffer.buffer != VK_NULL_HANDLE &&
                vkDeviceWaitIdle(active_device) != VK_SUCCESS) goto cleanup;
        destroy_scene_buffer(active_device, &active_scene_buffer);
        if (!create_scene_buffer(active_device, active_physical, byte_count, 0,
                &active_scene_pipeline, &active_scene_buffer)) goto cleanup;
        active_target_create_count++;
    } else {
        active_target_reuse_count++;
    }
    upload_scene(active_scene_buffer.mapped, spec, &scene);
    for (uint32_t i = 0; i < scene.pixel_count; ++i) {
        active_scene_buffer.mapped[scene.header_words + i] = (uint32_t)pixels[i];
    }
    upload_done_us = tetra_vulkan_monotonic_us();
    VkCommandBufferBeginInfo begin = {.sType = VK_STRUCTURE_TYPE_COMMAND_BUFFER_BEGIN_INFO, .flags = VK_COMMAND_BUFFER_USAGE_ONE_TIME_SUBMIT_BIT};
    if (vkBeginCommandBuffer(active_command_buffer, &begin) != VK_SUCCESS) goto cleanup;
    record_scene(active_command_buffer, &active_scene_pipeline, &active_scene_buffer, &scene);
    if (vkEndCommandBuffer(active_command_buffer) != VK_SUCCESS) goto cleanup;
    VkSubmitInfo submit = {.sType = VK_STRUCTURE_TYPE_SUBMIT_INFO, .commandBufferCount = 1, .pCommandBuffers = &active_command_buffer};
    if (vkQueueSubmit(active_queue, 1, &submit, VK_NULL_HANDLE) != VK_SUCCESS || vkQueueWaitIdle(active_queue) != VK_SUCCESS) goto cleanup;
    submit_done_us = tetra_vulkan_monotonic_us();
    active_dispatch_count++;
    for (uint32_t i = 0; i < scene.pixel_count; ++i) {
        pixels[i] = (int32_t)active_scene_buffer.mapped[scene.header_words + i];
    }
    readback_done_us = tetra_vulkan_monotonic_us();
    active_last_validate_us = tetra_vulkan_duration_us(native_started_us, validation_done_us);
    active_last_upload_us = tetra_vulkan_duration_us(validation_done_us, upload_done_us);
    active_last_submit_us = tetra_vulkan_duration_us(upload_done_us, submit_done_us);
    active_last_readback_us = tetra_vulkan_duration_us(submit_done_us, readback_done_us);
    active_last_native_us = tetra_vulkan_duration_us(native_started_us, readback_done_us);
    status = TETRA_OK;
cleanup:
    (void)vkResetCommandBuffer(active_command_buffer, 0);
    return status;
}

int32_t __tetra_surface_v2_vulkan_fill_bgra(int32_t *words, int32_t capacity, int32_t *spec, int32_t spec_capacity, int32_t *pixels, int32_t pixel_capacity) {
    return tetra_surface_v2_vulkan_render_bgra(words, capacity, spec, spec_capacity, pixels, pixel_capacity, 1u);
}

int32_t __tetra_surface_v2_vulkan_fill_bgra_batch(int32_t *words, int32_t capacity, int32_t *spec, int32_t spec_capacity, int32_t *pixels, int32_t pixel_capacity) {
    return tetra_surface_v2_vulkan_render_bgra(words, capacity, spec, spec_capacity, pixels, pixel_capacity, 2u);
}

int32_t __tetra_surface_v2_vulkan_stats(int32_t *words, int32_t capacity, int32_t *out_words, int32_t out_capacity) {
    if (!words || capacity < 1 || !out_words || out_capacity < 5) return TETRA_INVALID;
    if (!active_device || !active_scene_pipeline.pipeline || words[0] != active_generation) return TETRA_STATE;
    out_words[0] = active_pipeline_create_count;
    out_words[1] = active_dispatch_count;
    out_words[2] = active_target_create_count;
    out_words[3] = active_target_reuse_count;
    out_words[4] = (int32_t)active_scene_buffer.capacity;
    if (out_capacity >= 10) {
        out_words[5] = active_last_validate_us;
        out_words[6] = active_last_upload_us;
        out_words[7] = active_last_submit_us;
        out_words[8] = active_last_readback_us;
        out_words[9] = active_last_native_us;
    }
    return TETRA_OK;
}

int32_t __tetra_surface_v2_vulkan_device_destroy(int32_t *words, int32_t capacity) {
    if (!words || capacity < 1) return TETRA_INVALID;
    if (!active_device || words[0] != active_generation) return TETRA_STATE;
    (void)vkDeviceWaitIdle(active_device);
    destroy_scene_buffer(active_device, &active_scene_buffer);
    destroy_scene_pipeline(active_device, &active_scene_pipeline);
    vkFreeCommandBuffers(active_device, active_command_pool, 1, &active_command_buffer);
    vkDestroyCommandPool(active_device, active_command_pool, NULL);
    vkDestroyDevice(active_device, NULL);
    vkDestroyInstance(active_instance, NULL);
    active_instance = NULL; active_physical = NULL; active_device = NULL; active_queue = NULL; active_family = 0;
    active_command_pool = NULL; active_command_buffer = NULL;
    active_pipeline_create_count = 0; active_dispatch_count = 0;
    active_target_create_count = 0; active_target_reuse_count = 0;
    active_last_validate_us = 0; active_last_upload_us = 0; active_last_submit_us = 0;
    active_last_readback_us = 0; active_last_native_us = 0;
    words[0] = 0;
    return TETRA_OK;
}
