package refinement

import (
	"math"
	"testing"
	frontend "tetra_language/compiler/frontend/syntax"
	"tetra_language/compiler/ir/scalar"
)

func TestExactBounds(t *testing.T) {
	for _, tc := range []struct {
		kind     scalar.Kind
		end      uint64
		negative bool
		op       string
	}{
		{scalar.U64, math.MaxUint64, false, ">"},
		{scalar.I64, 1 << 63, true, "<"},
		{scalar.U8, 255, false, ">"},
		{scalar.I16, 32768, true, "<"},
	} {
		b := frontend.IntegerBound{Op: tc.op, Magnitude: tc.end, Negative: tc.negative}
		if _, err := Domain(tc.kind, []frontend.IntegerBound{b}); err == nil {
			t.Errorf("accepted %s beyond its endpoint", tc.kind)
		}
		b.Op += "="
		r, err := Domain(tc.kind, []frontend.IntegerBound{b})
		if err != nil || !r.Contains(Literal(tc.end, tc.negative)) {
			t.Errorf("%s endpoint: %v", tc.kind, err)
		}
		op := frontend.TokenPlus
		if tc.negative {
			op = frontend.TokenMinus
		}
		if Arithmetic(tc.kind, op, r, Literal(1, false)).Known() {
			t.Error("overflow must not produce a proof")
		}
	}
}
