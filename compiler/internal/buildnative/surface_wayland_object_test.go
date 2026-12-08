package buildnative

import (
	"testing"

	"tetra_language/compiler/internal/format/tobj"
)

func TestSurfaceWaylandRuntimeUsesThePinnedSwapchainAndCopy(t *testing.T) {
	object, err := BuildCompilerOwnedSurfaceWaylandObject()
	if err != nil {
		t.Fatal(err)
	}
	if object.Target != "linux-x64" || object.Module != "__surface_host_v2_linux_rt" {
		t.Fatalf("Wayland host identity = %s/%s", object.Target, object.Module)
	}
	imports := make(map[string]bool)
	for _, reloc := range object.Relocs {
		if reloc.Kind == tobj.RelocImportCallRel32 {
			imports[reloc.Name] = true
		}
	}
	for _, name := range []string{
		"libwayland-client.so.0:wl_display_connect_to_fd",
		"libvulkan.so.1:vkCreateWaylandSurfaceKHR",
		"libvulkan.so.1:vkAcquireNextImageKHR",
		"libvulkan.so.1:vkCmdCopyBufferToImage",
		"libvulkan.so.1:vkQueuePresentKHR",
	} {
		if !imports[name] {
			t.Errorf("missing managed host import %q", name)
		}
	}
	if imports["libvulkan.so.1:vkCmdCopyImageToBuffer"] {
		t.Error("the presentation host imports a readback command")
	}
}
