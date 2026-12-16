#include "surface_linux_vulkan.h"
#include "surface_linux_graph.h"

#include <limits.h>
#include <stdlib.h>
#include <string.h>

enum {
    MAX_RESOURCES = 4096,
    MAX_PASSES = 1024,
    MAX_EDGES = 32768,
    MAX_BINDINGS = 32,
    MAX_COLORS = 8,
    MAX_ATTRIBUTES = 16,
    MAX_PUSH = 256
};

typedef struct {
    int width, height, samples, format, uses;
} Texture;

typedef struct {
    VkImageLayout layout;
    VkPipelineStageFlags2 stages;
    VkAccessFlags2 access;
    bool ready;
} ImageState;

typedef struct {
    Texture desc;
    VkFormat format;
    VkImageAspectFlags aspect;
    VkImage image;
    VkImageView view;
    VkDeviceMemory memory;
    ImageState current, pending;
    uint64_t epoch;
} Image;

typedef struct {
    Image *image;
    SurfaceAtlas *atlas;
    int first, last, writer;
    bool imported;
} Resource;

typedef struct {
    Image *image;
    VkDescriptorType type;
    int binding, kind;
    size_t size;
    bool linear;
} Binding;

typedef struct Chunk {
    SurfaceBuffer buffer;
    struct Chunk *next;
    VkDeviceSize used;
    unsigned quiet;
} Chunk;

typedef struct {
    VkBuffer buffer;
    VkDeviceSize offset;
} Slice;

typedef struct {
    Slice vertices, uniform[MAX_BINDINGS];
    uint8_t push[MAX_PUSH];
    uint64_t epoch;
    uint32_t vertex_count;
    bool pushed;
} PassData;

typedef struct {
    VkShaderModule shaders[3];
    char entry[3][64];
    VkPipeline pipeline;
    VkPipelineLayout layout;
    VkDescriptorSetLayout sets_layout;
    VkDescriptorSet sets[SURFACE_FLIGHTS];
    Binding bindings[MAX_BINDINGS];
    Image *colors[MAX_COLORS], *depth;
    VkVertexInputAttributeDescription attributes[MAX_ATTRIBUTES];
    unsigned color_count, binding_count, attribute_count;
    int flags, x, y, z, push_size, stride;
    Texture target;
    VkShaderStageFlags stages;
    bool compute;
    PassData data;
} Pass;

struct SurfaceGraph {
    SurfaceLinux *host;
    SurfaceGraph *next;
    Resource *resources;
    Image *images;
    Pass *passes;
    Chunk *scratch[SURFACE_FLIGHTS];
    SurfaceBuffer readback;
    VkDescriptorPool descriptors;
    unsigned pass_count, resource_count, image_count;
    int present;
    VkFilter blit_filter;
    VkDeviceSize used, limit;
    uint64_t epoch, submitted, committed_epoch;
    bool sealed, broken;
};

static VkImageAspectFlags aspect(int format) {
    if (format == SURFACE_DEPTH24_STENCIL8)
        return VK_IMAGE_ASPECT_DEPTH_BIT | VK_IMAGE_ASPECT_STENCIL_BIT;
    if (format == SURFACE_DEPTH16 || format == SURFACE_DEPTH32_FLOAT)
        return VK_IMAGE_ASPECT_DEPTH_BIT;
    return VK_IMAGE_ASPECT_COLOR_BIT;
}

static bool same_texture(Texture a, Texture b) {
    return a.width == b.width && a.height == b.height && a.samples == b.samples &&
           a.format == b.format && a.uses == b.uses;
}

static VkImageUsageFlags image_use(Texture t) {
    VkImageUsageFlags result = 0;
    if (t.uses & SURFACE_COLOR) result |= VK_IMAGE_USAGE_COLOR_ATTACHMENT_BIT;
    if (t.uses & SURFACE_DEPTH) result |= VK_IMAGE_USAGE_DEPTH_STENCIL_ATTACHMENT_BIT;
    if (t.uses & SURFACE_STORAGE) result |= VK_IMAGE_USAGE_STORAGE_BIT;
    if (t.uses & (SURFACE_SAMPLE | SURFACE_BACKDROP)) result |= VK_IMAGE_USAGE_SAMPLED_BIT;
    return result;
}

static bool create_image(SurfaceLinux *h, Image *image, VkImageUsageFlags extra) {
    Texture t = image->desc;
    image->format = surface_vk_format(t.format);
    image->aspect = aspect(t.format);
    bool depth = image->aspect & VK_IMAGE_ASPECT_DEPTH_BIT;
    if (t.width < 1 || t.height < 1 || t.samples < 1 || t.samples > 64 ||
        (t.samples & (t.samples - 1)) || image->format == VK_FORMAT_UNDEFINED || !t.uses ||
        (t.uses & ~31) || (depth && (t.uses & 26)) || (!depth && (t.uses & SURFACE_DEPTH)))
        return false;
    VkImageUsageFlags usage = image_use(t) | extra;
    VkImageFormatProperties properties;
    if (vkGetPhysicalDeviceImageFormatProperties(h->gpu, image->format, VK_IMAGE_TYPE_2D,
                                                 VK_IMAGE_TILING_OPTIMAL, usage, 0,
                                                 &properties) != VK_SUCCESS ||
        (uint32_t)t.width > properties.maxExtent.width ||
        (uint32_t)t.height > properties.maxExtent.height ||
        !(properties.sampleCounts & (VkSampleCountFlags)t.samples))
        return false;
    VkImageCreateInfo info = {
        .sType = VK_STRUCTURE_TYPE_IMAGE_CREATE_INFO,
        .imageType = VK_IMAGE_TYPE_2D,
        .format = image->format,
        .extent = {(uint32_t)t.width, (uint32_t)t.height, 1},
        .mipLevels = 1,
        .arrayLayers = 1,
        .samples = (VkSampleCountFlagBits)t.samples,
        .usage = usage,
    };
    if (vkCreateImage(h->device, &info, NULL, &image->image) != VK_SUCCESS) return false;
    VkMemoryRequirements requirements;
    vkGetImageMemoryRequirements(h->device, image->image, &requirements);
    uint32_t memory =
        surface_memory_type(h, requirements.memoryTypeBits, 0, VK_MEMORY_PROPERTY_DEVICE_LOCAL_BIT);
    VkMemoryAllocateInfo allocation = {
        .sType = VK_STRUCTURE_TYPE_MEMORY_ALLOCATE_INFO,
        .allocationSize = requirements.size,
        .memoryTypeIndex = memory,
    };
    if (memory == UINT32_MAX ||
        vkAllocateMemory(h->device, &allocation, NULL, &image->memory) != VK_SUCCESS ||
        vkBindImageMemory(h->device, image->image, image->memory, 0) != VK_SUCCESS)
        return false;
    VkImageViewCreateInfo view = {
        .sType = VK_STRUCTURE_TYPE_IMAGE_VIEW_CREATE_INFO,
        .image = image->image,
        .viewType = VK_IMAGE_VIEW_TYPE_2D,
        .format = image->format,
        .subresourceRange = {depth ? VK_IMAGE_ASPECT_DEPTH_BIT : image->aspect, 0, 1, 0, 1},
    };
    return vkCreateImageView(h->device, &view, NULL, &image->view) == VK_SUCCESS;
}

static void destroy_pass(VkDevice d, Pass *pass) {
    if (pass->pipeline) vkDestroyPipeline(d, pass->pipeline, NULL);
    if (pass->layout) vkDestroyPipelineLayout(d, pass->layout, NULL);
    if (pass->sets_layout) vkDestroyDescriptorSetLayout(d, pass->sets_layout, NULL);
    for (int i = 0; i < 3; i++) {
        if (pass->shaders[i]) vkDestroyShaderModule(d, pass->shaders[i], NULL);
    }
}

static void free_chunk(SurfaceLinux *h, Chunk **link) {
    Chunk *chunk = *link;
    *link = chunk->next;
    surface_buffer_destroy(h, &chunk->buffer);
    free(chunk);
}

