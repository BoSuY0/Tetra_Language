package wgsl_test

import (
	"strings"
	"testing"

	"tetra_language/compiler/codegen/wgsl"
	frontend "tetra_language/compiler/frontend/syntax"
	ir "tetra_language/compiler/ir/renderir"
	"tetra_language/compiler/sema/shader"
)

func TestMaterializeRenderIRStagesAndBindings(t *testing.T) {
	const source = `@shader(vertex)
func screen(@location(1) vertex: vec2, @builtin(instance_index) index: u32) -> (vec4, u32):
    return (vec4(vertex, 0, 1), index)

@shader(fragment)
func shade(
    @location(0) index: u32, @builtin(frag_coord) pixel: vec4,
    @binding(1, 0) image: texture2d, @binding(1, 1) filter: sampler,
    @binding(3, 0) settings: uniform<vec2>, bias: push<vec3>, gain: push<f32>
) -> vec4:
    if comptime TargetCaps.has_gpu && TargetCaps.memory_limit == 0 && !TargetCaps.has_simd:
        let edge = abs(length(pixel.xy) - bias.x)
        let width = fwidth(edge)
        return vec4(sample(image, filter, settings).rgb * vec3(width * gain), 1)
    else:
        return never_checked()

@shader(compute)
@workgroup_size(8, 4, 2)
func update(
    @builtin(global_id) id: vec3<u32>,
    @binding(0, 0) input: storage<i32>, @binding(0, 1) output: storage<i32>
) -> void:
    let value = input[id.x]
    let denom = id.y as i32
    output[id.z] = value / denom
`
	file, err := frontend.ParseFile([]byte(source), "stages.t4")
	if err != nil {
		t.Fatal(err)
	}
	module, err := shader.CheckFile(file, ir.TargetCaps{HasGPU: true})
	if err != nil {
		t.Fatal(err)
	}
	shaders, err := wgsl.Compile(module)
	if err != nil {
		t.Fatal(err)
	}
	if len(shaders) != 3 {
		t.Fatalf("compiled %d entries", len(shaders))
	}
	byName := make(map[string]wgsl.Shader)
	for _, entry := range shaders {
		byName[entry.Name] = entry
	}
	require := func(name string, fragments ...string) {
		t.Helper()
		entry := byName[name]
		for _, text := range fragments {
			if !strings.Contains(entry.Source, text) {
				t.Errorf("%s: missing %s in\n%s", name, text, entry.Source)
			}
		}
	}
	require("screen", "@vertex", "@builtin(position)", "@location(0) @interpolate(flat)",
		"@builtin(instance_index)", "@location(1)")
	require("shade", "@fragment", "@location(0) @interpolate(flat)", "@group(1) @binding(0)",
		"texture_2d<f32>", "textureSampleLevel(", "fwidthFine(", "var<uniform>")
	require("update", "@compute", "@workgroup_size(8, 4, 2)", "@builtin(global_invocation_id)",
		"var<storage, read>", "var<storage, read_write>", "arrayLength(&b0)", "arrayLength(&b1)",
		"bitcast<i32>", "select(", "/ select(")
	shade := byName["shade"]
	if shade.Push == nil || shade.Push.Set != 3 || shade.Push.Slot == 0 || shade.Push.Size != 16 ||
		shade.PushBytes != 16 || len(shade.Samples) != 1 {
		t.Fatalf("wrong push layout or sampler binding: %+v", shade)
	}
}

func TestMaterializeRejectsInvalidKernelAndOutOfRangeWebGPUBinding(t *testing.T) {
	k := ir.Kernel{Name: "compute", Stage: ir.Compute}
	if _, err := (wgsl.Materializer{}).Materialize(k); err == nil {
		t.Fatal("accepted compute kernel without a workgroup size")
	}
	k.WorkgroupSize = [3]uint32{1, 1, 1}
	k.Bindings = []ir.Binding{{Name: "data", Kind: ir.Storage, Type: ir.Vec4,
		BindingKey: ir.BindingKey{Set: 4}}}
	k.Body.Return = &ir.Return{}
	if _, err := (wgsl.Materializer{}).Materialize(k); err == nil {
		t.Fatal("accepted a group outside the WebGPU core limit")
	}
}
