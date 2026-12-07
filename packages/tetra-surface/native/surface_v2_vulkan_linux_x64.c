#include "surface_v2_vulkan_minimal.h"
#include "surface_v2_vulkan_probe_spv.h"

#define TETRA_OK 0
#define TETRA_INVALID 2
#define TETRA_STATE 6
#define TETRA_UNSUPPORTED 8

static VkInstance active_instance;
static VkPhysicalDevice active_physical;
static VkDevice active_device;
static VkQueue active_queue;
static uint32_t active_family;
static int32_t active_generation;
static VkCommandPool active_command_pool;
static VkCommandBuffer active_command_buffer;
static VkDescriptorSetLayout active_descriptor_layout;
static VkPipelineLayout active_pipeline_layout;
static VkPipeline active_pipeline;
static int32_t active_pipeline_create_count;
static int32_t active_dispatch_count;
static VkBuffer active_target_buffer;
static VkDeviceMemory active_target_memory;
static VkDescriptorPool active_target_descriptor_pool;
static VkDescriptorSet active_target_descriptor_set;
static uint32_t *active_target_mapped;
static VkDeviceSize active_target_capacity;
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
    VkDescriptorSetLayout descriptor_layout = NULL;
    VkPipelineLayout pipeline_layout = NULL;
    VkShaderModule shader = NULL;
    VkPipeline pipeline = NULL;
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
    VkDescriptorSetLayoutBinding binding = {.binding = 0, .descriptorType = VK_DESCRIPTOR_TYPE_STORAGE_BUFFER, .descriptorCount = 1, .stageFlags = VK_SHADER_STAGE_COMPUTE_BIT};
    VkDescriptorSetLayoutCreateInfo descriptor_layout_info = {.sType = VK_STRUCTURE_TYPE_DESCRIPTOR_SET_LAYOUT_CREATE_INFO, .bindingCount = 1, .pBindings = &binding};
    if (vkCreateDescriptorSetLayout(device, &descriptor_layout_info, NULL, &descriptor_layout) != VK_SUCCESS || !descriptor_layout) {
        vkFreeCommandBuffers(device, command_pool, 1, &command_buffer); vkDestroyCommandPool(device, command_pool, NULL); vkDestroyDevice(device, NULL); vkDestroyInstance(instance, NULL); return TETRA_UNSUPPORTED;
    }
    VkPushConstantRange phase_range = {.stageFlags = VK_SHADER_STAGE_COMPUTE_BIT, .offset = 0, .size = 100};
    VkPipelineLayoutCreateInfo pipeline_layout_info = {.sType = VK_STRUCTURE_TYPE_PIPELINE_LAYOUT_CREATE_INFO, .setLayoutCount = 1, .pSetLayouts = &descriptor_layout, .pushConstantRangeCount = 1, .pPushConstantRanges = &phase_range};
    if (vkCreatePipelineLayout(device, &pipeline_layout_info, NULL, &pipeline_layout) != VK_SUCCESS || !pipeline_layout) {
        vkDestroyDescriptorSetLayout(device, descriptor_layout, NULL); vkFreeCommandBuffers(device, command_pool, 1, &command_buffer); vkDestroyCommandPool(device, command_pool, NULL); vkDestroyDevice(device, NULL); vkDestroyInstance(instance, NULL); return TETRA_UNSUPPORTED;
    }
    VkShaderModuleCreateInfo shader_info = {.sType = VK_STRUCTURE_TYPE_SHADER_MODULE_CREATE_INFO, .codeSize = sizeof(tetra_vulkan_probe_spv), .pCode = tetra_vulkan_probe_spv};
    if (vkCreateShaderModule(device, &shader_info, NULL, &shader) != VK_SUCCESS || !shader) {
        vkDestroyPipelineLayout(device, pipeline_layout, NULL); vkDestroyDescriptorSetLayout(device, descriptor_layout, NULL); vkFreeCommandBuffers(device, command_pool, 1, &command_buffer); vkDestroyCommandPool(device, command_pool, NULL); vkDestroyDevice(device, NULL); vkDestroyInstance(instance, NULL); return TETRA_UNSUPPORTED;
    }
    VkPipelineShaderStageCreateInfo stage = {.sType = VK_STRUCTURE_TYPE_PIPELINE_SHADER_STAGE_CREATE_INFO, .stage = VK_SHADER_STAGE_COMPUTE_BIT, .module = shader, .pName = "main"};
    VkComputePipelineCreateInfo pipeline_info = {.sType = VK_STRUCTURE_TYPE_COMPUTE_PIPELINE_CREATE_INFO, .stage = stage, .layout = pipeline_layout};
    if (vkCreateComputePipelines(device, VK_NULL_HANDLE, 1, &pipeline_info, NULL, &pipeline) != VK_SUCCESS || !pipeline) {
        vkDestroyShaderModule(device, shader, NULL); vkDestroyPipelineLayout(device, pipeline_layout, NULL); vkDestroyDescriptorSetLayout(device, descriptor_layout, NULL); vkFreeCommandBuffers(device, command_pool, 1, &command_buffer); vkDestroyCommandPool(device, command_pool, NULL); vkDestroyDevice(device, NULL); vkDestroyInstance(instance, NULL); return TETRA_UNSUPPORTED;
    }
    vkDestroyShaderModule(device, shader, NULL);
    active_generation = active_generation == 2147483647 ? 1 : active_generation + 1;
    active_instance = instance; active_physical = physical[0]; active_device = device; active_queue = queue; active_family = family;
    active_command_pool = command_pool; active_command_buffer = command_buffer;
    active_descriptor_layout = descriptor_layout; active_pipeline_layout = pipeline_layout; active_pipeline = pipeline;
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
    if (!active_device || !active_pipeline || words[0] != active_generation) return TETRA_STATE;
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
    VkDescriptorSetAllocateInfo set_info = {.sType = VK_STRUCTURE_TYPE_DESCRIPTOR_SET_ALLOCATE_INFO, .descriptorPool = descriptor_pool, .descriptorSetCount = 1, .pSetLayouts = &active_descriptor_layout};
    if (vkAllocateDescriptorSets(active_device, &set_info, &descriptor_set) != VK_SUCCESS) goto cleanup;
    VkDescriptorBufferInfo descriptor_buffer = {.buffer = buffer, .offset = 0, .range = 8};
    VkWriteDescriptorSet write = {.sType = VK_STRUCTURE_TYPE_WRITE_DESCRIPTOR_SET, .dstSet = descriptor_set, .dstBinding = 0, .descriptorCount = 1, .descriptorType = VK_DESCRIPTOR_TYPE_STORAGE_BUFFER, .pBufferInfo = &descriptor_buffer};
    vkUpdateDescriptorSets(active_device, 1, &write, 0, NULL);
    VkCommandBufferBeginInfo begin = {.sType = VK_STRUCTURE_TYPE_COMMAND_BUFFER_BEGIN_INFO, .flags = VK_COMMAND_BUFFER_USAGE_ONE_TIME_SUBMIT_BIT};
    if (vkBeginCommandBuffer(active_command_buffer, &begin) != VK_SUCCESS) goto cleanup;
    vkCmdBindPipeline(active_command_buffer, VK_PIPELINE_BIND_POINT_COMPUTE, active_pipeline);
    vkCmdBindDescriptorSets(active_command_buffer, VK_PIPELINE_BIND_POINT_COMPUTE, active_pipeline_layout, 0, 1, &descriptor_set, 0, NULL);
    uint32_t phase[2] = {0u, 0u};
    vkCmdPushConstants(active_command_buffer, active_pipeline_layout, VK_SHADER_STAGE_COMPUTE_BIT, 0, 8, phase);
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
    if (!active_device || !active_pipeline || words[0] != active_generation) return TETRA_STATE;
    if ((mode == 1u && spec_capacity < 7) || (mode == 2u && spec_capacity < 3)) return TETRA_INVALID;
    int32_t width = spec[0], height = spec[1];
    if (width <= 0 || height <= 0 || width > 4096 || height > 4096) return TETRA_INVALID;
    uint32_t dispatch_left = 0u, dispatch_top = 0u, dispatch_right = (uint32_t)width, dispatch_bottom = (uint32_t)height;
    uint32_t damage_tile_size = 0u, damage_tile_columns = 0u, damage_mask[16] = {0u};
    if (capacity >= 4 && words[3] == 2) {
        if (words[1] < 0 || words[2] < 0) return TETRA_INVALID;
        dispatch_left = (uint32_t)words[1] % 8192u;
        dispatch_top = (uint32_t)words[1] / 8192u;
        dispatch_right = (uint32_t)words[2] % 8192u;
        dispatch_bottom = (uint32_t)words[2] / 8192u;
        if (dispatch_left >= dispatch_right || dispatch_top >= dispatch_bottom || dispatch_right > (uint32_t)width || dispatch_bottom > (uint32_t)height) return TETRA_INVALID;
    } else if (capacity >= 6 && words[3] == 3) {
        if (words[4] <= 0 || words[4] > 10 || words[5] <= 0 || words[5] > 4096 || capacity < 6 + words[4] * 2) return TETRA_INVALID;
        uint32_t damage_tile_count = (uint32_t)words[4];
        damage_tile_size = (uint32_t)words[5];
        damage_tile_columns = ((uint32_t)width + damage_tile_size - 1u) / damage_tile_size;
        uint32_t damage_tile_rows = ((uint32_t)height + damage_tile_size - 1u) / damage_tile_size;
        if (damage_tile_columns == 0u || damage_tile_columns * damage_tile_rows > 256u) return TETRA_INVALID;
        dispatch_left = (uint32_t)width;
        dispatch_top = (uint32_t)height;
        dispatch_right = 0u;
        dispatch_bottom = 0u;
        for (uint32_t tile_index = 0u; tile_index < damage_tile_count; tile_index++) {
            int32_t tile_x = words[6u + tile_index * 2u], tile_y = words[7u + tile_index * 2u];
            if (tile_x < 0 || tile_y < 0) return TETRA_INVALID;
            uint32_t tile_left = (uint32_t)tile_x * damage_tile_size;
            uint32_t tile_top = (uint32_t)tile_y * damage_tile_size;
            if (tile_left >= (uint32_t)width || tile_top >= (uint32_t)height) return TETRA_INVALID;
            uint32_t tile_right = tile_left + damage_tile_size;
            uint32_t tile_bottom = tile_top + damage_tile_size;
            if (tile_right > (uint32_t)width) tile_right = (uint32_t)width;
            if (tile_bottom > (uint32_t)height) tile_bottom = (uint32_t)height;
            if (tile_left < dispatch_left) dispatch_left = tile_left;
            if (tile_top < dispatch_top) dispatch_top = tile_top;
            if (tile_right > dispatch_right) dispatch_right = tile_right;
            if (tile_bottom > dispatch_bottom) dispatch_bottom = tile_bottom;
            uint32_t linear_tile = (uint32_t)tile_y * damage_tile_columns + (uint32_t)tile_x;
            damage_mask[linear_tile / 16u] |= 1u << (linear_tile % 16u);
        }
    } else if (capacity >= 7 && words[3] == 4) {
        if (words[4] <= 0 || words[4] > 4096 || words[5] <= 0 || words[6] <= 0 || words[6] > 16 || capacity < 7 + words[6]) return TETRA_INVALID;
        damage_tile_size = (uint32_t)words[4];
        damage_tile_columns = (uint32_t)words[5];
        uint32_t mask_words = (uint32_t)words[6];
        uint32_t expected_columns = ((uint32_t)width + damage_tile_size - 1u) / damage_tile_size;
        uint32_t damage_tile_rows = ((uint32_t)height + damage_tile_size - 1u) / damage_tile_size;
        if (damage_tile_columns != expected_columns || damage_tile_columns * damage_tile_rows > mask_words * 16u) return TETRA_INVALID;
        dispatch_left = (uint32_t)width;
        dispatch_top = (uint32_t)height;
        dispatch_right = 0u;
        dispatch_bottom = 0u;
        for (uint32_t mask_word = 0u; mask_word < mask_words; mask_word++) {
            if (words[7u + mask_word] < 0 || words[7u + mask_word] > 65535) return TETRA_INVALID;
            damage_mask[mask_word] = (uint32_t)words[7u + mask_word];
        }
        for (uint32_t linear_tile = 0u; linear_tile < damage_tile_columns * damage_tile_rows; linear_tile++) {
            if (((damage_mask[linear_tile / 16u] >> (linear_tile % 16u)) & 1u) == 0u) continue;
            uint32_t tile_x = linear_tile % damage_tile_columns;
            uint32_t tile_y = linear_tile / damage_tile_columns;
            uint32_t tile_left = tile_x * damage_tile_size;
            uint32_t tile_top = tile_y * damage_tile_size;
            uint32_t tile_right = tile_left + damage_tile_size;
            uint32_t tile_bottom = tile_top + damage_tile_size;
            if (tile_right > (uint32_t)width) tile_right = (uint32_t)width;
            if (tile_bottom > (uint32_t)height) tile_bottom = (uint32_t)height;
            if (tile_left < dispatch_left) dispatch_left = tile_left;
            if (tile_top < dispatch_top) dispatch_top = tile_top;
            if (tile_right > dispatch_right) dispatch_right = tile_right;
            if (tile_bottom > dispatch_bottom) dispatch_bottom = tile_bottom;
        }
        if (dispatch_left >= dispatch_right || dispatch_top >= dispatch_bottom) return TETRA_INVALID;
    }
    uint32_t command_count = mode == 1u ? 1u : (uint32_t)spec[2];
    if (mode == 2u && (spec[2] < 0 || command_count > 1024u || spec_capacity < 3 + (int32_t)command_count * 11)) return TETRA_INVALID;
    uint32_t resource_words = 0u;
    uint32_t large_shadow_count = 0u;
    uint32_t opacity_depth = 0u;
    uint32_t scope_depth = 0u;
    uint32_t affine_scope_depth = 0u;
    uint32_t scale_transform_seen = 0u;
    uint32_t affine_transform_seen = 0u;
    for (uint32_t command = 0; command < command_count; command++) {
        uint32_t base = mode == 1u ? 2u : 3u + command * 11u;
        uint32_t rect_base = mode == 1u ? base : base + 1u;
        int32_t opcode = mode == 1u ? 1 : spec[base];
        if (opcode < 1 || opcode > 19) return TETRA_INVALID;
        if (affine_scope_depth != 0u && opcode != 2 && opcode != 3 && opcode != 4 && opcode != 7 && opcode != 8 && opcode != 9 && opcode != 10 && opcode != 11 && opcode != 12 && opcode != 13 && opcode != 14 && opcode != 17 && opcode != 19) return TETRA_INVALID;
        if ((opcode == 3 || opcode == 4) && opacity_depth != 0u) return TETRA_INVALID;
        if (opcode == 3) {
            if (scope_depth >= 8u) return TETRA_INVALID;
            scope_depth++;
        } else if (opcode == 4) {
            if (scope_depth == 0u) return TETRA_INVALID;
            if (affine_scope_depth == scope_depth) affine_scope_depth = 0u;
            scope_depth--;
        }
        if (opcode == 15) {
            if (spec[base + 1u] < 0 || spec[base + 1u] > 255 || spec[base + 2u] != 0 || spec[base + 3u] != 0 || spec[base + 4u] != 0 || spec[base + 5u] != 0 || spec[base + 6u] != 0 || spec[base + 7u] != 0 || spec[base + 8u] != 0 || spec[base + 9u] != 0 || spec[base + 10u] != 0 || opacity_depth >= 8u) return TETRA_INVALID;
            opacity_depth++;
        } else if (opcode == 16) {
            if (spec[base + 1u] != 0 || spec[base + 2u] != 0 || spec[base + 3u] != 0 || spec[base + 4u] != 0 || spec[base + 5u] != 0 || spec[base + 6u] != 0 || spec[base + 7u] != 0 || spec[base + 8u] != 0 || spec[base + 9u] != 0 || spec[base + 10u] != 0 || opacity_depth == 0u) return TETRA_INVALID;
            opacity_depth--;
        } else if (opcode == 17) {
            int32_t shadow_x = spec[base + 1u], shadow_y = spec[base + 2u], shadow_width = spec[base + 3u], shadow_height = spec[base + 4u];
            int32_t shadow_blur_opacity = spec[base + 10u];
            int32_t shadow_blur_radius = shadow_blur_opacity / 256;
            int32_t shadow_opacity = shadow_blur_opacity % 256;
            if (shadow_x < -1048576 || shadow_x > 1048576 || shadow_y < -1048576 || shadow_y > 1048576 || shadow_width <= 0 || shadow_width > 1048576 || shadow_height <= 0 || shadow_height > 1048576 || spec[base + 6u] < -1048576 || spec[base + 6u] > 1048576 || spec[base + 7u] < -1048576 || spec[base + 7u] > 1048576 || spec[base + 8u] < 0 || spec[base + 8u] > 262144 || spec[base + 9u] < 0 || spec[base + 9u] > 268435455 || shadow_blur_opacity < 0 || shadow_blur_radius > 64 || shadow_opacity < 0 || shadow_opacity > 255 || (affine_scope_depth != 0u && shadow_blur_radius > 0)) return TETRA_INVALID;
            if (shadow_blur_radius > 10 && ++large_shadow_count > 4u) return TETRA_INVALID;
        } else if (opcode == 18) {
            int32_t a = spec[base + 1u], b = spec[base + 2u], c = spec[base + 3u], d = spec[base + 4u];
            int64_t scaled_a = a / 256, scaled_b = b / 256, scaled_c = c / 256, scaled_d = d / 256;
            int64_t determinant = scaled_a * scaled_d - scaled_b * scaled_c;
            if ((b == 0 && c == 0) || a < -131072 || a > 131072 || b < -131072 || b > 131072 || c < -131072 || c > 131072 || d < -131072 || d > 131072 || determinant == 0 || spec[base + 5u] < -1048576 || spec[base + 5u] > 1048576 || spec[base + 6u] < -1048576 || spec[base + 6u] > 1048576 || spec[base + 7u] != 0 || spec[base + 8u] != 0 || spec[base + 9u] != 0 || spec[base + 10u] != 0 || affine_transform_seen != 0u || scale_transform_seen != 0u || scope_depth == 0u || affine_scope_depth != 0u) return TETRA_INVALID;
            affine_transform_seen = 1u;
            affine_scope_depth = scope_depth;
        } else if (opcode == 19) {
            int32_t chunk_x = spec[base + 1u], chunk_y = spec[base + 2u], chunk_width = spec[base + 3u], chunk_height = spec[base + 4u];
            int32_t chunk_end_value = spec[base + 9u];
            if (chunk_x < 0 || chunk_y < 0 || chunk_width < 0 || chunk_width > width || chunk_height < 0 || chunk_height > height || chunk_x > width - chunk_width || chunk_y > height - chunk_height || spec[base + 5u] != 0 || spec[base + 6u] != 0 || spec[base + 7u] != 0 || spec[base + 8u] != 0 || chunk_end_value <= (int32_t)command || chunk_end_value >= (int32_t)command_count || chunk_end_value - (int32_t)command > 8 || spec[base + 10u] != 1) return TETRA_INVALID;
            int32_t union_left = width, union_top = height, union_right = 0, union_bottom = 0;
            for (uint32_t glyph_command = command + 1u; glyph_command <= (uint32_t)chunk_end_value; glyph_command++) {
                uint32_t glyph_base = 3u + glyph_command * 11u;
                int32_t glyph_x = spec[glyph_base + 1u], glyph_y = spec[glyph_base + 2u], glyph_width = spec[glyph_base + 3u], glyph_height = spec[glyph_base + 4u];
                if (spec[glyph_base] != 14 || glyph_x < -1048576 || glyph_x > 1048576 || glyph_y < -1048576 || glyph_y > 1048576 || glyph_width < 0 || glyph_width > 32768 || glyph_height < 0 || glyph_height > 32768) return TETRA_INVALID;
                int32_t glyph_left = glyph_x < 0 ? 0 : glyph_x;
                int32_t glyph_top = glyph_y < 0 ? 0 : glyph_y;
                int32_t glyph_right = glyph_x + glyph_width;
                int32_t glyph_bottom = glyph_y + glyph_height;
                if (glyph_right > width) glyph_right = width;
                if (glyph_bottom > height) glyph_bottom = height;
                if (glyph_left < glyph_right && glyph_top < glyph_bottom) {
                    if (glyph_left < union_left) union_left = glyph_left;
                    if (glyph_top < union_top) union_top = glyph_top;
                    if (glyph_right > union_right) union_right = glyph_right;
                    if (glyph_bottom > union_bottom) union_bottom = glyph_bottom;
                }
            }
            if (union_left < union_right && union_top < union_bottom) {
                if (chunk_x != union_left || chunk_y != union_top || chunk_width != union_right - union_left || chunk_height != union_bottom - union_top) return TETRA_INVALID;
            } else if (chunk_x != 0 || chunk_y != 0 || chunk_width != 0 || chunk_height != 0) {
                return TETRA_INVALID;
            }
        } else if (opcode <= 2 || opcode == 6 || opcode == 7) {
            int32_t rect_x = spec[rect_base], rect_y = spec[rect_base + 1u], rect_width = spec[rect_base + 2u], rect_height = spec[rect_base + 3u];
            if (rect_width < 0 || rect_height < 0 || rect_x < -1048576 || rect_x > 1048576 || rect_y < -1048576 || rect_y > 1048576 || rect_width > 1048576 || rect_height > 1048576) return TETRA_INVALID;
            if (mode == 2u && opcode <= 2 && (spec[base + 6u] != 0 || spec[base + 7u] != 0 || spec[base + 8u] != 0 || spec[base + 9u] != 0)) return TETRA_INVALID;
            if ((opcode == 6 || opcode == 7) && (spec[base + 6u] < 0 || spec[base + 6u] > 4096 || spec[base + 7u] < 0 || spec[base + 7u] > 4096 || spec[base + 8u] < 0 || spec[base + 8u] > 4096 || spec[base + 9u] < 0 || spec[base + 9u] > 4096)) return TETRA_INVALID;
            if (opcode == 6 && ((uint32_t)spec[base + 5u] >> 24u) != 255u) return TETRA_INVALID;
            if (opcode == 7 && spec[base + 5u] != 0) return TETRA_INVALID;
        } else if (opcode == 3 && spec[base + 10u] == 1) {
            uint32_t matching_restore = (uint32_t)spec[base + 9u];
            uint32_t jump_depth = 1u;
            uint32_t jump_large_shadows = 0u;
            if (spec[base + 1u] < 0 || spec[base + 2u] < 0 || spec[base + 3u] <= 0 || spec[base + 4u] <= 0 || spec[base + 1u] > width - spec[base + 3u] || spec[base + 2u] > height - spec[base + 4u] || spec[base + 5u] != 0 || spec[base + 6u] != 0 || spec[base + 7u] != 0 || spec[base + 8u] < 0 || spec[base + 8u] > 4 || spec[base + 9u] <= (int32_t)command || matching_restore >= command_count) return TETRA_INVALID;
            for (uint32_t jump = command + 1u; jump <= matching_restore; jump++) {
                uint32_t jump_base = 3u + jump * 11u;
                int32_t jump_opcode = spec[jump_base];
                if (jump_opcode == 3) jump_depth++;
                else if (jump_opcode == 4) {
                    if (jump_depth == 0u) return TETRA_INVALID;
                    jump_depth--;
                    if (jump_depth == 0u && jump != matching_restore) return TETRA_INVALID;
                } else if (jump_opcode == 17 && spec[jump_base + 10u] / 256 > 10) {
                    jump_large_shadows++;
                }
            }
            if (jump_depth != 0u || spec[3u + matching_restore * 11u] != 4 || jump_large_shadows != (uint32_t)spec[base + 8u]) return TETRA_INVALID;
        } else if (opcode <= 4 && (spec[rect_base] != 0 || spec[rect_base + 1u] != 0 || spec[rect_base + 2u] != 0 || spec[rect_base + 3u] != 0 || spec[rect_base + 4u] != 0 || spec[base + 6u] != 0 || spec[base + 7u] != 0 || spec[base + 8u] != 0 || spec[base + 9u] != 0 || spec[base + 10u] != 0)) {
            return TETRA_INVALID;
        } else if (opcode == 5) {
            if (spec[base + 1u] < -1048576 || spec[base + 1u] > 1048576 || spec[base + 2u] < -1048576 || spec[base + 2u] > 1048576 || spec[base + 3u] < 1 || spec[base + 3u] > 8 || spec[base + 4u] < 1 || spec[base + 4u] > 8 || spec[base + 5u] != 0 || spec[base + 6u] != 0 || spec[base + 7u] != 0 || spec[base + 8u] != 0 || spec[base + 9u] != 0 || spec[base + 10u] != 0 || ((spec[base + 3u] != 1 || spec[base + 4u] != 1) && scale_transform_seen != 0u)) return TETRA_INVALID;
            if (spec[base + 3u] != 1 || spec[base + 4u] != 1) scale_transform_seen = 1u;
        } else if (opcode == 8) {
            int32_t rect_x = spec[base + 1u], rect_y = spec[base + 2u], rect_width = spec[base + 3u], rect_height = spec[base + 4u];
            int32_t x0 = spec[base + 5u], y0 = spec[base + 6u], x1 = spec[base + 7u], y1 = spec[base + 8u];
            if (rect_x < -1048576 || rect_x > 1048576 || rect_y < -1048576 || rect_y > 1048576 || rect_width < 0 || rect_width > 1048576 || rect_height < 0 || rect_height > 1048576 || x0 < -1048576 || x0 > 1048576 || x1 < -1048576 || x1 > 1048576 || y0 != y1 || x1 <= x0 || ((uint32_t)spec[base + 9u] & 255u) != 255u || ((uint32_t)spec[base + 10u] & 255u) != 255u) return TETRA_INVALID;
        } else if (opcode == 9) {
            if (spec[base + 1u] < -1048576 || spec[base + 1u] > 1048576 || spec[base + 2u] < -1048576 || spec[base + 2u] > 1048576 || spec[base + 3u] < 0 || spec[base + 3u] > 1048576 || spec[base + 4u] < 0 || spec[base + 4u] > 1048576 || spec[base + 6u] < 0 || spec[base + 6u] > 4096 || spec[base + 7u] < 0 || spec[base + 7u] > 4096 || spec[base + 8u] < 0 || spec[base + 8u] > 4096 || spec[base + 9u] < 0 || spec[base + 9u] > 4096 || spec[base + 10u] < 0 || spec[base + 10u] > 4096) return TETRA_INVALID;
        } else if (opcode == 10) {
            int32_t path_x = spec[base + 1u], path_y = spec[base + 2u], path_width = spec[base + 3u], path_height = spec[base + 4u];
            int32_t resource_offset = spec[base + 7u], resource_count = spec[base + 8u];
            if (path_x < -1048576 || path_x > 1048576 || path_y < -1048576 || path_y > 1048576 || path_width <= 0 || path_width > 1048576 || path_height <= 0 || path_height > 1048576 || ((uint32_t)spec[base + 5u] >> 24u) != 255u) return TETRA_INVALID;
            if (resource_count == 0) {
                if (affine_scope_depth == 0u || spec[base + 6u] < 0 || spec[base + 6u] > 4096 || spec[base + 7u] < 0 || spec[base + 7u] > 4096 || spec[base + 9u] < 0 || spec[base + 9u] > 4096 || spec[base + 10u] < 0 || spec[base + 10u] > 4096) return TETRA_INVALID;
            } else {
                if (spec[base + 6u] < 1 || spec[base + 6u] > 2 || resource_offset < 0 || resource_count < 8 || resource_count > 1024 || spec[base + 9u] != 0 || spec[base + 10u] != 0) return TETRA_INVALID;
                if ((uint32_t)resource_offset > 65536u - (uint32_t)resource_count) return TETRA_INVALID;
                uint32_t resource_end = (uint32_t)resource_offset + (uint32_t)resource_count;
                if (resource_end > resource_words) resource_words = resource_end;
            }
        } else if (opcode == 11) {
            int32_t path_x = spec[base + 1u], path_y = spec[base + 2u], path_width = spec[base + 3u], path_height = spec[base + 4u];
            int32_t resource_offset = spec[base + 7u], resource_count = spec[base + 8u];
            if (path_x < -1048576 || path_x > 1048576 || path_y < -1048576 || path_y > 1048576 || path_width <= 0 || path_width > 1048576 || path_height <= 0 || path_height > 1048576 || ((uint32_t)spec[base + 5u] >> 24u) != 255u || spec[base + 6u] <= 0 || spec[base + 6u] > 65536 || resource_offset < 0 || resource_count < 8 || resource_count > 1024 || spec[base + 9u] != 0 || spec[base + 10u] != 0) return TETRA_INVALID;
            if ((uint32_t)resource_offset > 65536u - (uint32_t)resource_count) return TETRA_INVALID;
            uint32_t resource_end = (uint32_t)resource_offset + (uint32_t)resource_count;
            if (resource_end > resource_words) resource_words = resource_end;
        } else if (opcode == 12) {
            int32_t path_x = spec[base + 1u], path_y = spec[base + 2u], path_width = spec[base + 3u], path_height = spec[base + 4u];
            int32_t resource_offset = spec[base + 7u], resource_count = spec[base + 8u];
            if (path_x < -1048576 || path_x > 1048576 || path_y < -1048576 || path_y > 1048576 || path_width <= 0 || path_width > 1048576 || path_height <= 0 || path_height > 1048576 || spec[base + 6u] < 1 || spec[base + 6u] > 2 || resource_offset < 0 || resource_count < 8 || resource_count > 1024 || spec[base + 9u] != 0 || spec[base + 10u] != 0) return TETRA_INVALID;
            if ((uint32_t)resource_offset > 65536u - (uint32_t)resource_count) return TETRA_INVALID;
            uint32_t resource_end = (uint32_t)resource_offset + (uint32_t)resource_count;
            if (resource_end > resource_words) resource_words = resource_end;
        } else if (opcode == 13) {
            int32_t image_x = spec[base + 1u], image_y = spec[base + 2u], image_width = spec[base + 3u], image_height = spec[base + 4u];
            int32_t resource_offset = spec[base + 5u], resource_count = spec[base + 6u];
            if (image_x < -1048576 || image_x > 1048576 || image_y < -1048576 || image_y > 1048576 || image_width <= 0 || image_width > 1048576 || image_height <= 0 || image_height > 1048576 || resource_offset < 0 || resource_count < 6 || resource_count > 1024 || spec[base + 7u] <= 0 || spec[base + 7u] > 32768 || spec[base + 8u] <= 0 || spec[base + 8u] > 32768 || spec[base + 9u] != spec[base + 7u] * 4 || spec[base + 10u] != 0) return TETRA_INVALID;
            if ((uint32_t)resource_offset > 65536u - (uint32_t)resource_count) return TETRA_INVALID;
            uint32_t resource_end = (uint32_t)resource_offset + (uint32_t)resource_count;
            if (resource_end > resource_words) resource_words = resource_end;
        } else if (opcode == 14) {
            int32_t glyph_x = spec[base + 1u], glyph_y = spec[base + 2u], glyph_width = spec[base + 3u], glyph_height = spec[base + 4u];
            int32_t resource_offset = spec[base + 6u], resource_count = spec[base + 7u];
            if (glyph_x < -1048576 || glyph_x > 1048576 || glyph_y < -1048576 || glyph_y > 1048576 || glyph_width < 0 || glyph_width > 32768 || glyph_height < 0 || glyph_height > 32768 || resource_offset < 0 || resource_count < 7 || resource_count > 1024 || spec[base + 8u] != glyph_width || spec[base + 9u] != glyph_height || spec[base + 10u] < glyph_width) return TETRA_INVALID;
            if ((uint32_t)resource_offset > 65536u - (uint32_t)resource_count) return TETRA_INVALID;
            uint32_t resource_end = (uint32_t)resource_offset + (uint32_t)resource_count;
            if (resource_end > resource_words) resource_words = resource_end;
        }
    }
    if (opacity_depth != 0u || scope_depth != 0u || affine_scope_depth != 0u) return TETRA_INVALID;
    if (mode == 2u && (resource_words > 65536u || spec_capacity < 3 + (int32_t)(command_count * 11u + resource_words))) return TETRA_INVALID;
    if (mode == 2u && resource_words > 0u) {
        uint32_t resource_base = 3u + command_count * 11u;
        for (uint32_t command = 0; command < command_count; command++) {
            uint32_t base = 3u + command * 11u;
            if (spec[base] != 10 && spec[base] != 11 && spec[base] != 12) continue;
            if (spec[base] == 10 && spec[base + 8u] == 0) continue;
            uint32_t blob_count = (uint32_t)spec[base + 8u];
            uint32_t blob_base = resource_base + (uint32_t)spec[base + 7u];
            if (spec[blob_base] != 826429524 || spec[blob_base + 1u] != 1 || spec[blob_base + 4u] <= 0 || spec[blob_base + 5u] <= 0 || spec[blob_base + 6u] <= 0 || spec[blob_base + 6u] > 256 || spec[blob_base + 7u] != (int32_t)blob_count) return TETRA_INVALID;
            uint32_t cursor = 8u;
            for (uint32_t path_command = 0; path_command < (uint32_t)spec[blob_base + 6u]; path_command++) {
                if (cursor > blob_count - 2u) return TETRA_INVALID;
                int32_t path_opcode = spec[blob_base + cursor];
                int32_t arg_count = spec[blob_base + cursor + 1u];
                if (((path_opcode == 1 || path_opcode == 2) && arg_count != 2) || (path_opcode == 3 && arg_count != 4) || (path_opcode == 4 && arg_count != 6) || (path_opcode == 6 && arg_count != 0) || (path_opcode != 1 && path_opcode != 2 && path_opcode != 3 && path_opcode != 4 && path_opcode != 6) || arg_count < 0 || cursor > blob_count - 2u - (uint32_t)arg_count) return TETRA_INVALID;
                cursor += 2u + (uint32_t)arg_count;
            }
            if (cursor != blob_count) return TETRA_INVALID;
        }
        for (uint32_t command = 0; command < command_count; command++) {
            uint32_t base = 3u + command * 11u;
            if (spec[base] != 13) continue;
            uint32_t record_count = (uint32_t)spec[base + 6u];
            uint32_t record_base = resource_base + (uint32_t)spec[base + 5u];
            int32_t source_width = spec[record_base + 1u], source_height = spec[record_base + 2u], source_stride = spec[record_base + 3u], byte_length = spec[record_base + 4u];
            int64_t expected_byte_length = (int64_t)source_stride * (int64_t)source_height;
            if (spec[record_base] != 1229801298 || source_width != spec[base + 7u] || source_height != spec[base + 8u] || source_stride != spec[base + 9u] || source_width <= 0 || source_height <= 0 || source_stride != source_width * 4 || byte_length <= 0 || expected_byte_length != (int64_t)byte_length || (byte_length & 3) != 0 || record_count != 5u + (uint32_t)byte_length / 4u) return TETRA_INVALID;
        }
        for (uint32_t command = 0; command < command_count; command++) {
            uint32_t base = 3u + command * 11u;
            if (spec[base] != 14) continue;
            uint32_t record_count = (uint32_t)spec[base + 7u];
            uint32_t record_base = resource_base + (uint32_t)spec[base + 6u];
            int32_t mask_width = spec[record_base + 1u], mask_height = spec[record_base + 2u], mask_stride = spec[record_base + 3u], byte_length = spec[record_base + 6u];
            int64_t expected_byte_length = (int64_t)mask_stride * (int64_t)mask_height;
            if (spec[record_base] != 1196181831 || mask_width != spec[base + 8u] || mask_height != spec[base + 9u] || mask_stride != spec[base + 10u] || mask_width < 0 || mask_height < 0 || mask_stride < mask_width || byte_length < 0 || expected_byte_length < 0 || expected_byte_length > (int64_t)byte_length || record_count != 7u + ((uint32_t)byte_length + 3u) / 4u) return TETRA_INVALID;
        }
    }
    int64_t pixel_count_64 = (int64_t)width * (int64_t)height;
    if (pixel_count_64 > 16777216 || pixel_capacity < pixel_count_64) return TETRA_INVALID;
    uint32_t pixel_count = (uint32_t)pixel_count_64;
    uint32_t header_words = mode == 1u ? 8u : 4u + command_count * 11u + resource_words;
    VkDeviceSize shadow_scratch_words = (VkDeviceSize)large_shadow_count * pixel_count;
    VkDeviceSize byte_count = ((VkDeviceSize)pixel_count + shadow_scratch_words + header_words) * 4u;
    if (large_shadow_count > 0u && byte_count > 16777216u) return TETRA_UNSUPPORTED;
    if (large_shadow_count > 0u) {
        dispatch_left = 0u;
        dispatch_top = 0u;
        dispatch_right = (uint32_t)width;
        dispatch_bottom = (uint32_t)height;
        damage_tile_size = 0u;
        damage_tile_columns = 0u;
    }
    validation_done_us = tetra_vulkan_monotonic_us();
    if (!active_target_buffer || active_target_capacity < byte_count) {
        VkBuffer buffer = VK_NULL_HANDLE;
        VkDeviceMemory memory = VK_NULL_HANDLE;
        VkDescriptorPool descriptor_pool = VK_NULL_HANDLE;
        VkDescriptorSet descriptor_set = VK_NULL_HANDLE;
        VkMemoryRequirements requirements;
        VkPhysicalDeviceMemoryProperties memory_properties;
        uint32_t *mapped = NULL;
        if (active_target_buffer) {
            if (vkDeviceWaitIdle(active_device) != VK_SUCCESS) goto cleanup;
            vkDestroyDescriptorPool(active_device, active_target_descriptor_pool, NULL);
            vkUnmapMemory(active_device, active_target_memory);
            vkFreeMemory(active_device, active_target_memory, NULL);
            vkDestroyBuffer(active_device, active_target_buffer, NULL);
            active_target_buffer = NULL; active_target_memory = NULL; active_target_descriptor_pool = NULL;
            active_target_descriptor_set = NULL; active_target_mapped = NULL; active_target_capacity = 0;
        }
        VkBufferCreateInfo buffer_info = {.sType = VK_STRUCTURE_TYPE_BUFFER_CREATE_INFO, .size = byte_count, .usage = VK_BUFFER_USAGE_STORAGE_BUFFER_BIT, .sharingMode = VK_SHARING_MODE_EXCLUSIVE};
        if (vkCreateBuffer(active_device, &buffer_info, NULL, &buffer) != VK_SUCCESS) goto target_cleanup;
        vkGetBufferMemoryRequirements(active_device, buffer, &requirements);
        vkGetPhysicalDeviceMemoryProperties(active_physical, &memory_properties);
        uint32_t memory_type = 0xffffffffu;
        for (uint32_t index = 0; index < memory_properties.memoryTypeCount; index++) {
            VkMemoryPropertyFlags wanted = VK_MEMORY_PROPERTY_HOST_VISIBLE_BIT | VK_MEMORY_PROPERTY_HOST_COHERENT_BIT;
            if (!(requirements.memoryTypeBits & (1u << index)) || (memory_properties.memoryTypes[index].propertyFlags & wanted) != wanted) continue;
            if (memory_type == 0xffffffffu) memory_type = index;
            if ((memory_properties.memoryTypes[index].propertyFlags & VK_MEMORY_PROPERTY_HOST_CACHED_BIT) != 0u) { memory_type = index; break; }
        }
        if (memory_type == 0xffffffffu) goto target_cleanup;
        VkMemoryAllocateInfo allocation = {.sType = VK_STRUCTURE_TYPE_MEMORY_ALLOCATE_INFO, .allocationSize = requirements.size, .memoryTypeIndex = memory_type};
        if (vkAllocateMemory(active_device, &allocation, NULL, &memory) != VK_SUCCESS) goto target_cleanup;
        if (vkBindBufferMemory(active_device, buffer, memory, 0) != VK_SUCCESS) goto target_cleanup;
        if (vkMapMemory(active_device, memory, 0, byte_count, 0, (void **)&mapped) != VK_SUCCESS || !mapped) goto target_cleanup;
        VkDescriptorPoolSize pool_size = {.type = VK_DESCRIPTOR_TYPE_STORAGE_BUFFER, .descriptorCount = 1};
        VkDescriptorPoolCreateInfo pool_info = {.sType = VK_STRUCTURE_TYPE_DESCRIPTOR_POOL_CREATE_INFO, .maxSets = 1, .poolSizeCount = 1, .pPoolSizes = &pool_size};
        if (vkCreateDescriptorPool(active_device, &pool_info, NULL, &descriptor_pool) != VK_SUCCESS) goto target_cleanup;
        VkDescriptorSetAllocateInfo set_info = {.sType = VK_STRUCTURE_TYPE_DESCRIPTOR_SET_ALLOCATE_INFO, .descriptorPool = descriptor_pool, .descriptorSetCount = 1, .pSetLayouts = &active_descriptor_layout};
        if (vkAllocateDescriptorSets(active_device, &set_info, &descriptor_set) != VK_SUCCESS) goto target_cleanup;
        VkDescriptorBufferInfo descriptor_buffer = {.buffer = buffer, .offset = 0, .range = byte_count};
        VkWriteDescriptorSet write = {.sType = VK_STRUCTURE_TYPE_WRITE_DESCRIPTOR_SET, .dstSet = descriptor_set, .dstBinding = 0, .descriptorCount = 1, .descriptorType = VK_DESCRIPTOR_TYPE_STORAGE_BUFFER, .pBufferInfo = &descriptor_buffer};
        vkUpdateDescriptorSets(active_device, 1, &write, 0, NULL);
        active_target_buffer = buffer; active_target_memory = memory; active_target_descriptor_pool = descriptor_pool;
        active_target_descriptor_set = descriptor_set; active_target_mapped = mapped; active_target_capacity = byte_count;
        active_target_create_count++;
        goto target_ready;
target_cleanup:
        if (descriptor_pool) vkDestroyDescriptorPool(active_device, descriptor_pool, NULL);
        if (mapped) vkUnmapMemory(active_device, memory);
        if (memory) vkFreeMemory(active_device, memory, NULL);
        if (buffer) vkDestroyBuffer(active_device, buffer, NULL);
        goto cleanup;
    } else {
        active_target_reuse_count++;
    }
