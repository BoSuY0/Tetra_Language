package buildnative

import (
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/surfacebundle"
)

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
	for _, input := range []struct{ name, digest string }{
		{"native/surface_v2_vulkan_linux_x64.c", compilerOwnedSurfaceV2VulkanSourceSHA256},
		{"native/surface_v2_vulkan_probe.comp", compilerOwnedSurfaceV2VulkanShaderSourceSHA256},
		{"native/surface_v2_vulkan_probe_spv.h", compilerOwnedSurfaceV2VulkanShaderHeaderSHA256},
		{"native/surface_v2_vulkan_minimal.h", compilerOwnedSurfaceV2VulkanHeaderSHA256},
		{"native/surface_vulkan_scene.h", compilerOwnedSurfaceV2VulkanSceneSHA256},
		{"native/surface_vulkan_renderer.h", compilerOwnedSurfaceV2VulkanRendererSHA256},
	} {
		if _, err := surfacebundle.Read(input.name, input.digest); err != nil {
			return nil, err
		}
	}
	raw, err := surfacebundle.Read("objects/surface_v2_vulkan_linux_x64.o",
		compilerOwnedSurfaceV2VulkanObjectSHA256)
	if err != nil {
		return nil, err
	}
	allowed := make(map[string]struct{}, len(compilerOwnedSurfaceV2VulkanSignatures))
	for name := range compilerOwnedSurfaceV2VulkanSignatures {
		allowed[name] = struct{}{}
	}
	object, err := readTrustedELFObject(raw, "surface-v2-vulkan", "runtime",
		compilerOwnedSurfaceV2VulkanSignatures, allowed, compilerOwnedSurfaceV2VulkanImports)
	if err != nil {
		return nil, err
	}
	object.Target = "linux-x64"
	object.Module = "__surface_v2_vulkan_rt"
	return object, nil
}