void surface_graph_destroy(SurfaceGraph *g) {
    if (!g) return;
    SurfaceLinux *h = g->host;
    surface_graph_cancel(g);
    if (g->submitted) vkDeviceWaitIdle(h->device);
    for (SurfaceGraph **link = &h->graphs; *link; link = &(*link)->next) {
        if (*link != g) continue;
        *link = g->next;
        break;
    }
    if (g->descriptors) vkDestroyDescriptorPool(h->device, g->descriptors, NULL);
    for (unsigned i = 0; g->passes && i < g->pass_count; i++)
        destroy_pass(h->device, &g->passes[i]);
    for (unsigned i = 0; g->resources && i < g->resource_count; i++) {
        if (g->resources[i].atlas) surface_atlas_destroy(g->resources[i].atlas);
    }
    for (unsigned i = 0; g->images && i < g->image_count; i++) {
        Image *im = &g->images[i];
        if (im->view) vkDestroyImageView(h->device, im->view, NULL);
        if (im->image) vkDestroyImage(h->device, im->image, NULL);
        if (im->memory) vkFreeMemory(h->device, im->memory, NULL);
    }
    for (unsigned i = 0; i < SURFACE_FLIGHTS; i++)
        while (g->scratch[i]) free_chunk(h, &g->scratch[i]);
    surface_buffer_destroy(h, &g->readback);
    free(g->passes);
    free(g->images);
    free(g->resources);
    free(g);
}

static Binding *find_binding(Pass *p, int index) {
    for (unsigned i = 0; i < p->binding_count; i++) {
        if (p->bindings[i].binding == index) return &p->bindings[i];
    }
    return NULL;
}

static Binding *add_binding(Pass *p, int index) {
    if (index < 0 || p->binding_count == MAX_BINDINGS || find_binding(p, index)) return NULL;
    Binding *b = &p->bindings[p->binding_count++];
    b->binding = index;
    return b;
}

static bool attach(Pass *p, Image *im) {
    if (!p->target.samples) p->target = im->desc;
    return p->target.width == im->desc.width && p->target.height == im->desc.height &&
           p->target.samples == im->desc.samples;
}

static bool add_edge(Pass *p, Image *image, int kind, int binding) {
    // Multiple read-only bindings can name the same image when their layout agrees.
    for (unsigned i = 0; i < p->binding_count; i++) {
        Binding *other = &p->bindings[i];
        if (other->image != image) continue;
        bool storage = kind == SURFACE_READ_STORAGE;
        if (kind >= SURFACE_WRITE_COLOR || other->kind >= SURFACE_WRITE_COLOR ||
            storage != (other->kind == SURFACE_READ_STORAGE))
            return false;
    }
    if (p->depth == image) return false;
    for (unsigned i = 0; i < p->color_count; i++) {
        if (p->colors[i] == image) return false;
    }
    if (kind == SURFACE_WRITE_COLOR) {
        if (binding < 0 || binding >= MAX_COLORS || p->colors[binding] || !attach(p, image))
            return false;
        p->colors[binding] = image;
        if ((unsigned)binding >= p->color_count) p->color_count = (unsigned)binding + 1;
        return true;
    }
    if (kind == SURFACE_WRITE_DEPTH) {
        if (p->depth || !attach(p, image)) return false;
        p->depth = image;
        return true;
    }
    Binding *b = add_binding(p, binding);
    if (!b) return false;
    b->image = image;
    b->kind = kind;
    b->type = kind == SURFACE_READ_STORAGE || kind == SURFACE_WRITE_STORAGE
                  ? VK_DESCRIPTOR_TYPE_STORAGE_IMAGE
                  : VK_DESCRIPTOR_TYPE_COMBINED_IMAGE_SAMPLER;
    return true;
}

static bool parse_resources(SurfaceGraph *g, const int32_t *words, int slots) {
    for (unsigned i = 0; i < g->resource_count; i++, words += 6) {
        Resource *r = &g->resources[i];
        r->first = r->last = r->writer = -1;
        int slot = words[5];
        if (slot == -2) continue;
        if (slot < -1 || slot >= slots) return false;
        if (slot == -1) {
            r->imported = true;
            slot = (int)g->image_count++;
        }
        Image *im = &g->images[slot];
        r->image = im;
        Texture desc = {words[0], words[1], words[2], words[3], words[4]};
        if (im->desc.samples && !same_texture(im->desc, desc)) return false;
        im->desc = desc;
    }
    return g->resources[g->present].image != NULL;
}

static bool parse_edges(SurfaceGraph *g, const int32_t *words, int count, VkImageUsageFlags *usage,
                        int32_t *owner) {
    static const int required[] = {SURFACE_SAMPLE, SURFACE_DEPTH, SURFACE_STORAGE, SURFACE_BACKDROP,
                                   SURFACE_COLOR,  SURFACE_DEPTH, SURFACE_STORAGE};
    int last_pass = -1;
    for (int i = 0; i < count; i++) {
        const int32_t *edge = words + i * 4;
        int pass = edge[0], id = edge[1], kind = edge[2];
        if (pass < 0 || (unsigned)pass >= g->pass_count || pass < last_pass || id < 0 ||
            (unsigned)id >= g->resource_count || kind < SURFACE_READ_SAMPLE ||
            kind > SURFACE_WRITE_STORAGE)
            return false;
        last_pass = pass;
        Resource *r = &g->resources[id];
        if (!r->image || !(r->image->desc.uses & required[kind])) return false;
        if (r->first == -1) r->first = pass;
        r->last = pass;
        if (kind >= SURFACE_WRITE_COLOR) {
            if (r->writer != -1) return false;
            r->writer = pass;
        }
    }
    Resource *present = &g->resources[g->present];
    present->last = (int)g->pass_count;
    if (present->writer < 0 && !present->imported) return false;
    for (int i = 0; i < count; i++) {
        const int32_t *edge = words + i * 4;
        int pass = edge[0], id = edge[1], kind = edge[2];
        Resource *r = &g->resources[id];
        if (kind < SURFACE_WRITE_COLOR && ((r->writer < 0 && !r->imported) || r->writer >= pass))
            return false;
        ptrdiff_t slot = r->image - g->images;
        if (owner[slot] != id) {
            if (owner[slot] >= 0 && g->resources[owner[slot]].last >= pass) return false;
            owner[slot] = id;
        }
        if (kind == SURFACE_READ_DEPTH) usage[slot] |= VK_IMAGE_USAGE_SAMPLED_BIT;
        if (!add_edge(&g->passes[pass], r->image, kind, edge[3])) return false;
    }
    return true;
}

int surface_graph_create(SurfaceLinux *h, const int32_t *p, size_t n, size_t scratch,
                         SurfaceGraph **out) {
    if (!out || !h || n < 6 || !p || p[0] != SURFACE_GRAPH_MAGIC || p[1] < 0 || p[1] > MAX_PASSES ||
        p[2] < 1 || p[2] > MAX_RESOURCES || p[3] < 0 || p[3] > p[2] || p[4] < 0 ||
        p[4] > MAX_EDGES || p[5] < 0 || p[5] >= p[2] ||
        n != 6u + (size_t)p[2] * 6u + (size_t)p[4] * 4u || !scratch ||
        scratch > 128u * 1024u * 1024u)
        return SURFACE_INVALID;
    if (!surface_require_device(h)) return SURFACE_UNAVAILABLE;
    SurfaceGraph *g = calloc(1, sizeof(*g));
    if (!g) return SURFACE_LIMIT;
    g->host = h;
    g->pass_count = (unsigned)p[1];
    g->resource_count = (unsigned)p[2];
    g->image_count = (unsigned)p[3];
    g->present = p[5];
    size_t cap = g->image_count + g->resource_count;
    g->resources = calloc(g->resource_count, sizeof(*g->resources));
    g->images = calloc(cap, sizeof(*g->images));
    g->passes = g->pass_count ? calloc(g->pass_count, sizeof(*g->passes)) : NULL;
    VkImageUsageFlags *usage = calloc(cap, sizeof(*usage));
    int32_t *owner = malloc(cap * sizeof(*owner));
    int status = SURFACE_LIMIT;
    if (!g->resources || !g->images || (g->pass_count && !g->passes) || !usage || !owner) goto fail;
    for (size_t i = 0; i < cap; i++) owner[i] = -1;
    status = SURFACE_INVALID;
    if (!parse_resources(g, p + 6, p[3]) ||
        !parse_edges(g, p + 6 + 6 * g->resource_count, p[4], usage, owner))
        goto fail;
    Image *present = g->resources[g->present].image;
    if (present->desc.samples != 1 || aspect(present->desc.format) != VK_IMAGE_ASPECT_COLOR_BIT)
        goto fail;
    if (h->surface) {
        VkFormatProperties format;
        vkGetPhysicalDeviceFormatProperties(h->gpu, surface_vk_format(present->desc.format),
                                            &format);
        if (!(format.optimalTilingFeatures & VK_FORMAT_FEATURE_BLIT_SRC_BIT)) goto fail;
        g->blit_filter = (format.optimalTilingFeatures &
                          VK_FORMAT_FEATURE_SAMPLED_IMAGE_FILTER_LINEAR_BIT)
                             ? VK_FILTER_LINEAR : VK_FILTER_NEAREST;
    }
    usage[present - g->images] |= VK_IMAGE_USAGE_TRANSFER_SRC_BIT;
    for (unsigned i = 0; i < g->resource_count; i++) {
        Resource *r = &g->resources[i];
        if (r->imported && r->image->desc.samples == 1 &&
            aspect(r->image->desc.format) == VK_IMAGE_ASPECT_COLOR_BIT)
            usage[r->image - g->images] |= VK_IMAGE_USAGE_TRANSFER_DST_BIT;
    }
    status = SURFACE_UNAVAILABLE;
    for (unsigned i = 0; i < g->image_count; i++) {
        if (!create_image(h, &g->images[i], usage[i])) goto fail;
    }
    g->limit = scratch;
    free(owner);
    free(usage);
    g->next = h->graphs;
    h->graphs = g;
    *out = g;
    return SURFACE_OK;
fail:
    free(owner);
    free(usage);
    surface_graph_destroy(g);
    return status;
}

