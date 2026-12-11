package buildnative

import (
	"tetra_language/compiler/frontend/surfacebundle"
	"tetra_language/compiler/ir/format/tobj"
)

var surfaceWaylandObject = tobj.CacheObject(buildSurfaceWaylandObject)

func BuildCompilerOwnedSurfaceWaylandObject() (*tobj.Object, error) {
	return surfaceWaylandObject()
}

func buildSurfaceWaylandObject() (*tobj.Object, error) {
	for _, input := range []struct{ name, digest string }{
		{"native/surface_host_v2_linux_x64.c", compilerOwnedSurfaceHostV2SourceSHA256},
		{"native/surface_wayland_transport.c", compilerOwnedSurfaceWaylandTransportSHA256},
		{"native/surface_wayland_transport.h", compilerOwnedSurfaceWaylandTransportHeaderSHA256},
		{"native/surface_wayland_protocols.inc", compilerOwnedSurfaceWaylandProtocolSHA256},
		{"native/canvas_present.c", compilerOwnedSurfaceWaylandCanvasSHA256},
		{"native/surface_vulkan_wayland.h", compilerOwnedSurfaceWaylandCanvasHeaderSHA256},
		{"native/surface_vulkan_renderer.h", compilerOwnedSurfaceV2VulkanRendererSHA256},
		{"native/surface_vulkan_scene.h", compilerOwnedSurfaceV2VulkanSceneSHA256},
		{"native/surface_v2_vulkan_probe_spv.h", compilerOwnedSurfaceV2VulkanShaderHeaderSHA256},
		{"native/surface_linux.h", compilerOwnedSurfaceLinuxH},
		{"native/surface_linux_device.h", compilerOwnedSurfaceLinuxDeviceH},
		{"native/surface_linux_graph.h", compilerOwnedSurfaceLinuxGraphH},
		{"native/surface_linux_window.h", compilerOwnedSurfaceLinuxWindowH},
		{"native/surface_linux_wayland_wire.h", compilerOwnedSurfaceLinuxWaylandWireH},
		{"native/surface_linux_device.c", compilerOwnedSurfaceLinuxDeviceC},
		{"native/surface_linux_graph.c", compilerOwnedSurfaceLinuxGraphC},
		{"native/surface_linux_window.c", compilerOwnedSurfaceLinuxWindowC},
		{"native/surface_linux_wayland.c", compilerOwnedSurfaceLinuxWaylandC},
		{"native/surface_linux_x11.c", compilerOwnedSurfaceLinuxX11C},
		{"native/surface_linux_atlas.c", compilerOwnedSurfaceLinuxAtlasC},
		{"native/surface_linux_dispatch.c", compilerOwnedSurfaceLinuxDispatchC},
	} {
		if _, err := surfacebundle.Read(input.name, input.digest); err != nil {
			return nil, err
		}
	}
	raw, err := surfacebundle.Read("objects/surface_host_wayland_linux_x64.o",
		compilerOwnedSurfaceWaylandObjectSHA256)
	if err != nil {
		return nil, err
	}
	return readSurfaceHostObject(raw, "wayland-swapchain", surfaceWaylandImports())
}

func surfaceWaylandImports() map[string]string {
	imports := make(map[string]string)
	for _, name := range []string{
		"__errno_location", "calloc", "close", "free", "malloc", "memchr", "memcpy", "poll",
		"strcmp", "strlen",
	} {
		imports[name] = "libc.so.6"
	}
	for _, name := range []string{
		"wl_display_cancel_read", "wl_display_connect_to_fd", "wl_display_disconnect",
		"wl_display_dispatch_pending", "wl_display_flush", "wl_display_get_fd",
		"wl_display_prepare_read", "wl_display_read_events", "wl_proxy_add_dispatcher",
		"wl_proxy_destroy", "wl_proxy_get_id", "wl_proxy_get_version", "wl_proxy_marshal_array_flags",
	} {
		imports[name] = "libwayland-client.so.0"
	}
	for _, name := range []string{
		"vkAcquireNextImageKHR", "vkAllocateCommandBuffers", "vkAllocateDescriptorSets",
		"vkAllocateMemory", "vkBeginCommandBuffer", "vkBindBufferMemory", "vkCmdBindDescriptorSets",
		"vkCmdBindPipeline", "vkCmdClearColorImage", "vkCmdCopyBufferToImage", "vkCmdDispatch",
		"vkCmdFillBuffer", "vkCmdPipelineBarrier", "vkCmdPushConstants", "vkCreateBuffer",
		"vkCreateCommandPool", "vkCreateComputePipelines", "vkCreateDescriptorPool",
		"vkCreateDescriptorSetLayout", "vkCreateDevice", "vkCreateFence", "vkCreateInstance",
		"vkCreatePipelineLayout", "vkCreateSemaphore", "vkCreateShaderModule", "vkCreateSwapchainKHR",
		"vkCreateWaylandSurfaceKHR", "vkDestroyBuffer", "vkDestroyCommandPool",
		"vkDestroyDescriptorPool", "vkDestroyDescriptorSetLayout", "vkDestroyDevice",
		"vkDestroyFence", "vkDestroyInstance", "vkDestroyPipeline", "vkDestroyPipelineLayout",
		"vkDestroySemaphore", "vkDestroyShaderModule", "vkDestroySurfaceKHR",
		"vkDestroySwapchainKHR", "vkDeviceWaitIdle", "vkEndCommandBuffer", "vkEnumeratePhysicalDevices",
		"vkFreeMemory", "vkGetBufferMemoryRequirements", "vkGetDeviceQueue",
		"vkGetPhysicalDeviceMemoryProperties", "vkGetPhysicalDeviceQueueFamilyProperties",
		"vkGetPhysicalDeviceSurfaceCapabilitiesKHR", "vkGetPhysicalDeviceSurfaceFormatsKHR",
		"vkGetPhysicalDeviceSurfaceSupportKHR", "vkGetSwapchainImagesKHR", "vkMapMemory",
		"vkQueuePresentKHR", "vkQueueSubmit", "vkResetCommandBuffer", "vkResetFences", "vkUnmapMemory",
		"vkUpdateDescriptorSets", "vkWaitForFences",
	} {
		imports[name] = "libvulkan.so.1"
	}
	addLinuxSurfaceImports(imports)
	return imports
}
