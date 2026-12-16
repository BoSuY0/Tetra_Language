package buildnative

import (
	"bytes"
	"strings"
	"testing"

	"tetra_language/compiler/ir/format/tobj"
	"tetra_language/compiler/runtime/runtimeabi"
)

func TestSurfaceWaylandRuntimeUsesThePinnedSwapchainAndCopy(t *testing.T) {
	object, err := BuildCompilerOwnedSurfaceWaylandObject()
	if err != nil {
		t.Fatal(err)
	}
	if object.Target != "linux-x64" || object.Module != "__surface_host_v2_linux_rt" {
		t.Fatalf("Wayland host identity = %s/%s", object.Target, object.Module)
	}
	found := false
	for _, symbol := range object.Symbols {
		if symbol.NativeExport {
			if found || symbol.Name != runtimeabi.SurfaceLinuxDispatchSymbol ||
				!symbol.HasSignature || symbol.ParamSlots != 6 || symbol.ReturnSlots != 1 {
				t.Fatalf("unexpected C export: %+v", symbol)
			}
			found = true
		}
	}
	if !found {
		t.Fatal("missing programmable host C export")
	}
	imports := make(map[string]bool)
	for _, reloc := range object.Relocs {
		if reloc.Kind == tobj.RelocImportCallRel32 {
			if strings.HasPrefix(reloc.Name, "libvulkan.") {
				t.Errorf("eager Vulkan import %q prevents software startup", reloc.Name)
			}
			imports[reloc.Name] = true
		}
	}
	for _, name := range []string{
		"libwayland-client.so.0:wl_display_connect_to_fd",
		"libc.so.6:dlopen",
		"libc.so.6:dlsym",
		"libc.so.6:pthread_once",
		"libharfbuzz.so.0:hb_shape",
		"libfreetype.so.6:FT_Load_Glyph",
	} {
		if !imports[name] {
			t.Errorf("missing managed host import %q", name)
		}
	}
	for _, name := range []string{
		"libvulkan.so.1", "vkCreateWaylandSurfaceKHR", "vkAcquireNextImageKHR",
		"vkCmdCopyBufferToImage", "vkQueuePresentKHR", "vkCmdBeginRendering",
		"vkCreateXlibSurfaceKHR",
	} {
		if !bytes.Contains(object.Data, []byte(name+"\x00")) {
			t.Errorf("missing pinned runtime lookup %q", name)
		}
	}
}