static Pass *pass_at(SurfaceGraph *g, int i) {
    return i >= 0 && (unsigned)i < g->pass_count ? &g->passes[i] : NULL;
}

int surface_graph_shader(SurfaceGraph *g, int id, int stage, const void *code, size_t size,
                         const char *entry) {
    Pass *p = pass_at(g, id);
    uint32_t header[5];
    if (!p || g->sealed || g->broken || stage < 0 || stage > SURFACE_COMPUTE ||
        size < sizeof(header) || size > 16u * 1024u * 1024u || size % 4 || !code || !entry ||
        !entry[0] || strlen(entry) >= sizeof(p->entry[stage]))
        return SURFACE_INVALID;
    memcpy(header, code, sizeof(header));
    if (header[0] != 0x07230203 || !header[3] || header[4]) return SURFACE_INVALID;
    uint32_t *aligned = malloc(size);
    if (!aligned) return SURFACE_LIMIT;
    memcpy(aligned, code, size);
    VkShaderModuleCreateInfo info = {
        .sType = VK_STRUCTURE_TYPE_SHADER_MODULE_CREATE_INFO,
        .codeSize = size,
        .pCode = aligned,
    };
    VkShaderModule module;
    VkResult status = vkCreateShaderModule(g->host->device, &info, NULL, &module);
    free(aligned);
    if (status != VK_SUCCESS) return SURFACE_DEVICE_ERROR;
    if (p->shaders[stage]) vkDestroyShaderModule(g->host->device, p->shaders[stage], NULL);
    p->shaders[stage] = module;
    size_t name_size = strlen(entry) + 1u;
    memcpy(p->entry[stage], entry, name_size);
    return SURFACE_OK;
}

int surface_graph_pass(SurfaceGraph *g, int id, int flags, int x, int y, int z, int push) {
    Pass *p = pass_at(g, id);
    unsigned topologies = (unsigned)flags & (SURFACE_LINES | SURFACE_POINTS | SURFACE_STRIP);
    if (!p || g->sealed || g->broken || (flags & ~127) || (topologies & (topologies - 1)) ||
        x < 1 || y < 1 || z < 0 || push < 0 || push % 4 || push > MAX_PUSH ||
        (unsigned)push > g->host->properties.limits.maxPushConstantsSize)
        return SURFACE_INVALID;
    p->flags = flags;
    p->x = x;
    p->y = y;
    p->z = z;
    p->push_size = push;
    return SURFACE_OK;
}

int surface_graph_uniform(SurfaceGraph *g, int id, int binding, size_t bytes) {
    Pass *p = pass_at(g, id);
    if (!p || g->sealed || g->broken || !bytes ||
        bytes > g->host->properties.limits.maxUniformBufferRange)
        return SURFACE_INVALID;
    Binding *b = add_binding(p, binding);
    if (!b) return SURFACE_INVALID;
    b->type = VK_DESCRIPTOR_TYPE_UNIFORM_BUFFER;
    b->size = bytes;
    return SURFACE_OK;
}

int surface_graph_linear(SurfaceGraph *g, int id, int binding) {
    Pass *p = pass_at(g, id);
    Binding *b = p ? find_binding(p, binding) : NULL;
    if (!b || g->sealed || g->broken || b->type != VK_DESCRIPTOR_TYPE_COMBINED_IMAGE_SAMPLER ||
        b->image->desc.samples != 1)
        return SURFACE_INVALID;
    VkFormatProperties format;
    vkGetPhysicalDeviceFormatProperties(g->host->gpu, b->image->format, &format);
    if (!(format.optimalTilingFeatures & VK_FORMAT_FEATURE_SAMPLED_IMAGE_FILTER_LINEAR_BIT))
        return SURFACE_UNAVAILABLE;
    b->linear = true;
    return SURFACE_OK;
}

int surface_graph_vertex_layout(SurfaceGraph *g, int id, int stride, const int32_t *attributes,
                                size_t count) {
    Pass *p = pass_at(g, id);
    const VkPhysicalDeviceLimits *limits = &g->host->properties.limits;
    if (!p || g->sealed || g->broken || stride < 1 || !count || count > MAX_ATTRIBUTES ||
        !attributes || (unsigned)stride > limits->maxVertexInputBindingStride)
        return SURFACE_INVALID;
    static const VkFormat formats[] = {VK_FORMAT_R32_SFLOAT, VK_FORMAT_R32G32_SFLOAT,
                                       VK_FORMAT_R32G32B32_SFLOAT, VK_FORMAT_R32G32B32A32_SFLOAT};
    uint32_t seen = 0;
    for (size_t i = 0; i < count; i++) {
        int location = attributes[3 * i], size = attributes[3 * i + 1], at = attributes[3 * i + 2];
        if (location < 0 || location >= 32 || (seen & (1u << location)) ||
            (unsigned)location >= limits->maxVertexInputAttributes || size < 1 || size > 4 ||
            at < 0 || at > stride - 4 * size ||
            (unsigned)at > limits->maxVertexInputAttributeOffset)
            return SURFACE_INVALID;
        seen |= 1u << location;
    }
    for (size_t i = 0; i < count; i++) {
        p->attributes[i] = (VkVertexInputAttributeDescription){
            .location = (uint32_t)attributes[3 * i],
            .format = formats[attributes[3 * i + 1] - 1],
            .offset = (uint32_t)attributes[3 * i + 2],
        };
    }
    p->attribute_count = (unsigned)count;
    p->stride = stride;
    return SURFACE_OK;
}

static VkImageLayout binding_layout(const Binding *b) {
    if (b->type == VK_DESCRIPTOR_TYPE_STORAGE_IMAGE) return VK_IMAGE_LAYOUT_GENERAL;
    return b->image->aspect == VK_IMAGE_ASPECT_COLOR_BIT
               ? VK_IMAGE_LAYOUT_SHADER_READ_ONLY_OPTIMAL
               : VK_IMAGE_LAYOUT_DEPTH_STENCIL_READ_ONLY_OPTIMAL;
}

static bool create_layout(SurfaceGraph *g, Pass *p) {
    VkDevice d = g->host->device;
    VkDescriptorSetLayoutBinding bindings[MAX_BINDINGS];
    for (unsigned i = 0; i < p->binding_count; i++) {
        bindings[i] = (VkDescriptorSetLayoutBinding){
            .binding = (uint32_t)p->bindings[i].binding,
            .descriptorCount = 1,
            .descriptorType = p->bindings[i].type,
            .stageFlags = p->stages,
        };
    }
    VkDescriptorSetLayoutCreateInfo sets = {
        .sType = VK_STRUCTURE_TYPE_DESCRIPTOR_SET_LAYOUT_CREATE_INFO,
        .bindingCount = p->binding_count,
        .pBindings = bindings,
    };
    if (vkCreateDescriptorSetLayout(d, &sets, NULL, &p->sets_layout) != VK_SUCCESS) return false;
    VkPushConstantRange push = {.stageFlags = p->stages, .size = (uint32_t)p->push_size};
    VkPipelineLayoutCreateInfo layout = {
        .sType = VK_STRUCTURE_TYPE_PIPELINE_LAYOUT_CREATE_INFO,
        .setLayoutCount = 1,
        .pSetLayouts = &p->sets_layout,
        .pushConstantRangeCount = p->push_size ? 1u : 0u,
        .pPushConstantRanges = &push,
    };
    if (vkCreatePipelineLayout(d, &layout, NULL, &p->layout) != VK_SUCCESS) return false;
    VkDescriptorSetLayout layouts[SURFACE_FLIGHTS];
    for (unsigned i = 0; i < SURFACE_FLIGHTS; i++) layouts[i] = p->sets_layout;
    VkDescriptorSetAllocateInfo allocate = {
        .sType = VK_STRUCTURE_TYPE_DESCRIPTOR_SET_ALLOCATE_INFO,
        .descriptorPool = g->descriptors,
        .descriptorSetCount = SURFACE_FLIGHTS,
        .pSetLayouts = layouts,
    };
    if (vkAllocateDescriptorSets(d, &allocate, p->sets) != VK_SUCCESS) return false;
    for (unsigned frame = 0; frame < SURFACE_FLIGHTS; frame++) {
        VkWriteDescriptorSet writes[MAX_BINDINGS];
        VkDescriptorImageInfo images[MAX_BINDINGS];
        unsigned n = 0;
        for (unsigned i = 0; i < p->binding_count; i++) {
            Binding *b = &p->bindings[i];
            if (!b->image) continue;
            images[n] = (VkDescriptorImageInfo){
                .imageView = b->image->view,
                .imageLayout = binding_layout(b),
                .sampler = b->linear ? g->host->linear : g->host->nearest,
            };
            writes[n] = (VkWriteDescriptorSet){
                .sType = VK_STRUCTURE_TYPE_WRITE_DESCRIPTOR_SET,
                .dstSet = p->sets[frame],
                .dstBinding = (uint32_t)b->binding,
                .descriptorCount = 1,
                .descriptorType = b->type,
                .pImageInfo = &images[n],
            };
            n++;
        }
        if (n) vkUpdateDescriptorSets(d, n, writes, 0, NULL);
    }
    return true;
}

