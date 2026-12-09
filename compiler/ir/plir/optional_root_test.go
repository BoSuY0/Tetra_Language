package plir

import (
	"testing"
	"tetra_language/compiler/frontend/syntax"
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

// A slice root born from none or a builtin slice make, under its core name or
// an alias, in a declaration, an arm or a loop, enters the slot lane; any
// other builtin birth keeps the root on its sum generations.
func TestOptionalRootSliceBuiltinBirthsV18(t *testing.T) {
	for _, test := range []struct {
		name, body string
		want       bool
	}{
		{"make_then_branch", `    var x: []u8? = core.make_u8(4)
    let n: Int = 3
    if n > 2:
        x = make_u8(8)
    return 0
`, true},
		{"none_then_loop", `    var x: []i32? = none
    var k: Int = 0
    while k < 2:
        x = make_i32(4)
        k = k + 1
    return 0
`, true},
		{"u16_else_bool", `    var x: []u16? = make_u16(2)
    let n: Int = 3
    if n > 2:
        x = none
    else:
        x = core.make_u16(1)
    return 0
`, true},
		{"other_builtin", `    var x: []u8? = none
    let n: Int = 3
    if n > 2:
        x = core.collection_new<u8>(4)
    return 0
`, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			file, err := frontend.ParseFile(
				[]byte("func main() -> Int uses alloc, mem:\n"+test.body), "builtin-birth.tetra")
			if err != nil {
				t.Fatal(err)
			}
			b := &builder{}
			if got := b.optionalRootSliceCallBirthsV17(file.Funcs[0].Body, "x"); got != test.want {
				t.Fatalf("slice call births = %v, want %v", got, test.want)
			}
		})
	}
}
