package wasm32_web

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"tetra_language/compiler/ir/model"
)

func TestLinkObjectImportsOnlyUsedSurfaceV2RuntimeSymbols(t *testing.T) {
	obj, err := CodegenObject([]ir.IRFunc{{
		Name:        "main",
		ReturnSlots: 1,
		Instrs: []ir.IRInstr{
			{
				Kind:     ir.IRCall,
				Name:     "__tetra_surface_v2_abi_version",
				ArgSlots: 0,
				RetSlots: 1,
			},
			{Kind: ir.IRReturn},
		},
	}}, "main")
	if err != nil {
		t.Fatalf("CodegenObject: %v", err)
	}

	first, err := LinkObject(obj)
	if err != nil {
		t.Fatalf("LinkObject: %v", err)
	}
	second, err := LinkObject(obj)
	if err != nil {
		t.Fatalf("LinkObject repeat: %v", err)
	}
	if !bytes.Equal(first, second) {
		t.Fatalf("Surface v2 Web output is not deterministic")
	}

	imports := wasmImports(t, first)
	got := imports["tetra_surface_runtime_v2"]
	if !stringSetHas(got, "__tetra_surface_v2_abi_version") {
		t.Fatalf("Surface v2 imports = %#v", imports)
	}
	if stringSetHas(got, "__tetra_surface_v2_text_capabilities") {
		t.Fatalf("unused Surface v2 capability symbol was imported: %#v", imports)
	}

	unused, err := CodegenObject([]ir.IRFunc{{
		Name:        "main",
		ReturnSlots: 1,
		Instrs: []ir.IRInstr{
			{Kind: ir.IRConstI32, Imm: 0},
			{Kind: ir.IRReturn},
		},
	}}, "main")
	if err != nil {
		t.Fatalf("CodegenObject unused: %v", err)
	}
	unusedModule, err := LinkObject(unused)
	if err != nil {
		t.Fatalf("LinkObject unused: %v", err)
	}
	if got := wasmImports(t, unusedModule)["tetra_surface_runtime_v2"]; len(got) != 0 {
		t.Fatalf("unused program imported Surface v2 runtime: %#v", got)
	}
}

func TestLoaderRejectsHostileAggregateTextRequestBeforeSidecarAllocation(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not found; skipping real Surface v2 Web loader execution")
	}

	tmp := t.TempDir()
	loader := strings.Replace(
		string(LoaderModule("app.wasm")),
		"function createSurfaceRuntimeV2(instanceRef, textRuntime)",
		"export function createSurfaceRuntimeV2(instanceRef, textRuntime)",
		1,
	)
	if !strings.Contains(loader, "export function createSurfaceRuntimeV2") {
		t.Fatal("failed to expose generated Surface v2 bridge for execution test")
	}
	if strings.Contains(loader, ".slice()") {
		t.Fatal("generated Surface v2 bridge retained an unbudgeted transient output copy")
	}
	loaderPath := filepath.Join(tmp, "loader.mjs")
	if err := os.WriteFile(loaderPath, []byte(loader), 0o600); err != nil {
		t.Fatalf("write generated Surface v2 loader: %v", err)
	}
	scriptPath := filepath.Join(tmp, "hostile.mjs")
	script := `
import { createSurfaceRuntimeV2 } from "./loader.mjs";
const appMemory = new WebAssembly.Memory({ initial: 160 });
const instanceRef = { instance: { exports: { memory: appMemory } } };
let allocCalls = 0;
const frees = [];
const runtimeMemory = new WebAssembly.Memory({ initial: 1, maximum: 512 });
const runtime = { exports: {
  memory: runtimeMemory,
  __tetra_surface_v2_text_capabilities() { return 7; },
  __tetra_surface_v2_text_alloc() { allocCalls++; return 64 + allocCalls * 16; },
  __tetra_surface_v2_text_free(pointer) { frees.push(pointer >>> 0); },
  __tetra_surface_v2_register_font() { throw new Error("hostile request reached sidecar"); },
  __tetra_surface_v2_release_font() { return 0; },
  __tetra_surface_v2_shape_utf8() { throw new Error("hostile request reached sidecar"); },
  __tetra_surface_v2_raster_glyph() { throw new Error("hostile request reached sidecar"); },
} };
const bridge = createSurfaceRuntimeV2(instanceRef, runtime);
const textBytes = 1024 * 1024;
const outputWords = (1024 * 1024) / 4 + 1;
const result = bridge.__tetra_surface_v2_shape_utf8(
  1, 0, textBytes, (1 << 20) | (16 * 64),
  textBytes, outputWords, textBytes + 4, 0,
);
if (result !== 1) throw new Error("hostile aggregate result=" + result);
if (allocCalls !== 0) throw new Error("sidecar allocations before rejection=" + allocCalls);
if (frees.length !== 0) throw new Error("unexpected frees=" + frees);

let nextPointer = 32;
runtime.exports.__tetra_surface_v2_text_alloc = () => {
  allocCalls++;
  if (allocCalls === 3) return 0;
  nextPointer += 32;
  return nextPointer;
};
allocCalls = 0;
let failed = false;
try {
  const status = bridge.__tetra_surface_v2_shape_utf8(1, 0, 16, (1 << 20) | (16 * 64), 32, 24, 128, 0);
  failed = status === 7;
} catch (error) {
  throw new Error("allocation failure escaped status ABI: " + error);
}

if (!failed) throw new Error("allocation failure did not propagate");
if (frees.join(",") !== "96,64") throw new Error("cleanup order=" + frees.join(","));
console.log("surface-v2-web-text-budget-ok");
`
	if err := os.WriteFile(scriptPath, []byte(strings.TrimSpace(script)+"\n"), 0o600); err != nil {
		t.Fatalf("write Surface v2 hostile request runner: %v", err)
	}
	out, err := exec.Command(node, scriptPath).CombinedOutput()
	if err != nil {
		t.Fatalf("execute generated Surface v2 loader budget test: %v\n%s", err, out)
	}
	if !strings.Contains(string(out), "surface-v2-web-text-budget-ok") {
		t.Fatalf("Surface v2 loader budget output = %q", out)
	}
}

