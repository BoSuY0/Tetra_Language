package semantics

import (
	"fmt"
	"strings"
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/module"
)

func TestUncheckedStringByteViewKeepsBorrow(t *testing.T) {
	for _, row := range []struct{ name, result, body, want string }{
		{"requires unsafe", "Int", `
    let view = core.string_view_u8_unchecked(bytes)
    return view.len`, "only allowed in unsafe blocks"},
		{"owned return", "String", `
    unsafe:
        return core.string_view_u8_unchecked(bytes)`, "escape.return_borrow"},
		{"copied return", "String", `
    unsafe:
        let view = core.string_view_u8_unchecked(bytes)
        return core.string_copy(view)`, ""},
	} {
		t.Run(row.name, func(t *testing.T) {
			code := fmt.Sprintf(`module example

func view() -> %s uses alloc, mem:
    let bytes = core.make_u8(4)%s

func main() -> Int:
    return 0
`, row.result, row.body)
			file, err := frontend.ParseFile([]byte(code), "example.tetra")
			if err != nil {
				t.Fatal(err)
			}
			world := &module.World{
				EntryModule: "example", Files: []*frontend.FileAST{file},
				ByModule: map[string]*frontend.FileAST{"example": file},
			}
			_, err = CheckWorldOpt(world, CheckOptions{
				RequireMain: true, CanonicalAggregateReleaseV1: true, ExplicitMemoryRuntimeV2: true,
			})
			if row.want == "" && err != nil || row.want != "" &&
				(err == nil || !strings.Contains(err.Error(), row.want)) {
				t.Fatalf("got %v, require diagnostic %q", err, row.want)
			}
		})
	}
}