static VkPipelineShaderStageCreateInfo shader_stage(Pass *p, int stage, VkShaderStageFlagBits bit) {
    return (VkPipelineShaderStageCreateInfo){
        .sType = VK_STRUCTURE_TYPE_PIPELINE_SHADER_STAGE_CREATE_INFO,
        .stage = bit,
        .module = p->shaders[stage],
        .pName = p->entry[stage],
    };
}

static bool create_graphics(SurfaceGraph *g, Pass *p) {
    VkPipelineShaderStageCreateInfo shaders[] = {
        shader_stage(p, SURFACE_VERTEX, VK_SHADER_STAGE_VERTEX_BIT),
        shader_stage(p, SURFACE_FRAGMENT, VK_SHADER_STAGE_FRAGMENT_BIT),
    };
    VkFormat formats[MAX_COLORS] = {0};
    VkPipelineColorBlendAttachmentState attachment[MAX_COLORS] = {0};
    for (unsigned i = 0; i < p->color_count; i++) {
        if (p->colors[i]) formats[i] = p->colors[i]->format;
        attachment[i] = (VkPipelineColorBlendAttachmentState){
            .blendEnable = (p->flags & SURFACE_BLEND) != 0,
            .colorWriteMask = 15,
            .srcColorBlendFactor = VK_BLEND_FACTOR_ONE,
            .dstColorBlendFactor = VK_BLEND_FACTOR_ONE_MINUS_SRC_ALPHA,
            .srcAlphaBlendFactor = VK_BLEND_FACTOR_ONE,
            .dstAlphaBlendFactor = VK_BLEND_FACTOR_ONE_MINUS_SRC_ALPHA,
        };
    }
    VkPipelineRenderingCreateInfo render = {
        .sType = VK_STRUCTURE_TYPE_PIPELINE_RENDERING_CREATE_INFO,
        .colorAttachmentCount = p->color_count,
        .pColorAttachmentFormats = formats,
        .depthAttachmentFormat = p->depth ? p->depth->format : VK_FORMAT_UNDEFINED,
    };
    VkVertexInputBindingDescription binding = {
        .stride = (uint32_t)p->stride,
        .inputRate = VK_VERTEX_INPUT_RATE_VERTEX,
    };
    VkPipelineVertexInputStateCreateInfo vertex = {
        .sType = VK_STRUCTURE_TYPE_PIPELINE_VERTEX_INPUT_STATE_CREATE_INFO,
        .vertexBindingDescriptionCount = p->stride ? 1u : 0u,
        .pVertexBindingDescriptions = &binding,
        .vertexAttributeDescriptionCount = p->attribute_count,
        .pVertexAttributeDescriptions = p->attributes,
    };
    VkPipelineInputAssemblyStateCreateInfo assembly = {
        .sType = VK_STRUCTURE_TYPE_PIPELINE_INPUT_ASSEMBLY_STATE_CREATE_INFO,
        .topology = (p->flags & SURFACE_POINTS)  ? VK_PRIMITIVE_TOPOLOGY_POINT_LIST
                    : (p->flags & SURFACE_LINES) ? VK_PRIMITIVE_TOPOLOGY_LINE_LIST
                    : (p->flags & SURFACE_STRIP) ? VK_PRIMITIVE_TOPOLOGY_TRIANGLE_STRIP
                                                 : VK_PRIMITIVE_TOPOLOGY_TRIANGLE_LIST,
    };
    VkPipelineViewportStateCreateInfo viewport = {
        .sType = VK_STRUCTURE_TYPE_PIPELINE_VIEWPORT_STATE_CREATE_INFO,
        .viewportCount = 1,
        .scissorCount = 1,
    };
    VkPipelineRasterizationStateCreateInfo raster = {
        .sType = VK_STRUCTURE_TYPE_PIPELINE_RASTERIZATION_STATE_CREATE_INFO,
        .lineWidth = 1,
    };
    VkPipelineMultisampleStateCreateInfo samples = {
        .sType = VK_STRUCTURE_TYPE_PIPELINE_MULTISAMPLE_STATE_CREATE_INFO,
        .rasterizationSamples = (VkSampleCountFlagBits)p->target.samples,
    };
    VkPipelineDepthStencilStateCreateInfo depth = {
        .sType = VK_STRUCTURE_TYPE_PIPELINE_DEPTH_STENCIL_STATE_CREATE_INFO,
        .depthTestEnable = (p->flags & SURFACE_DEPTH_TEST) != 0,
        .depthWriteEnable = (p->flags & SURFACE_DEPTH_WRITE) != 0,
        .depthCompareOp = VK_COMPARE_OP_LESS_OR_EQUAL,
    };
    VkPipelineColorBlendStateCreateInfo blend = {
        .sType = VK_STRUCTURE_TYPE_PIPELINE_COLOR_BLEND_STATE_CREATE_INFO,
        .attachmentCount = p->color_count,
        .pAttachments = attachment,
    };
    VkDynamicState states[] = {VK_DYNAMIC_STATE_VIEWPORT, VK_DYNAMIC_STATE_SCISSOR};
    VkPipelineDynamicStateCreateInfo dynamic = {
        .sType = VK_STRUCTURE_TYPE_PIPELINE_DYNAMIC_STATE_CREATE_INFO,
        .dynamicStateCount = 2,
        .pDynamicStates = states,
    };
    VkGraphicsPipelineCreateInfo info = {
        .sType = VK_STRUCTURE_TYPE_GRAPHICS_PIPELINE_CREATE_INFO,
        .pNext = &render,
        .stageCount = 2,
        .pStages = shaders,
        .layout = p->layout,
        .pVertexInputState = &vertex,
        .pInputAssemblyState = &assembly,
        .pViewportState = &viewport,
        .pRasterizationState = &raster,
        .pMultisampleState = &samples,
        .pDepthStencilState = &depth,
        .pColorBlendState = &blend,
        .pDynamicState = &dynamic,
    };
    return vkCreateGraphicsPipelines(g->host->device, VK_NULL_HANDLE, 1, &info, NULL,
                                     &p->pipeline) == VK_SUCCESS;
}

static bool create_pipeline(SurfaceGraph *g, Pass *p) {
    if (!create_layout(g, p)) return false;
    if (!p->compute) return create_graphics(g, p);
    VkComputePipelineCreateInfo info = {
        .sType = VK_STRUCTURE_TYPE_COMPUTE_PIPELINE_CREATE_INFO,
        .layout = p->layout,
        .stage = shader_stage(p, SURFACE_COMPUTE, VK_SHADER_STAGE_COMPUTE_BIT),
    };
    return vkCreateComputePipelines(g->host->device, VK_NULL_HANDLE, 1, &info, NULL,
                                    &p->pipeline) == VK_SUCCESS;
}