func TestLoaderBridgesAllocationSnapshotWithPersistentCopyBuffer(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not found; skipping real Surface v2 Web loader execution")
	}

	tmp := t.TempDir()
	loader := strings.Replace(
		string(LoaderModule("app.wasm")),
		"function createSurfaceRuntimeV2(instanceRef, textRuntime)",
		"export function createSurfaceRuntimeV2(instanceRef, textRuntime)",
		1,
	)
	loaderPath := filepath.Join(tmp, "loader.mjs")
	if err := os.WriteFile(loaderPath, []byte(loader), 0o600); err != nil {
		t.Fatalf("write generated Surface v2 loader: %v", err)
	}
	scriptPath := filepath.Join(tmp, "allocation-snapshot.mjs")
	script := `
import { createSurfaceRuntimeV2 } from "./loader.mjs";
const appMemory = new WebAssembly.Memory({ initial: 1 });
const instanceRef = { instance: { exports: { memory: appMemory } } };
const runtimeMemory = new WebAssembly.Memory({ initial: 1, maximum: 512 });
let allocCalls = 0;
let snapshotCalls = 0;
const runtime = { exports: {
  memory: runtimeMemory,
  __tetra_surface_v2_text_alloc(bytes) {
    allocCalls++;
    if ((bytes | 0) !== 16) throw new Error("snapshot allocation bytes=" + bytes);
    return 64;
  },
  __tetra_surface_v2_text_free() { throw new Error("persistent snapshot buffer was freed"); },
  __tetra_surface_v2_allocation_snapshot(pointer, capacity) {
    snapshotCalls++;
    if ((pointer | 0) !== 64 || (capacity | 0) !== 4) throw new Error("snapshot ABI arguments");
    new Int32Array(runtimeMemory.buffer, pointer >>> 0, 4).set([11, 22, 33, 44]);
    return 0;
  },
} };
const bridge = createSurfaceRuntimeV2(instanceRef, runtime);
const appOut = new Int32Array(appMemory.buffer, 128, 4);
appOut.set([-1, -1, -1, -1]);
if ((bridge.__tetra_surface_v2_allocation_snapshot(128, 3) | 0) !== 4) throw new Error("short capacity status");
if (appOut.some((word) => word !== -1)) throw new Error("short capacity mutated output");
if (allocCalls !== 0 || snapshotCalls !== 0) throw new Error("short capacity reached sidecar");
if ((bridge.__tetra_surface_v2_allocation_snapshot(128, 4) | 0) !== 0) throw new Error("first snapshot status");
if (appOut.join(",") !== "11,22,33,44") throw new Error("first snapshot output=" + appOut.join(","));
appOut.fill(0);
if ((bridge.__tetra_surface_v2_allocation_snapshot(128, 4) | 0) !== 0) throw new Error("second snapshot status");
if (allocCalls !== 1 || snapshotCalls !== 2) throw new Error("bridge was not persistent alloc=" + allocCalls + " calls=" + snapshotCalls);
if ((bridge.__tetra_surface_v2_allocation_snapshot(65532, 4) | 0) !== 1) throw new Error("invalid app range status");
if (snapshotCalls !== 2) throw new Error("invalid app range reached sidecar");
console.log("surface-v2-web-allocation-snapshot-ok");
`
	if err := os.WriteFile(scriptPath, []byte(strings.TrimSpace(script)+"\n"), 0o600); err != nil {
		t.Fatalf("write Surface v2 allocation snapshot runner: %v", err)
	}
	out, err := exec.Command(node, scriptPath).CombinedOutput()
	if err != nil {
		t.Fatalf("execute generated Surface v2 allocation snapshot bridge test: %v\n%s", err, out)
	}
	if !strings.Contains(string(out), "surface-v2-web-allocation-snapshot-ok") {
		t.Fatalf("Surface v2 allocation snapshot bridge output = %q", out)
	}
}

