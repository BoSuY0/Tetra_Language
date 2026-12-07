package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"

	"tetra_language/compiler/internal/buildnative/internal/objectembed"
)

const packagePath = "../../../packages/tetra-surface/"

func main() {
	dir, err := os.MkdirTemp("", "tetra-vulkan-")
	must(err)
	defer os.RemoveAll(dir)
	source := packagePath + "native/surface_v2_vulkan_linux_x64.c"
	shaderSource := packagePath + "native/surface_v2_vulkan_probe.comp"
	shaderObject := filepath.Join(dir, "probe.spv")
	shader := exec.Command("glslc", "--target-env=vulkan1.0", "-O", shaderSource, "-o", shaderObject)
	shader.Env = append(os.Environ(), "LC_ALL=C", "SOURCE_DATE_EPOCH=0")
	output, err := shader.CombinedOutput()
	if err != nil {
		must(fmt.Errorf("shader: %w\n%s", err, output))
	}
	shaderRaw, err := os.ReadFile(shaderObject)
	must(err)
	if len(shaderRaw)%4 != 0 {
		must(fmt.Errorf("SPIR-V size is not word aligned"))
	}
	var header bytes.Buffer
	fmt.Fprintln(&header, "#include <stdint.h>\nstatic const uint32_t tetra_vulkan_probe_spv[] = {")
	for at := 0; at < len(shaderRaw); at += 4 {
		fmt.Fprintf(&header, "0x%08xu,", binary.LittleEndian.Uint32(shaderRaw[at:at+4]))
	}
	fmt.Fprintln(&header, "};")
	must(os.WriteFile(filepath.Join(dir, "surface_v2_vulkan_probe_spv.h"), header.Bytes(), 0o644))
	compiled := filepath.Join(dir, "compiled.o")
	object := filepath.Join(dir, "runtime.o")
	cmd := exec.Command("clang", "-std=c11", "-Oz", "-ffreestanding", "-fno-builtin", "-fno-jump-tables", "-fno-stack-protector", "-fno-asynchronous-unwind-tables", "-fno-unwind-tables", "-fno-ident", "-fvisibility=hidden", "-I", dir, "-c", source, "-o", compiled)
	cmd.Env = append(os.Environ(), "LC_ALL=C", "SOURCE_DATE_EPOCH=0")
	output, err = cmd.CombinedOutput()
	if err != nil {
		must(fmt.Errorf("compile: %w\n%s", err, output))
	}
	link := exec.Command("ld", "-r", "-T", "native/surface_v2_text_linux_x64.ld", "--gc-sections",
		"--undefined=__tetra_surface_v2_vulkan_abi_version", "--undefined=__tetra_surface_v2_vulkan_probe",
		"--undefined=__tetra_surface_v2_vulkan_device_create", "--undefined=__tetra_surface_v2_vulkan_device_destroy",
		"--undefined=__tetra_surface_v2_vulkan_submit_empty",
		"--undefined=__tetra_surface_v2_vulkan_shader_probe",
		"--undefined=__tetra_surface_v2_vulkan_compute_probe",
		"--undefined=__tetra_surface_v2_vulkan_fill_bgra",
		"--undefined=__tetra_surface_v2_vulkan_fill_bgra_batch",
		"--undefined=__tetra_surface_v2_vulkan_stats",
		compiled, "-o", object)
	link.Env = append(os.Environ(), "LC_ALL=C", "SOURCE_DATE_EPOCH=0")
	output, err = link.CombinedOutput()
	if err != nil {
		must(fmt.Errorf("link: %w\n%s", err, output))
	}
	raw, err := os.ReadFile(object)
	must(err)
	sourceRaw, err := os.ReadFile(source)
	must(err)
	shaderSourceRaw, err := os.ReadFile(shaderSource)
	must(err)
	headerRaw, err := os.ReadFile(packagePath + "native/surface_v2_vulkan_minimal.h")
	must(err)
	must(objectembed.Write("surface_vulkan_pins_generated.go",
		packagePath+"objects/surface_v2_vulkan_linux_x64.o", raw,
		objectembed.Sum("compilerOwnedSurfaceV2VulkanSourceSHA256", sourceRaw),
		objectembed.Sum("compilerOwnedSurfaceV2VulkanObjectSHA256", raw),
		objectembed.Sum("compilerOwnedSurfaceV2VulkanShaderSourceSHA256", shaderSourceRaw),
		objectembed.Sum("compilerOwnedSurfaceV2VulkanShaderObjectSHA256", shaderRaw),
		objectembed.Sum("compilerOwnedSurfaceV2VulkanHeaderSHA256", headerRaw),
	))
}

func must(err error) {
	if err != nil {
		panic(err)
	}
}