int surface_graph_seal(SurfaceGraph *g) {
    if (g->sealed || g->broken) return SURFACE_INVALID;
    VkDescriptorPoolSize types[] = {
        {VK_DESCRIPTOR_TYPE_COMBINED_IMAGE_SAMPLER, 0},
        {VK_DESCRIPTOR_TYPE_STORAGE_IMAGE, 0},
        {VK_DESCRIPTOR_TYPE_UNIFORM_BUFFER, 0},
    };
    const VkPhysicalDeviceLimits *limits = &g->host->properties.limits;
    for (unsigned i = 0; i < g->pass_count; i++) {
        Pass *p = &g->passes[i];
        p->compute = p->shaders[SURFACE_COMPUTE] != VK_NULL_HANDLE;
        p->stages = p->compute ? VK_SHADER_STAGE_COMPUTE_BIT
                               : VK_SHADER_STAGE_VERTEX_BIT | VK_SHADER_STAGE_FRAGMENT_BIT;
        if (!p->x || !p->y) return SURFACE_INVALID;
        if (p->compute) {
            if (!p->z || p->color_count || p->depth || p->stride || p->flags ||
                p->shaders[SURFACE_VERTEX] || p->shaders[SURFACE_FRAGMENT] ||
                (unsigned)p->x > limits->maxComputeWorkGroupCount[0] ||
                (unsigned)p->y > limits->maxComputeWorkGroupCount[1] ||
                (unsigned)p->z > limits->maxComputeWorkGroupCount[2])
                return SURFACE_INVALID;
        } else if (p->z || !p->target.samples || !p->shaders[SURFACE_VERTEX] ||
                   !p->shaders[SURFACE_FRAGMENT] || p->color_count > limits->maxColorAttachments ||
                   ((p->flags & SURFACE_DYNAMIC_VERTICES) && !p->stride) ||
                   (unsigned)p->target.width > limits->maxFramebufferWidth ||
                   (unsigned)p->target.height > limits->maxFramebufferHeight ||
                   (unsigned)p->target.width > limits->maxViewportDimensions[0] ||
                   (unsigned)p->target.height > limits->maxViewportDimensions[1] ||
                   ((p->flags & (SURFACE_DEPTH_TEST | SURFACE_DEPTH_WRITE)) && !p->depth)) {
            return SURFACE_INVALID;
        }
        if (p->flags & SURFACE_BLEND)
            for (unsigned j = 0; j < p->color_count; j++) {
                if (!p->colors[j]) continue;
                VkFormatProperties format;
                vkGetPhysicalDeviceFormatProperties(g->host->gpu, p->colors[j]->format, &format);
                if (!(format.optimalTilingFeatures & VK_FORMAT_FEATURE_COLOR_ATTACHMENT_BLEND_BIT))
                    return SURFACE_UNAVAILABLE;
            }
        unsigned counts[3] = {0};
        for (unsigned j = 0; j < p->binding_count; j++) {
            Binding *b = &p->bindings[j];
            unsigned type = b->type == VK_DESCRIPTOR_TYPE_COMBINED_IMAGE_SAMPLER ? 0
                            : b->type == VK_DESCRIPTOR_TYPE_STORAGE_IMAGE        ? 1
                                                                                 : 2;
            counts[type]++;
            if (!p->compute && b->kind == SURFACE_WRITE_STORAGE &&
                (!g->host->features.vertexPipelineStoresAndAtomics ||
                 !g->host->features.fragmentStoresAndAtomics))
                return SURFACE_UNAVAILABLE;
        }
        if (counts[0] > limits->maxPerStageDescriptorSamplers ||
            counts[0] > limits->maxPerStageDescriptorSampledImages ||
            counts[1] > limits->maxPerStageDescriptorStorageImages ||
            counts[2] > limits->maxPerStageDescriptorUniformBuffers ||
            p->binding_count > limits->maxPerStageResources)
            return SURFACE_LIMIT;
        for (unsigned j = 0; j < 3; j++) types[j].descriptorCount += counts[j] * SURFACE_FLIGHTS;
    }
    if (g->pass_count) {
        unsigned n = 0;
        for (unsigned j = 0; j < 3; j++) {
            if (types[j].descriptorCount) types[n++] = types[j];
        }
        VkDescriptorPoolCreateInfo info = {
            .sType = VK_STRUCTURE_TYPE_DESCRIPTOR_POOL_CREATE_INFO,
            .maxSets = g->pass_count * SURFACE_FLIGHTS,
            .poolSizeCount = n,
            .pPoolSizes = types,
        };
        g->broken = true;
        if (vkCreateDescriptorPool(g->host->device, &info, NULL, &g->descriptors) != VK_SUCCESS)
            return SURFACE_DEVICE_ERROR;
        for (unsigned i = 0; i < g->pass_count; i++) {
            if (!create_pipeline(g, &g->passes[i])) return SURFACE_DEVICE_ERROR;
        }
    }
    for (unsigned i = 0; i < g->pass_count; i++) {
        for (unsigned j = 0; j < 3; j++) {
            VkShaderModule *module = &g->passes[i].shaders[j];
            if (*module) vkDestroyShaderModule(g->host->device, *module, NULL);
            *module = VK_NULL_HANDLE;
        }
    }
    g->broken = false;
    g->sealed = true;
    return SURFACE_OK;
}

static SurfaceFlight *flight(SurfaceGraph *g) { return &g->host->flights[g->host->frame]; }

static bool begin_commands(SurfaceGraph *g) {
    SurfaceLinux *h = g->host;
    SurfaceFlight *f = flight(g);
    if (vkWaitForFences(h->device, 1, &f->done, VK_TRUE, UINT64_MAX) != VK_SUCCESS ||
        vkResetCommandPool(h->device, f->pool, 0) != VK_SUCCESS)
        return false;
    VkCommandBufferBeginInfo info = {
        .sType = VK_STRUCTURE_TYPE_COMMAND_BUFFER_BEGIN_INFO,
        .flags = VK_COMMAND_BUFFER_USAGE_ONE_TIME_SUBMIT_BIT,
    };
    return vkBeginCommandBuffer(f->command, &info) == VK_SUCCESS;
}

int surface_graph_begin(SurfaceGraph *g) {
    SurfaceLinux *h = g->host;
    if (h->failed) return SURFACE_DEVICE_ERROR;
    if (h->window.closed) return SURFACE_CLOSED;
    if (!g->sealed || h->recording) return SURFACE_INVALID;
    if (!begin_commands(g)) {
        h->failed = true;
        return SURFACE_DEVICE_ERROR;
    }
    h->recording = g;
    g->epoch++;
    g->used = 0;
    // Only this flight's fence has completed. Retire cold buffers without
    // stopping other flights or freeing storage a recorded command references.
    Chunk **link = &g->scratch[h->frame];
    while (*link) {
        Chunk *c = *link;
        c->quiet = c->used * 4 < c->buffer.size ? c->quiet + 1 : 0;
        if (c->quiet >= 8 && (!c->used || c->buffer.size > 65536)) {
            free_chunk(h, link);
        } else {
            c->used = 0;
            link = &c->next;
        }
    }
    return SURFACE_OK;
}

void surface_graph_cancel(SurfaceGraph *g) {
    if (g->host->recording == g) g->host->recording = NULL;
}

static uint8_t *reserve(SurfaceGraph *g, size_t bytes, VkDeviceSize alignment, Slice *slice) {
    // Charge the original single-buffer layout, including alignment, against
    // the graph's declared limit even when a transfer needs a separate buffer.
    VkDeviceSize start = (g->used + alignment - 1) & ~(alignment - 1);
    if (start > g->limit || bytes > g->limit - start) return NULL;
    Chunk **link = &g->scratch[g->host->frame];
    VkDeviceSize size = 65536, offset = 0;
    while (*link) {
        Chunk *c = *link;
        offset = (c->used + alignment - 1) & ~(alignment - 1);
        if (offset <= c->buffer.size && bytes <= c->buffer.size - offset) break;
        if (!c->used) {
            free_chunk(g->host, link);
            continue;
        }
        if (c->buffer.size < 524288) size = c->buffer.size * 2;
        link = &c->next;
    }
    if (!*link) {
        if (size > g->limit - start) size = g->limit - start;
        if (size < bytes) size = bytes;
        VkBufferUsageFlags uses = VK_BUFFER_USAGE_TRANSFER_SRC_BIT |
                                  VK_BUFFER_USAGE_UNIFORM_BUFFER_BIT |
                                  VK_BUFFER_USAGE_VERTEX_BUFFER_BIT;
        Chunk *c = calloc(1, sizeof(*c));
        if (!c) return NULL;
        if (!surface_buffer_create(g->host, size, uses, &c->buffer)) {
            free(c);
            return NULL;
        }
        *link = c;
        offset = 0;
    }
    Chunk *c = *link;
    c->used = offset + bytes;
    *slice = (Slice){c->buffer.buffer, offset};
    g->used = start + bytes;
    return (uint8_t *)c->buffer.data + offset;
}

