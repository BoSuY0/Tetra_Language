package rangeproof

import (
	"fmt"
	"testing"

	"tetra_language/compiler/frontend/syntax"
	"tetra_language/compiler/ir/scalar"
)

func TestCheckedIntegerIntervalBoundsMasksWithoutAssumingNoWrap(t *testing.T) {
	for _, tc := range []struct {
		expression string
		low, high  int64
		known      bool
	}{
		{"(input >> 8 & 7u32) as i32 - 3", -3, 4, true},
		{"(input as i8) as i32", -128, 127, true},
		{"(raw & 255) * 2 - 64", -64, 446, true},
		{"(raw & 65535)", 0, 65535, true},
		{"-128", -128, -128, true},
		{"((input & 4294967295u32) + 1u32) as i32", 0, 0, false},
		{"2147483647 + 1", 0, 0, false},
		{"0 - 2147483647 - 2", 0, 0, false},
		{"raw", 0, 0, false},
	} {
		t.Run(tc.expression, func(t *testing.T) {
			program := checkedRangeSource(t, fmt.Sprintf(`module image

func evaluate(input: u32, raw: Int) -> Int:
    return %s

pub func main() -> Int:
    return evaluate(0u32, 0)
`, tc.expression))
			for _, fn := range program.Funcs {
				if fn.Name != "image.evaluate" {
					continue
				}
				value := fn.Decl.Body[0].(*frontend.ReturnStmt).Value
				got, ok := CheckedIntegerInterval(value, program.Types)
				want := IntegerInterval{Kind: scalar.I32, Min: tc.low, Max: tc.high}
				if ok != tc.known || ok && got != want {
					t.Fatalf("interval = %+v, %v; want %+v, %v", got, ok, want, tc.known)
				}
				return
			}
			t.Fatal("missing checked evaluate function")
		})
	}
}