target_ready:
    active_target_mapped[0] = mode; active_target_mapped[1] = (uint32_t)width; active_target_mapped[2] = (uint32_t)height;
    if (mode == 1u) {
        for (uint32_t index = 0; index < 5u; index++) active_target_mapped[3u + index] = (uint32_t)spec[2u + index];
    } else {
        active_target_mapped[3] = command_count;
        for (uint32_t index = 0; index < command_count * 11u + resource_words; index++) active_target_mapped[4u + index] = (uint32_t)spec[3u + index];
    }
    for (uint32_t index = 0; index < pixel_count; index++) active_target_mapped[header_words + index] = (uint32_t)pixels[index];
    upload_done_us = tetra_vulkan_monotonic_us();
    VkCommandBufferBeginInfo begin = {.sType = VK_STRUCTURE_TYPE_COMMAND_BUFFER_BEGIN_INFO, .flags = VK_COMMAND_BUFFER_USAGE_ONE_TIME_SUBMIT_BIT};
    if (vkBeginCommandBuffer(active_command_buffer, &begin) != VK_SUCCESS) goto cleanup;
    vkCmdBindPipeline(active_command_buffer, VK_PIPELINE_BIND_POINT_COMPUTE, active_pipeline);
    vkCmdBindDescriptorSets(active_command_buffer, VK_PIPELINE_BIND_POINT_COMPUTE, active_pipeline_layout, 0, 1, &active_target_descriptor_set, 0, NULL);
    uint32_t phase[25] = {0u, 0u, dispatch_left, dispatch_top, dispatch_right - dispatch_left, dispatch_bottom - dispatch_top, damage_tile_size, damage_tile_columns};
    for (uint32_t mask_word = 0u; mask_word < 16u; mask_word++) phase[8u + mask_word] = damage_mask[mask_word];
    phase[24] = resource_words;
    if (large_shadow_count > 0u) {
        VkBufferMemoryBarrier barrier = {.sType = VK_STRUCTURE_TYPE_BUFFER_MEMORY_BARRIER, .srcAccessMask = VK_ACCESS_SHADER_WRITE_BIT, .dstAccessMask = VK_ACCESS_SHADER_READ_BIT, .srcQueueFamilyIndex = VK_QUEUE_FAMILY_IGNORED, .dstQueueFamilyIndex = VK_QUEUE_FAMILY_IGNORED, .buffer = active_target_buffer, .offset = 0, .size = byte_count};
        phase[0] = 1u;
        for (uint32_t shadow_index = 0u; shadow_index < large_shadow_count; shadow_index++) {
            phase[1] = shadow_index;
            vkCmdPushConstants(active_command_buffer, active_pipeline_layout, VK_SHADER_STAGE_COMPUTE_BIT, 0, 100, phase);
            vkCmdDispatch(active_command_buffer, (phase[4] + 7u) / 8u, (phase[5] + 7u) / 8u, 1);
        }
        vkCmdPipelineBarrier(active_command_buffer, VK_PIPELINE_STAGE_COMPUTE_SHADER_BIT, VK_PIPELINE_STAGE_COMPUTE_SHADER_BIT, 0, 0, NULL, 1, &barrier, 0, NULL);
        phase[0] = 0u;
        phase[1] = 0u;
    }
    vkCmdPushConstants(active_command_buffer, active_pipeline_layout, VK_SHADER_STAGE_COMPUTE_BIT, 0, 100, phase);
    vkCmdDispatch(active_command_buffer, (phase[4] + 7u) / 8u, (phase[5] + 7u) / 8u, 1);
    if (vkEndCommandBuffer(active_command_buffer) != VK_SUCCESS) goto cleanup;
    VkSubmitInfo submit = {.sType = VK_STRUCTURE_TYPE_SUBMIT_INFO, .commandBufferCount = 1, .pCommandBuffers = &active_command_buffer};
    if (vkQueueSubmit(active_queue, 1, &submit, VK_NULL_HANDLE) != VK_SUCCESS || vkQueueWaitIdle(active_queue) != VK_SUCCESS) goto cleanup;
    submit_done_us = tetra_vulkan_monotonic_us();
    active_dispatch_count++;
    for (uint32_t index = 0; index < pixel_count; index++) pixels[index] = (int32_t)active_target_mapped[header_words + index];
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
    if (!active_device || !active_pipeline || words[0] != active_generation) return TETRA_STATE;
    out_words[0] = active_pipeline_create_count;
    out_words[1] = active_dispatch_count;
    out_words[2] = active_target_create_count;
    out_words[3] = active_target_reuse_count;
    out_words[4] = (int32_t)active_target_capacity;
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
    if (active_target_descriptor_pool) vkDestroyDescriptorPool(active_device, active_target_descriptor_pool, NULL);
    if (active_target_mapped) vkUnmapMemory(active_device, active_target_memory);
    if (active_target_memory) vkFreeMemory(active_device, active_target_memory, NULL);
    if (active_target_buffer) vkDestroyBuffer(active_device, active_target_buffer, NULL);
    vkDestroyPipeline(active_device, active_pipeline, NULL);
    vkDestroyPipelineLayout(active_device, active_pipeline_layout, NULL);
    vkDestroyDescriptorSetLayout(active_device, active_descriptor_layout, NULL);
    vkFreeCommandBuffers(active_device, active_command_pool, 1, &active_command_buffer);
    vkDestroyCommandPool(active_device, active_command_pool, NULL);
    vkDestroyDevice(active_device, NULL);
    vkDestroyInstance(active_instance, NULL);
    active_instance = NULL; active_physical = NULL; active_device = NULL; active_queue = NULL; active_family = 0;
    active_command_pool = NULL; active_command_buffer = NULL;
    active_descriptor_layout = NULL; active_pipeline_layout = NULL; active_pipeline = NULL;
    active_pipeline_create_count = 0; active_dispatch_count = 0;
    active_target_buffer = NULL; active_target_memory = NULL; active_target_descriptor_pool = NULL;
    active_target_descriptor_set = NULL; active_target_mapped = NULL; active_target_capacity = 0;
    active_target_create_count = 0; active_target_reuse_count = 0;
    active_last_validate_us = 0; active_last_upload_us = 0; active_last_submit_us = 0;
    active_last_readback_us = 0; active_last_native_us = 0;
    words[0] = 0;
    return TETRA_OK;
}
