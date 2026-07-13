package lower

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/semantics"
)

func TestLowerRejectsConditionalInoutSliceOwnerWithoutTokenABI(t *testing.T) {
	prog, err := frontend.Parse([]byte(`
func select(
    flag: Bool,
    left: inout []u8,
    right: inout []u8,
    out: inout []u8
) -> Int:
    if flag:
        out = left
    else:
        out = right
    return 0

func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let first: island = core.island_new(16)
        var left: []u8 = core.island_make_u8(first, 1)
        let second: island = core.island_new(16)
        var right: []u8 = core.island_make_u8(second, 1)
        var out: []u8 = make_u8(0)
        select(true, left, right, out)
        drop(first)
        drop(second)
    return 0
`))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	checked, err := semantics.Check(prog)
	if err != nil {
		t.Fatalf("Check: %v", err)
	}
	_, err = lowerTestProgram(checked)
	if err == nil || !strings.Contains(
		err.Error(),
		"conditional inout slice owner requires runtime owner-token ABI",
	) {
		t.Fatalf("Lower error = %v, want conditional owner-token ABI diagnostic", err)
	}
}