static void image_barrier(VkCommandBuffer cmd, VkImage image, VkImageAspectFlags aspect_mask,
                          ImageState src, ImageState dst) {
    VkImageMemoryBarrier2 barrier = {
        .sType = VK_STRUCTURE_TYPE_IMAGE_MEMORY_BARRIER_2,
        .image = image,
        .srcStageMask = src.stages,
        .srcAccessMask = src.access,
        .oldLayout = src.layout,
        .dstStageMask = dst.stages,
        .dstAccessMask = dst.access,
        .newLayout = dst.layout,
        .srcQueueFamilyIndex = VK_QUEUE_FAMILY_IGNORED,
        .dstQueueFamilyIndex = VK_QUEUE_FAMILY_IGNORED,
        .subresourceRange = {aspect_mask, 0, 1, 0, 1},
    };
    VkDependencyInfo info = {
        .sType = VK_STRUCTURE_TYPE_DEPENDENCY_INFO,
        .imageMemoryBarrierCount = 1,
        .pImageMemoryBarriers = &barrier,
    };
    vkCmdPipelineBarrier2(cmd, &info);
}

static ImageState state(const SurfaceGraph *g, const Image *im) {
    return im->epoch == g->epoch ? im->pending : im->current;
}

static void transition(SurfaceGraph *g, Image *im, VkImageLayout layout,
                       VkPipelineStageFlags2 stages, VkAccessFlags2 access, bool write) {
    ImageState from = state(g, im);
    ImageState to = {layout, stages, access, from.ready || write};
    const VkAccessFlags2 writes = VK_ACCESS_2_TRANSFER_WRITE_BIT | VK_ACCESS_2_SHADER_WRITE_BIT |
                                  VK_ACCESS_2_COLOR_ATTACHMENT_WRITE_BIT |
                                  VK_ACCESS_2_DEPTH_STENCIL_ATTACHMENT_WRITE_BIT;
    if (from.layout != layout || from.stages != stages || from.access != access || write ||
        (from.access & writes))
        image_barrier(flight(g)->command, im->image, im->aspect, from, to);
    im->pending = to;
    im->epoch = g->epoch;
}

static bool rgba_format(int format) {
    return format == SURFACE_RGBA8 || format == SURFACE_BGRA8 || format == SURFACE_RGBA8_SRGB ||
           format == SURFACE_BGRA8_SRGB;
}

static bool bgra(int format) { return format == SURFACE_BGRA8 || format == SURFACE_BGRA8_SRGB; }

int surface_graph_clear_atlas(SurfaceGraph *g, int id) {
    if (g->host->recording != g || id < 0 || (unsigned)id >= g->resource_count)
        return SURFACE_INVALID;
    Resource *r = &g->resources[id];
    if (!r->atlas) return SURFACE_INVALID;
    Image *im = r->image;
    if (!state(g, im).ready) {
        transition(g, im, VK_IMAGE_LAYOUT_TRANSFER_DST_OPTIMAL, VK_PIPELINE_STAGE_2_CLEAR_BIT,
                   VK_ACCESS_2_TRANSFER_WRITE_BIT, true);
        VkClearColorValue transparent = {0};
        VkImageSubresourceRange range = {VK_IMAGE_ASPECT_COLOR_BIT, 0, 1, 0, 1};
        vkCmdClearColorImage(flight(g)->command, im->image, VK_IMAGE_LAYOUT_TRANSFER_DST_OPTIMAL,
                             &transparent, 1, &range);
    }
    return SURFACE_OK;
}

static int upload_region(SurfaceGraph *g, int id, int x, int y, int w, int h, int format,
                         size_t stride, const uint8_t *source, size_t bytes,
                         const SurfaceGlyphMap *glyphs) {
    if (g->host->recording != g || id < 0 || (unsigned)id >= g->resource_count || x < 0 || y < 0 ||
        w < 1 || h < 1 || (!source && !glyphs) || (!rgba_format(format) && format != SURFACE_R8))
        return SURFACE_INVALID;
    Resource *r = &g->resources[id];
    if (!r->imported) return SURFACE_INVALID;
    Image *im = r->image;
    Texture desc = im->desc;
    if (x > desc.width || y > desc.height || w > desc.width - x || h > desc.height - y ||
        !rgba_format(desc.format) || desc.samples != 1)
        return SURFACE_INVALID;
    size_t row = (size_t)w * 4;
    if (format == SURFACE_R8 && !r->atlas) return SURFACE_INVALID;
    size_t input_row = format == SURFACE_R8 ? (size_t)w : row;
    if (glyphs) {
        if (!r->atlas || glyphs->width != desc.width || glyphs->height != desc.height)
            return SURFACE_INVALID;
    } else if (stride < input_row || bytes < input_row ||
               (size_t)(h - 1) > (bytes - input_row) / stride)
        return SURFACE_INVALID;
    if (!state(g, im).ready && (x || y || w != desc.width || h != desc.height))
        return SURFACE_INVALID;
    Slice upload;
    uint8_t *dst = reserve(g, row * (size_t)h, 4, &upload);
    if (!dst) return SURFACE_LIMIT;
    const bool swap = bgra(format) != bgra(desc.format);
    for (int i = 0; i < h; i++, dst += row) {
        if (glyphs) {
            uint32_t *rgba = (uint32_t *)dst;
            for (int col = 0; col < w; col++) {
                uint32_t c = glyph_rgba(glyphs, x + col, y + i);
                if (swap)
                    c = (c & 0xff00ff00u) | ((c & 255u) << 16) | ((c >> 16) & 255u);
                rgba[col] = c;
            }
            continue;
        }
        const uint8_t *src = source + (size_t)i * stride;
        if (format == SURFACE_R8) {
            uint32_t *rgba = (uint32_t *)dst;
            for (int col = 0; col < w; col++) rgba[col] = src[col] * 0x01010101u;
        } else if (!swap)
            memcpy(dst, src, row);
        else
            for (size_t col = 0; col < row; col += 4) {
                dst[col] = src[col + 2];
                dst[col + 1] = src[col + 1];
                dst[col + 2] = src[col];
                dst[col + 3] = src[col + 3];
            }
    }
    transition(g, im, VK_IMAGE_LAYOUT_TRANSFER_DST_OPTIMAL, VK_PIPELINE_STAGE_2_COPY_BIT,
               VK_ACCESS_2_TRANSFER_WRITE_BIT, true);
    VkBufferImageCopy copy = {
        .bufferOffset = upload.offset,
        .imageSubresource = {VK_IMAGE_ASPECT_COLOR_BIT, 0, 0, 1},
        .imageOffset = {x, y, 0},
        .imageExtent = {(uint32_t)w, (uint32_t)h, 1},
    };
    vkCmdCopyBufferToImage(flight(g)->command, upload.buffer, im->image,
                           VK_IMAGE_LAYOUT_TRANSFER_DST_OPTIMAL, 1, &copy);
    return SURFACE_OK;
}

int surface_graph_upload(SurfaceGraph *g, int id, int x, int y, int w, int h, int format,
                         size_t stride, const uint8_t *source, size_t bytes) {
    return upload_region(g, id, x, y, w, h, format, stride, source, bytes, NULL);
}

int surface_graph_upload_glyphs(SurfaceGraph *g, int id, int x, int y, int w, int h,
                                const SurfaceGlyphMap *glyphs) {
    return upload_region(g, id, x, y, w, h, SURFACE_RGBA8, 0, NULL, 0, glyphs);
}

static PassData *pass_data(SurfaceGraph *g, Pass *p) {
    PassData *d = &p->data;
    if (d->epoch != g->epoch) {
        d->epoch = g->epoch;
        d->vertices = (Slice){.offset = VK_WHOLE_SIZE};
        d->vertex_count = (uint32_t)p->x;
        memset(d->uniform, 0, sizeof(d->uniform));
        d->pushed = false;
    }
    return d;
}

int surface_graph_data(SurfaceGraph *g, int id, int binding, const void *bytes, size_t size) {
    Pass *p = pass_at(g, id);
    if (!p || g->host->recording != g || !size || !bytes) return SURFACE_INVALID;
    PassData *d = pass_data(g, p);
    if (binding == -1) {
        if ((size_t)p->push_size != size) return SURFACE_INVALID;
        memcpy(d->push, bytes, size);
        d->pushed = true;
        return SURFACE_OK;
    }
    Binding *b = find_binding(p, binding);
    if (!b || b->type != VK_DESCRIPTOR_TYPE_UNIFORM_BUFFER || size != b->size)
        return SURFACE_INVALID;
    VkDeviceSize alignment = g->host->properties.limits.minUniformBufferOffsetAlignment;
    uint8_t *dst = reserve(g, size, alignment, &d->uniform[b - p->bindings]);
    if (!dst) return SURFACE_LIMIT;
    memcpy(dst, bytes, size);
    return SURFACE_OK;
}

