package semantics

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/module"
)

func TestGenericScalarSliceChecksElementAndView(t *testing.T) {
	for _, row := range []struct{ name, code, want string }{
		{"managed storage", `func main() -> Int uses alloc, mem:
    let values = core.slice_new<String>(2)
    return values.len
`, "supports only i32, u8, u16, and bool"},
		{"managed packing", `func main() -> Int:
    return core.slice_pack<String>("invalid")
`, "supports only i32, u8, u16, and bool"},
		{"view escape", `func escaped() -> borrow []i32 uses alloc, mem:
    let values = core.slice_new<Int>(2)
    return core.slice_prefix<Int>(values, 1)
func main() -> Int:
    return 0
`, "borrow result requires caller storage"},
	} {
		t.Run(row.name, func(t *testing.T) {
			file, err := frontend.ParseFile([]byte("module example\n\n"+row.code), "example.tetra")
			if err != nil {
				t.Fatal(err)
			}
			world := &module.World{
				EntryModule: "example", Files: []*frontend.FileAST{file},
				ByModule: map[string]*frontend.FileAST{"example": file},
			}
			opt := CheckOptions{CanonicalAggregateReleaseV1: true, ExplicitMemoryRuntimeV2: true}
			if _, err := CheckWorldOpt(world, opt); err == nil || !strings.Contains(err.Error(), row.want) {
				t.Fatalf("got %v, require diagnostic %q", err, row.want)
			}
		})
	}
}
