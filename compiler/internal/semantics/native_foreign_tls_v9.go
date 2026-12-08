package semantics

import (
	"fmt"

	"tetra_language/compiler/internal/frontend"
)

// The current V2 process entry proves a zero initial FS base. The Wayland
// swapchain and offscreen Vulkan objects need a dynamic ELF interpreter.
// That loader supplies foreign TLS before either host can be called.
// Do not issue an executable whose main-worker attach must reject its entry.
// Auto can start a fresh previous-default transaction after this refusal.
func checkNativeForeignTLSV9(name string, at frontend.Position, state *regionState) error {
	if state == nil || !state.explicitMemoryRuntimeV2 || !state.canonicalAggregateReleaseV1 {
		return nil
	}
	switch name {
	case "core.surface_v2_vulkan_abi_version", "core.surface_v2_vulkan_probe",
		"core.surface_v2_vulkan_device_create", "core.surface_v2_vulkan_device_destroy",
		"core.surface_v2_vulkan_submit_empty", "core.surface_v2_vulkan_shader_probe",
		"core.surface_v2_vulkan_compute_probe", "core.surface_v2_vulkan_fill_bgra",
		"core.surface_v2_vulkan_fill_bgra_batch", "core.surface_v2_vulkan_stats",
		"core.surface_host_v2_present_scene":
		return fmt.Errorf("%s: memory runtime v2 native Vulkan call '%s' requires "+
			"a proved foreign-TLS entry and call boundary; standalone V2 requires zero initial FS",
			frontend.FormatPos(at), name)
	default:
		return nil
	}
}
