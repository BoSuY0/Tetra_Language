package buildnative

import (
	"os/exec"
	"testing"

	"tetra_language/compiler/internal/format/elf"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/linker"
)

func TestCompilerOwnedSurfaceV2VulkanObjectCallsPinnedLoaderLazily(t *testing.T) {
	object, err := BuildCompilerOwnedSurfaceV2VulkanObject()
	if err != nil {
		t.Fatal(err)
	}
	if object.Target != "linux-x64" || object.Module != "__surface_v2_vulkan_rt" {
		t.Fatalf("Vulkan object identity = %s/%s", object.Target, object.Module)
	}
	imports := map[string]bool{}
	for _, reloc := range object.Relocs {
		if reloc.Kind == tobj.RelocImportCallRel32 {
			imports[reloc.Name] = true
		}
	}
	for _, name := range []string{"vkEnumerateInstanceVersion", "vkCreateInstance", "vkEnumeratePhysicalDevices", "vkGetPhysicalDeviceQueueFamilyProperties", "vkCreateDevice", "vkGetDeviceQueue", "vkDeviceWaitIdle", "vkDestroyDevice", "vkDestroyInstance", "vkCreateCommandPool", "vkDestroyCommandPool", "vkAllocateCommandBuffers", "vkFreeCommandBuffers", "vkBeginCommandBuffer", "vkEndCommandBuffer", "vkResetCommandBuffer", "vkQueueSubmit", "vkQueueWaitIdle", "vkCreateShaderModule", "vkDestroyShaderModule"} {
		if !imports["libvulkan.so.1:"+name] {
			t.Fatalf("missing Vulkan import %s: %#v", name, imports)
		}
	}

	main := &tobj.Object{
		Target: "linux-x64", Module: "surface.vulkan.probe.main",
		Code: []byte{
			0x48, 0x83, 0xec, 0x18,
			0x48, 0x8d, 0x3c, 0x24,
			0xbe, 0x01, 0x00, 0x00, 0x00,
			0xe8, 0x00, 0x00, 0x00, 0x00,
			0x85, 0xc0, 0x75, 0x0e,
			0x8b, 0x04, 0x24, 0x85, 0xc0, 0x74, 0x07,
			0x31, 0xc0, 0x48, 0x83, 0xc4, 0x18, 0xc3,
			0xb8, 0x01, 0x00, 0x00, 0x00, 0x48, 0x83, 0xc4, 0x18, 0xc3,
		},
		Symbols: []tobj.Symbol{
			{
				Name:         "surface.vulkan.probe.main",
				Section:      tobj.SymbolSectionCodeV1,
				Offset:       0,
				HasSignature: true,
				ReturnSlots:  1,
			},
		},
		Relocs: []tobj.Reloc{
			{Kind: tobj.RelocCallRel32, At: 14, Name: "__tetra_surface_v2_vulkan_probe"},
		},
	}
	profile, err := tobj.NewObjectRequirementProfileV1(
		main.Target,
		tobj.ObjectRequirementOwnerSurfaceRenderV1|
			tobj.ObjectRequirementOwnerSurfaceTextV1,
	)
	if err != nil {
		t.Fatal(err)
	}
	main.RequirementProfile = &profile
	image, err := linker.LinkLinuxX64([]*tobj.Object{main, object}, "surface.vulkan.probe.main")
	if err != nil {
		t.Fatal(err)
	}
	if len(image.DynamicImports) != len(imports) {
		t.Fatalf("linked Vulkan imports = %#v", image.DynamicImports)
	}
	path := t.TempDir() + "/surface-vulkan-probe"
	if err := elf.WriteELF64LinuxX64(path, image); err != nil {
		t.Fatal(err)
	}
	if output, err := exec.Command(path).CombinedOutput(); err != nil {
		t.Fatalf("real Vulkan loader probe failed: %v output=%q", err, output)
	}
}
