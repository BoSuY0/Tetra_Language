package shader

import (
	"strings"
	"testing"

	frontend "tetra_language/compiler/frontend/syntax"
	ir "tetra_language/compiler/ir/renderir"
)

func TestShaderTargetCapsPruneBeforeTypeAndEffectChecking(t *testing.T) {
	const source = `@shader(fragment)
func shade() -> vec4:
    if comptime TargetCaps.has_gpu && TargetCaps.memory_limit >= 1024:
        print(123)
        return vec4(9)
    else if comptime TargetCaps.pixel_format == "rgba32f" && !TargetCaps.has_simd:
        return vec4(1, 0, 0, 1)
    else:
        return vec4(0)
`
	file, err := frontend.ParseFile([]byte(source), "caps.tetra")
	if err != nil {
		t.Fatal(err)
	}
	m, err := CheckFile(file, ir.TargetCaps{HasGPU: true, MemoryLimit: 512})
	if err != nil {
		t.Fatal(err)
	}
	k := m.Kernels[0]
	for _, i := range k.Body.Instructions {
		if i.Op == ir.If {
			t.Fatal("comptime condition survived in RenderIR")
		}
	}
	if k.Body.Instructions[0].Imm != 0x3f800000 {
		t.Fatal("wrong branch survived")
	}
	if _, err := CheckFile(file, ir.TargetCaps{HasGPU: true, MemoryLimit: 1024}); err == nil ||
		!strings.Contains(err.Error(), "pure shader") {
		t.Fatalf("expected a purity error when selecting the other branch, got %v", err)
	}
}

func TestShaderRejectsImpureOrIllTypedSource(t *testing.T) {
	tests := []struct{ name, body, want string }{
		{"allocation", "let a = alloc(1)\nreturn vec4(1)", "pure shader operation"},
		{"io", "print(1)\nreturn vec4(1)", "pure shader"},
		{"actor", "let a = await receive()\nreturn vec4(1)", "pure shader"},
		{"call", "return host()", "pure shader operation"},
		{"type", "return vec3(1)", "expected vec4, got vec3"},
		{"f64", "return vec4(1.0f64)", "do not support f64"},
		{"sample", "return sample(0, 0, vec3(1))", "expected texture2d"},
		{"mutable local", "var a = 1\nreturn vec4(1)", "must be immutable"},
		{"divergent derivative", "if x > 0 { return vec4(fwidth(x)) }\nreturn vec4(1)",
			"uniform fragment"},
		{"escaping local", "if x > 0 { let c = vec4(0) }\nreturn c", "unknown shader value"},
		{"missing return", "if x > 0 { return vec4(1) }", "without a return"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			source := "@shader(fragment)\nfn shade(x: f32) -> vec4 {\n" + test.body + "\n}\n"
			file, err := frontend.ParseFile([]byte(source), "invalid.tetra")
			if err != nil {
				t.Fatal(err)
			}
			_, err = CheckFile(file, ir.TargetCaps{})
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("expected %q, got %v", test.want, err)
			}
		})
	}
}