int surface_graph_vertices(SurfaceGraph *g, int id, const void *bytes, size_t size) {
    Pass *p = pass_at(g, id);
    if (!p || g->host->recording != g || !p->stride || (!bytes && size)) return SURFACE_INVALID;
    size_t stride = (size_t)p->stride;
    uint64_t bound = (uint64_t)stride * (uint64_t)p->x;
    bool dynamic = p->flags & SURFACE_DYNAMIC_VERTICES;
    if (dynamic ? (size > bound || size % stride) : size < bound) return SURFACE_INVALID;
    Slice vertices = {0};
    if (size) {
        uint8_t *dst = reserve(g, size, 4, &vertices);
        if (!dst) return SURFACE_LIMIT;
        memcpy(dst, bytes, size);
    }
    PassData *d = pass_data(g, p);
    d->vertices = vertices;
    if (dynamic) d->vertex_count = (uint32_t)(size / stride);
    return SURFACE_OK;
}

static void bind_uniforms(SurfaceGraph *g, Pass *p, PassData *d) {
    unsigned frame = g->host->frame;
    VkDescriptorBufferInfo buffers[MAX_BINDINGS];
    VkWriteDescriptorSet writes[MAX_BINDINGS];
    unsigned n = 0;
    for (unsigned i = 0; i < p->binding_count; i++) {
        Binding *b = &p->bindings[i];
        if (b->type != VK_DESCRIPTOR_TYPE_UNIFORM_BUFFER) continue;
        buffers[n] = (VkDescriptorBufferInfo){
            .buffer = d->uniform[i].buffer,
            .offset = d->uniform[i].offset,
            .range = b->size,
        };
        writes[n] = (VkWriteDescriptorSet){
            .sType = VK_STRUCTURE_TYPE_WRITE_DESCRIPTOR_SET,
            .dstSet = p->sets[frame],
            .dstBinding = (uint32_t)b->binding,
            .descriptorCount = 1,
            .descriptorType = b->type,
            .pBufferInfo = &buffers[n],
        };
        n++;
    }
    if (n) vkUpdateDescriptorSets(g->host->device, n, writes, 0, NULL);
}

static void draw(SurfaceGraph *g, Pass *p, PassData *data) {
    VkRenderingAttachmentInfo colors[MAX_COLORS] = {0};
    for (unsigned i = 0; i < p->color_count; i++) {
        Image *im = p->colors[i];
        colors[i].sType = VK_STRUCTURE_TYPE_RENDERING_ATTACHMENT_INFO;
        if (!im) continue;
        transition(g, im, VK_IMAGE_LAYOUT_COLOR_ATTACHMENT_OPTIMAL,
                   VK_PIPELINE_STAGE_2_COLOR_ATTACHMENT_OUTPUT_BIT,
                   VK_ACCESS_2_COLOR_ATTACHMENT_WRITE_BIT | VK_ACCESS_2_COLOR_ATTACHMENT_READ_BIT,
                   true);
        colors[i].imageView = im->view;
        colors[i].imageLayout = VK_IMAGE_LAYOUT_COLOR_ATTACHMENT_OPTIMAL;
        colors[i].loadOp = VK_ATTACHMENT_LOAD_OP_CLEAR;
        colors[i].storeOp = VK_ATTACHMENT_STORE_OP_STORE;
    }
    VkRenderingAttachmentInfo depth = {
        .sType = VK_STRUCTURE_TYPE_RENDERING_ATTACHMENT_INFO,
        .imageLayout = VK_IMAGE_LAYOUT_DEPTH_STENCIL_ATTACHMENT_OPTIMAL,
        .loadOp = VK_ATTACHMENT_LOAD_OP_CLEAR,
        .storeOp = VK_ATTACHMENT_STORE_OP_STORE,
        .clearValue.depthStencil = {1.0f, 0},
    };
    if (p->depth) {
        depth.imageView = p->depth->view;
        transition(g, p->depth, depth.imageLayout,
                   VK_PIPELINE_STAGE_2_EARLY_FRAGMENT_TESTS_BIT |
                       VK_PIPELINE_STAGE_2_LATE_FRAGMENT_TESTS_BIT,
                   VK_ACCESS_2_DEPTH_STENCIL_ATTACHMENT_READ_BIT |
                       VK_ACCESS_2_DEPTH_STENCIL_ATTACHMENT_WRITE_BIT,
                   true);
    }
    VkRect2D extent = {.extent = {(uint32_t)p->target.width, (uint32_t)p->target.height}};
    VkViewport viewport = {
        .width = (float)p->target.width,
        .height = (float)p->target.height,
        .maxDepth = 1,
    };
    VkRenderingInfo render = {
        .sType = VK_STRUCTURE_TYPE_RENDERING_INFO,
        .renderArea = extent,
        .layerCount = 1,
        .colorAttachmentCount = p->color_count,
        .pColorAttachments = colors,
        .pDepthAttachment = p->depth ? &depth : NULL,
    };
    VkCommandBuffer cmd = flight(g)->command;
    if (p->stride && data->vertex_count)
        vkCmdBindVertexBuffers(cmd, 0, 1, &data->vertices.buffer, &data->vertices.offset);
    vkCmdSetViewport(cmd, 0, 1, &viewport);
    vkCmdSetScissor(cmd, 0, 1, &extent);
    vkCmdBeginRendering(cmd, &render);
    if (data->vertex_count) vkCmdDraw(cmd, data->vertex_count, (uint32_t)p->y, 0, 0);
    vkCmdEndRendering(cmd);
}

static bool ready(SurfaceGraph *g) {
    for (unsigned i = 0; i < g->resource_count; i++) {
        Resource *r = &g->resources[i];
        if (r->imported && r->last >= 0 && r->writer < 0 && !state(g, r->image).ready) return false;
    }
    for (unsigned i = 0; i < g->pass_count; i++) {
        Pass *p = &g->passes[i];
        PassData *d = pass_data(g, p);
        if ((p->push_size && !d->pushed) || (p->stride && d->vertices.offset == VK_WHOLE_SIZE))
            return false;
        for (unsigned j = 0; j < p->binding_count; j++) {
            if (p->bindings[j].type == VK_DESCRIPTOR_TYPE_UNIFORM_BUFFER && !d->uniform[j].buffer)
                return false;
        }
    }
    return true;
}

static void encode_graph(SurfaceGraph *g) {
    VkCommandBuffer cmd = flight(g)->command;
    for (unsigned i = 0; i < g->pass_count; i++) {
        Pass *p = &g->passes[i];
        PassData *data = &p->data;
        VkPipelineStageFlags2 stages = p->compute ? VK_PIPELINE_STAGE_2_COMPUTE_SHADER_BIT
                                                  : VK_PIPELINE_STAGE_2_VERTEX_SHADER_BIT |
                                                        VK_PIPELINE_STAGE_2_FRAGMENT_SHADER_BIT;
        for (unsigned j = 0; j < p->binding_count; j++) {
            Binding *b = &p->bindings[j];
            if (!b->image) continue;
            bool write = b->kind == SURFACE_WRITE_STORAGE;
            VkAccessFlags2 access =
                write ? VK_ACCESS_2_SHADER_WRITE_BIT : VK_ACCESS_2_SHADER_READ_BIT;
            transition(g, b->image, binding_layout(b), stages, access, write);
        }
        bind_uniforms(g, p, data);
        VkPipelineBindPoint point =
            p->compute ? VK_PIPELINE_BIND_POINT_COMPUTE : VK_PIPELINE_BIND_POINT_GRAPHICS;
        vkCmdBindPipeline(cmd, point, p->pipeline);
        vkCmdBindDescriptorSets(cmd, point, p->layout, 0, 1, &p->sets[g->host->frame], 0, NULL);
        if (p->push_size)
            vkCmdPushConstants(cmd, p->layout, p->stages, 0, (uint32_t)p->push_size, data->push);
        if (p->compute)
            vkCmdDispatch(cmd, (uint32_t)p->x, (uint32_t)p->y, (uint32_t)p->z);
        else
            draw(g, p, data);
    }
}

