package buildnative

import (
	"crypto/sha256"
	_ "embed"
	"fmt"

	"tetra_language/compiler/internal/format/tobj"
)

//go:embed native/surface_v2_vulkan_linux_x64.c
var embeddedSurfaceV2VulkanLinuxX64Source []byte

//go:embed native/surface_v2_vulkan_probe.comp
var embeddedSurfaceV2VulkanProbeShaderSource []byte

//go:embed native/surface_v2_vulkan_minimal.h
var embeddedSurfaceV2VulkanMinimalHeader []byte

var compilerOwnedSurfaceV2VulkanSignatures = map[string]TrustedNativeSymbol{
	"__tetra_surface_v2_vulkan_abi_version":     {Name: "__tetra_surface_v2_vulkan_abi_version", ParamSlots: 0, ReturnSlots: 1},
	"__tetra_surface_v2_vulkan_probe":           {Name: "__tetra_surface_v2_vulkan_probe", ParamSlots: 2, ReturnSlots: 1},
	"__tetra_surface_v2_vulkan_device_create":   {Name: "__tetra_surface_v2_vulkan_device_create", ParamSlots: 2, ReturnSlots: 1},
	"__tetra_surface_v2_vulkan_device_destroy":  {Name: "__tetra_surface_v2_vulkan_device_destroy", ParamSlots: 2, ReturnSlots: 1},
	"__tetra_surface_v2_vulkan_submit_empty":    {Name: "__tetra_surface_v2_vulkan_submit_empty", ParamSlots: 2, ReturnSlots: 1},
	"__tetra_surface_v2_vulkan_shader_probe":    {Name: "__tetra_surface_v2_vulkan_shader_probe", ParamSlots: 2, ReturnSlots: 1},
	"__tetra_surface_v2_vulkan_compute_probe":   {Name: "__tetra_surface_v2_vulkan_compute_probe", ParamSlots: 4, ReturnSlots: 1},
	"__tetra_surface_v2_vulkan_fill_bgra":       {Name: "__tetra_surface_v2_vulkan_fill_bgra", ParamSlots: 6, ReturnSlots: 1},
	"__tetra_surface_v2_vulkan_fill_bgra_batch": {Name: "__tetra_surface_v2_vulkan_fill_bgra_batch", ParamSlots: 6, ReturnSlots: 1},
	"__tetra_surface_v2_vulkan_stats":           {Name: "__tetra_surface_v2_vulkan_stats", ParamSlots: 4, ReturnSlots: 1},
}

var compilerOwnedSurfaceV2VulkanImports = map[string]string{
	"vkEnumerateInstanceVersion": "libvulkan.so.1",
	"vkCreateInstance":           "libvulkan.so.1", "vkDestroyInstance": "libvulkan.so.1",
	"vkEnumeratePhysicalDevices": "libvulkan.so.1", "vkGetPhysicalDeviceQueueFamilyProperties": "libvulkan.so.1",
	"vkCreateDevice": "libvulkan.so.1", "vkDestroyDevice": "libvulkan.so.1",
	"vkGetDeviceQueue": "libvulkan.so.1", "vkDeviceWaitIdle": "libvulkan.so.1",
	"vkCreateCommandPool": "libvulkan.so.1", "vkDestroyCommandPool": "libvulkan.so.1",
	"vkAllocateCommandBuffers": "libvulkan.so.1", "vkFreeCommandBuffers": "libvulkan.so.1",
	"vkBeginCommandBuffer": "libvulkan.so.1", "vkEndCommandBuffer": "libvulkan.so.1", "vkResetCommandBuffer": "libvulkan.so.1",
	"vkQueueSubmit": "libvulkan.so.1", "vkQueueWaitIdle": "libvulkan.so.1",
	"vkCreateShaderModule": "libvulkan.so.1", "vkDestroyShaderModule": "libvulkan.so.1",
	"vkCreateBuffer": "libvulkan.so.1", "vkDestroyBuffer": "libvulkan.so.1", "vkGetBufferMemoryRequirements": "libvulkan.so.1",
	"vkGetPhysicalDeviceMemoryProperties": "libvulkan.so.1", "vkAllocateMemory": "libvulkan.so.1", "vkFreeMemory": "libvulkan.so.1",
	"vkBindBufferMemory": "libvulkan.so.1", "vkMapMemory": "libvulkan.so.1", "vkUnmapMemory": "libvulkan.so.1",
	"vkCreateDescriptorSetLayout": "libvulkan.so.1", "vkDestroyDescriptorSetLayout": "libvulkan.so.1",
	"vkCreatePipelineLayout": "libvulkan.so.1", "vkDestroyPipelineLayout": "libvulkan.so.1",
	"vkCreateComputePipelines": "libvulkan.so.1", "vkDestroyPipeline": "libvulkan.so.1",
	"vkCreateDescriptorPool": "libvulkan.so.1", "vkDestroyDescriptorPool": "libvulkan.so.1",
	"vkAllocateDescriptorSets": "libvulkan.so.1", "vkUpdateDescriptorSets": "libvulkan.so.1",
	"vkCmdBindPipeline": "libvulkan.so.1", "vkCmdBindDescriptorSets": "libvulkan.so.1", "vkCmdPushConstants": "libvulkan.so.1",
	"vkCmdDispatch": "libvulkan.so.1", "vkCmdPipelineBarrier": "libvulkan.so.1",
}

func BuildCompilerOwnedSurfaceV2VulkanObject() (*tobj.Object, error) {
	return surfaceV2VulkanObject()
}

var surfaceV2VulkanObject = tobj.CacheObject(buildSurfaceV2VulkanObject)

func buildSurfaceV2VulkanObject() (*tobj.Object, error) {
	if got := fmt.Sprintf("%x", sha256.Sum256(embeddedSurfaceV2VulkanLinuxX64Source)); got != compilerOwnedSurfaceV2VulkanSourceSHA256 {
		return nil, fmt.Errorf("compiler-owned Vulkan source sha256 mismatch")
	}
	if got := fmt.Sprintf("%x", sha256.Sum256(embeddedSurfaceV2VulkanProbeShaderSource)); got != compilerOwnedSurfaceV2VulkanShaderSourceSHA256 {
		return nil, fmt.Errorf("compiler-owned Vulkan shader source sha256 mismatch")
	}
	if got := fmt.Sprintf("%x", sha256.Sum256(embeddedSurfaceV2VulkanMinimalHeader)); got != compilerOwnedSurfaceV2VulkanHeaderSHA256 {
		return nil, fmt.Errorf("compiler-owned Vulkan minimal header sha256 mismatch")
	}
	if got := fmt.Sprintf("%x", sha256.Sum256(embeddedSurfaceV2VulkanLinuxX64Object)); got != compilerOwnedSurfaceV2VulkanObjectSHA256 {
		return nil, fmt.Errorf("compiler-owned Vulkan object sha256 mismatch")
	}
	allowed := make(map[string]struct{}, len(compilerOwnedSurfaceV2VulkanSignatures))
	for name := range compilerOwnedSurfaceV2VulkanSignatures {
		allowed[name] = struct{}{}
	}
	object, err := readTrustedELFObject(embeddedSurfaceV2VulkanLinuxX64Object, "surface-v2-vulkan", "runtime", compilerOwnedSurfaceV2VulkanSignatures, allowed, compilerOwnedSurfaceV2VulkanImports)
	if err != nil {
		return nil, err
	}
	object.Target = "linux-x64"
	object.Module = "__surface_v2_vulkan_rt"
	return object, nil
}