func TestLinkObjectImportsUsedSurfaceV2TextSymbolWithEightSlots(t *testing.T) {
	obj, err := CodegenObject([]ir.IRFunc{{
		Name:        "main",
		ReturnSlots: 1,
		Instrs: []ir.IRInstr{
			{Kind: ir.IRConstI32, Imm: 0},
			{Kind: ir.IRConstI32, Imm: 1},
			{Kind: ir.IRConstI32, Imm: 2},
			{Kind: ir.IRConstI32, Imm: 3},
			{Kind: ir.IRConstI32, Imm: 4},
			{Kind: ir.IRConstI32, Imm: 5},
			{Kind: ir.IRConstI32, Imm: 6},
			{Kind: ir.IRConstI32, Imm: 7},
			{
				Kind:     ir.IRCall,
				Name:     "__tetra_surface_v2_shape_utf8",
				ArgSlots: 8,
				RetSlots: 1,
			},
			{Kind: ir.IRReturn},
		},
	}}, "main")
	if err != nil {
		t.Fatalf("CodegenObject: %v", err)
	}
	module, err := LinkObject(obj)
	if err != nil {
		t.Fatalf("LinkObject: %v", err)
	}
	got := wasmImports(t, module)["tetra_surface_runtime_v2"]
	if !stringSetHas(got, "__tetra_surface_v2_shape_utf8") {
		t.Fatalf("Surface v2 text imports = %#v", got)
	}
	if stringSetHas(got, "__tetra_surface_v2_raster_glyph") {
		t.Fatalf("unused Surface v2 raster symbol was imported: %#v", got)
	}
}

