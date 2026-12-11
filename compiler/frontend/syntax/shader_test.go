package frontend

import (
	"strings"
	"testing"
)

func TestShaderSyntaxStageAndParameterAttributes(t *testing.T) {
	file, err := ParseFile([]byte(`@workgroup_size(8, 4, 1)
@shader(compute)
fn blur(@builtin(global_id) id: vec3<u32>, @binding(2, 3) output: storage<vec4>) {
    if comptime TargetCaps.has_compute {
        output[id.x] = vec4(1)
    }
}
`), "compute.tetra")
	if err != nil {
		t.Fatal(err)
	}
	f := file.Funcs[0]
	if f.Shader.Stage != "compute" || f.Shader.WorkgroupSize != [3]uint32{8, 4, 1} ||
		f.Params[0].Shader.Builtin != "global_id" ||
		f.Params[1].Shader != (ShaderParamAttributes{Kind: "binding", Set: 2, Slot: 3}) ||
		!f.Body[0].(*IfStmt).Comptime {
		t.Fatalf("unexpected shader syntax tree: %+v", f)
	}
}

func TestShaderSyntaxRejectsInvalidAttributes(t *testing.T) {
	for _, tc := range []struct{ source, want string }{
		{"@shader(geometry)\nfn bad() -> void {}", "requires vertex, fragment, or compute"},
		{"@shader(vertex) @shader(fragment)\nfn bad() -> void {}", "duplicate @shader"},
		{"@workgroup_size(1, 1, 1)\nfn bad() -> void {}", "requires @shader(compute)"},
		{"@shader(vertex)\nvar value: i32 = 0", "invalid attributes on a global"},
	} {
		_, err := ParseFile([]byte(tc.source), "bad.tetra")
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("expected %q, got %v", tc.want, err)
		}
	}
}
