package semantics

import (
	"strings"
	"testing"

	frontend "tetra_language/compiler/frontend/syntax"
)

func TestShaderWorldKeepsHostAndRenderEntryPointsSeparate(t *testing.T) {
	const src = `@shader(fragment)
fn shade() -> vec4 { return vec4(1) }
fn main() -> i32 { return 0 }
`
	prog, err := frontend.Parse([]byte(src))
	if err != nil {
		t.Fatal(err)
	}
	checked, err := Check(prog)
	if err != nil {
		t.Fatal(err)
	}
	if checked.RenderIR == nil || len(checked.RenderIR.Kernels) != 1 ||
		checked.RenderIR.Kernels[0].Name != "shade" || len(checked.Funcs) != 1 ||
		checked.Funcs[0].Name != "main" {
		t.Fatal("shader was not partitioned from the host program")
	}
	prog, err = frontend.Parse([]byte(strings.Replace(src, "vec4(1)", "host_read()", 1)))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Check(prog); err == nil {
		t.Fatal("host check ignored an invalid shader")
	}
}