func TestLoaderModuleProvidesHonestSurfaceV2Handshake(t *testing.T) {
	src := string(LoaderModule("app.wasm"))
	for _, want := range []string{
		"tetra_surface_runtime_v2: createSurfaceRuntimeV2(instanceRef, textRuntime)",
		"tetra_surface_host_v1: surfaceHost || createSurfaceHost(instanceRef)",
		"export async function instantiateTetra(\n" +
			"  moduleURL = TETRA_WASM_URL, textRuntimeURL = null, surfaceHost = null,\n" +
			"  surfaceHostV2 = null, verifiedModuleBytes = null, surfaceWebOptions = null,\n",
		"__tetra_surface_v2_abi_version()",
		"__tetra_surface_v2_text_capabilities()",
		"__tetra_surface_v2_register_font(fontPtr, fontLen, faceIndex, flags, outHandlePtr)",
		"__tetra_surface_v2_release_font(handle)",
		"__tetra_surface_v2_shape_utf8(handle, textPtr, textLen, styleWord, outPtr, outWordCap," +
			"\n      requiredPtr, flags)",
		"__tetra_surface_v2_raster_glyph(handle, glyphID, size26_6, pixelsPtr, pixelCap, metricsPtr," +
			"\n      metricCap, requiredPtr)",
		"__tetra_surface_v2_allocation_snapshot(outPtr, outWordCap)",
		"__tetra_surface_v2_asset_capabilities()",
		"__tetra_surface_v2_asset_sha256(bytesPtr, bytesLen, outPtr, outWordCap)",
		"__tetra_surface_v2_asset_probe(bytesPtr, bytesLen, format, maxInput, maxWidth, maxHeight," +
			"\n      maxDecoded, maxMillis, infoPtr, infoWordCap)",
		"__tetra_surface_v2_asset_decode(bytesPtr, bytesLen, format, maxInput, maxWidth, maxHeight," +
			"\n      maxDecoded, maxMillis, pixelsPtr, pixelCap, infoPtr, infoWordCap, requiredPtr," +
			"\n      requiredWordCap)",
		"surfaceV2TextImportUsed(module)",
		"loadSurfaceV2TextRuntime(runtimeURL)",
		"app.surface-v2-text.wasm",
		TextRuntimeWASMSHA256(),
		"forbidden text runtime import",
		"return 2;",
	} {
		if !strings.Contains(src, want) {
			t.Fatalf("loader missing %q:\n%s", want, src)
		}
	}
	if strings.Contains(src, "return -5;") {
		t.Fatalf("loader retained unsupported Surface v2 text stub:\n%s", src)
	}
}

func TestLoaderProvidesFailClosedVulkanStubsWithoutTextRuntime(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not found; skipping real Surface v2 Vulkan stub execution")
	}

	tmp := t.TempDir()
	loader := strings.Replace(
		string(LoaderModule("app.wasm")),
		"function createSurfaceRuntimeV2(instanceRef, textRuntime)",
		"export function createSurfaceRuntimeV2(instanceRef, textRuntime)",
		1,
	)
	loaderPath := filepath.Join(tmp, "loader.mjs")
	if err := os.WriteFile(loaderPath, []byte(loader), 0o600); err != nil {
		t.Fatalf("write generated Surface v2 loader: %v", err)
	}
	scriptPath := filepath.Join(tmp, "vulkan-stubs.mjs")
	script := `
import { createSurfaceRuntimeV2 } from "./loader.mjs";
const memory = new WebAssembly.Memory({ initial: 1 });
const instanceRef = { instance: { exports: { memory } } };
const bridge = createSurfaceRuntimeV2(instanceRef, null);
const words = new Int32Array(memory.buffer, 64, 32);
words.fill(0x12345678);
if ((bridge.__tetra_surface_v2_vulkan_abi_version() | 0) !== 0) throw new Error("Vulkan ABI advertised on Web");
for (const [name, args] of [
  ["__tetra_surface_v2_vulkan_probe", [64, 8]],
  ["__tetra_surface_v2_vulkan_device_create", [64, 8]],
  ["__tetra_surface_v2_vulkan_device_destroy", [64, 8]],
  ["__tetra_surface_v2_vulkan_submit_empty", [64, 8]],
  ["__tetra_surface_v2_vulkan_shader_probe", [64, 8]],
  ["__tetra_surface_v2_vulkan_compute_probe", [64, 8, 96, 8]],
  ["__tetra_surface_v2_vulkan_fill_bgra", [64, 8, 96, 8, 128, 8]],
  ["__tetra_surface_v2_vulkan_fill_bgra_batch", [64, 8, 96, 8, 128, 8]],
  ["__tetra_surface_v2_vulkan_stats", [64, 8, 96, 8]],
]) {
  if ((bridge[name](...args) | 0) !== 8) throw new Error(name + " did not fail unsupported");
}
if (words.some((word) => word !== 0x12345678)) throw new Error("Vulkan stub mutated caller memory");
console.log("surface-v2-web-vulkan-stubs-ok");
`
	if err := os.WriteFile(scriptPath, []byte(strings.TrimSpace(script)+"\n"), 0o600); err != nil {
		t.Fatalf("write Surface v2 Vulkan stub runner: %v", err)
	}
	out, err := exec.Command(node, scriptPath).CombinedOutput()
	if err != nil {
		t.Fatalf("execute generated Surface v2 Vulkan stub test: %v\n%s", err, out)
	}
	if !strings.Contains(string(out), "surface-v2-web-vulkan-stubs-ok") {
		t.Fatalf("Surface v2 Vulkan stub output = %q", out)
	}
}