static void blit_swapchain(SurfaceGraph *g, uint32_t index) {
    SurfaceLinux *h = g->host;
    Image *im = g->resources[g->present].image;
    VkImage target = h->images[index].image;
    VkCommandBuffer cmd = flight(g)->command;
    ImageState copy = {VK_IMAGE_LAYOUT_TRANSFER_DST_OPTIMAL, VK_PIPELINE_STAGE_2_BLIT_BIT,
                       VK_ACCESS_2_TRANSFER_WRITE_BIT, true};
    image_barrier(cmd, target, VK_IMAGE_ASPECT_COLOR_BIT,
                  (ImageState){.stages = VK_PIPELINE_STAGE_2_BLIT_BIT}, copy);
    transition(g, im, VK_IMAGE_LAYOUT_TRANSFER_SRC_OPTIMAL, VK_PIPELINE_STAGE_2_BLIT_BIT,
               VK_ACCESS_2_TRANSFER_READ_BIT, false);
    VkImageBlit region = {
        .srcSubresource = {VK_IMAGE_ASPECT_COLOR_BIT, 0, 0, 1},
        .srcOffsets = {{0, 0, 0}, {im->desc.width, im->desc.height, 1}},
        .dstSubresource = {VK_IMAGE_ASPECT_COLOR_BIT, 0, 0, 1},
        .dstOffsets = {{0, 0, 0}, {(int32_t)h->extent.width, (int32_t)h->extent.height, 1}},
    };
    vkCmdBlitImage(cmd, im->image, VK_IMAGE_LAYOUT_TRANSFER_SRC_OPTIMAL, target, copy.layout, 1,
                   &region, g->blit_filter);
    image_barrier(cmd, target, VK_IMAGE_ASPECT_COLOR_BIT, copy,
                  (ImageState){.layout = VK_IMAGE_LAYOUT_PRESENT_SRC_KHR});
}

static bool submit_commands(SurfaceGraph *g, bool present, uint32_t index) {
    SurfaceLinux *h = g->host;
    SurfaceFlight *f = flight(g);
    VkCommandBufferSubmitInfo cmd = {
        .sType = VK_STRUCTURE_TYPE_COMMAND_BUFFER_SUBMIT_INFO,
        .commandBuffer = f->command,
    };
    VkSemaphoreSubmitInfo wait = {
        .sType = VK_STRUCTURE_TYPE_SEMAPHORE_SUBMIT_INFO,
        .semaphore = f->acquire,
        .stageMask = VK_PIPELINE_STAGE_2_BLIT_BIT,
    };
    VkSemaphoreSubmitInfo signal = {
        .sType = VK_STRUCTURE_TYPE_SEMAPHORE_SUBMIT_INFO,
        .semaphore = present ? h->images[index].ready : VK_NULL_HANDLE,
        .stageMask = VK_PIPELINE_STAGE_2_ALL_COMMANDS_BIT,
    };
    VkSubmitInfo2 info = {
        .sType = VK_STRUCTURE_TYPE_SUBMIT_INFO_2,
        .commandBufferInfoCount = 1,
        .pCommandBufferInfos = &cmd,
        .waitSemaphoreInfoCount = present,
        .pWaitSemaphoreInfos = &wait,
        .signalSemaphoreInfoCount = present,
        .pSignalSemaphoreInfos = &signal,
    };
    if (vkEndCommandBuffer(f->command) != VK_SUCCESS ||
        vkResetFences(h->device, 1, &f->done) != VK_SUCCESS ||
        vkQueueSubmit2(h->queue, 1, &info, f->done) != VK_SUCCESS) {
        h->failed = true;
        return false;
    }
    for (unsigned i = 0; i < g->image_count; i++) {
        Image *im = &g->images[i];
        if (im->epoch == g->epoch) im->current = im->pending;
    }
    h->frame = (h->frame + 1) % SURFACE_FLIGHTS;
    return true;
}

int surface_graph_submit(SurfaceGraph *g) {
    SurfaceLinux *h = g->host;
    if (h->recording != g) return SURFACE_INVALID;
    if (!ready(g)) return SURFACE_INVALID;
    bool present = h->surface != VK_NULL_HANDLE;
    uint32_t index = 0;
    int status = SURFACE_OK;
    for (Chunk *c = g->scratch[h->frame]; c; c = c->next) {
        if (c->used && !surface_buffer_sync(h, &c->buffer, false)) {
            status = SURFACE_DEVICE_ERROR;
            goto finish;
        }
    }
    if (present) {
        status = surface_swapchain_acquire(h, flight(g), &index);
        if (status != SURFACE_OK) goto finish;
    }
    encode_graph(g);
    if (present) blit_swapchain(g, index);
    if (!submit_commands(g, present, index)) {
        status = SURFACE_DEVICE_ERROR;
        goto finish;
    }
    g->committed_epoch = g->epoch;
    g->submitted++;
    if (present) status = surface_swapchain_present(h, index);
finish:
    h->recording = NULL;
    if (status == SURFACE_DEVICE_ERROR) h->failed = true;
    return status;
}

int surface_graph_read(SurfaceGraph *g, uint8_t *out, size_t size) {
    SurfaceLinux *h = g->host;
    Image *im = g->resources[g->present].image;
    if (!g->submitted || !rgba_format(im->desc.format) || h->recording || !out)
        return SURFACE_INVALID;
    if (h->failed) return SURFACE_DEVICE_ERROR;
    size_t bytes = (size_t)im->desc.width * (size_t)im->desc.height * 4u;
    if (size < bytes) return SURFACE_LIMIT;
    if (!g->readback.buffer &&
        !surface_buffer_create(h, bytes, VK_BUFFER_USAGE_TRANSFER_DST_BIT, &g->readback))
        return SURFACE_LIMIT;
    if (!begin_commands(g)) goto fail;
    g->epoch++;
    SurfaceFlight *f = flight(g);
    transition(g, im, VK_IMAGE_LAYOUT_TRANSFER_SRC_OPTIMAL, VK_PIPELINE_STAGE_2_COPY_BIT,
               VK_ACCESS_2_TRANSFER_READ_BIT, false);
    VkBufferImageCopy copy = {
        .imageSubresource = {VK_IMAGE_ASPECT_COLOR_BIT, 0, 0, 1},
        .imageExtent = {(uint32_t)im->desc.width, (uint32_t)im->desc.height, 1},
    };
    vkCmdCopyImageToBuffer(f->command, im->image, VK_IMAGE_LAYOUT_TRANSFER_SRC_OPTIMAL,
                           g->readback.buffer, 1, &copy);
    VkMemoryBarrier2 memory = {
        .sType = VK_STRUCTURE_TYPE_MEMORY_BARRIER_2,
        .srcStageMask = VK_PIPELINE_STAGE_2_COPY_BIT,
        .srcAccessMask = VK_ACCESS_2_TRANSFER_WRITE_BIT,
        .dstStageMask = VK_PIPELINE_STAGE_2_HOST_BIT,
        .dstAccessMask = VK_ACCESS_2_HOST_READ_BIT,
    };
    VkDependencyInfo barrier = {
        .sType = VK_STRUCTURE_TYPE_DEPENDENCY_INFO,
        .memoryBarrierCount = 1,
        .pMemoryBarriers = &memory,
    };
    vkCmdPipelineBarrier2(f->command, &barrier);
    if (!submit_commands(g, false, 0) ||
        vkWaitForFences(h->device, 1, &f->done, VK_TRUE, UINT64_MAX) != VK_SUCCESS ||
        !surface_buffer_sync(h, &g->readback, true))
        goto fail;
    memcpy(out, g->readback.data, bytes);
    return SURFACE_OK;
fail:
    h->failed = true;
    return SURFACE_DEVICE_ERROR;
}

uint64_t surface_graph_submissions(const SurfaceGraph *g) { return g->submitted; }

bool surface_graph_import_size(SurfaceGraph *g, int id, int *w, int *h) {
    if (id < 0 || (unsigned)id >= g->resource_count || !g->resources[id].imported) return false;
    Texture t = g->resources[id].image->desc;
    if (t.samples != 1 || t.format != SURFACE_RGBA8) return false;
    *w = t.width;
    *h = t.height;
    return true;
}

bool surface_graph_attach_atlas(SurfaceGraph *g, SurfaceAtlas *atlas, int id) {
    if (id < 0 || (unsigned)id >= g->resource_count || g->resources[id].atlas) return false;
    g->resources[id].atlas = atlas;
    return true;
}

void surface_graph_detach_atlas(SurfaceGraph *g, SurfaceAtlas *atlas) {
    for (unsigned i = 0; i < g->resource_count; i++) {
        if (g->resources[i].atlas == atlas) {
            g->resources[i].atlas = NULL;
            return;
        }
    }
}

void surface_graph_build_state(SurfaceGraph *g, uint64_t *epoch, uint64_t *committed) {
    *epoch = g->host->recording == g ? g->epoch : 0;
    *committed = g->committed_epoch;
}
