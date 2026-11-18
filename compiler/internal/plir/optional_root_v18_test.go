package plir

import (
	"testing"

	"tetra_language/compiler/internal/frontend"
)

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
