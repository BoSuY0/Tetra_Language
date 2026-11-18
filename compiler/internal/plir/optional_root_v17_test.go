package plir

import (
	"testing"

	"tetra_language/compiler/internal/frontend"
)

// A slice root moved as a whole value keeps its sum generations; reads
// through if let and field-free returns of other names stay in the lane.
func TestOptionalRootWholeMoveV17(t *testing.T) {
	for _, test := range []struct {
		name, body string
		want       bool
	}{
		{"if_let_read", `    var x: []u8? = none
    if let t = x:
        return 1
    return 0
`, false},
		{"let_move", `    var x: []u8? = none
    let moved: []u8? = x
    return 0
`, true},
		{"branch_drop", `    var x: []u8? = none
    let n: Int = 3
    if n > 2:
        drop(x)
    return 0
`, true},
		{"payload_alias", `    var x: []u8? = none
    if let view = x:
        var saved: []u8 = view
        return saved.len
    return 0
`, true},
		{"loop_call_arg", `    var x: []u8? = none
    var k: Int = 0
    while k < 2:
        sink(x)
        k = k + 1
    return 0
`, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			file, err := frontend.ParseFile(
				[]byte("func main() -> Int uses alloc, mem:\n"+test.body), "whole-move.tetra")
			if err != nil {
				t.Fatal(err)
			}
			var body []frontend.Stmt
			for _, fn := range file.Funcs {
				if fn.Name == "main" {
					body = fn.Body
				}
			}
			if got := optionalRootWholeMoveV17(body, "x"); got != test.want {
				t.Fatalf("whole move = %v, want %v", got, test.want)
			}
		})
	}
}

// The reset filter reads a borrow argument as a read; without the filter the
// same direct argument is a whole move.
func TestOptionalRootMovesV17BorrowFilter(t *testing.T) {
	file, err := frontend.ParseFile([]byte(`func main() -> Int uses alloc, mem:
    var x: []u8? = none
    if let view = x:
        return peek(view)
    return 0
`), "borrow-filter.tetra")
	if err != nil {
		t.Fatal(err)
	}
	body := file.Funcs[0].Body
	borrowed := func(call *frontend.CallExpr, index int) bool {
		return call.Name == "peek" && index == 0
	}
	if optionalRootMovesV17(body, "x", borrowed) {
		t.Fatal("borrow argument read as a move")
	}
	if !optionalRootMovesV17(body, "x", nil) {
		t.Fatal("unfiltered direct argument not read as a move")
	}
}
