package rangeproof

import (
	"fmt"
	"testing"

	"tetra_language/compiler/frontend/syntax"
)

func TestStableIndexBoundsAllWritesAndRejectsEscapes(t *testing.T) {
	for _, tc := range []struct {
		name, prologue, index string
		known                 bool
		high                  int64
	}{
		{"direct mask", "", "raw & 7", true, 7},
		{"mask plus offset", "", "(raw & 7) + 2", true, 9},
		{"mask too wide", "", "raw & 15", false, 0},
		{"possible negative", "", "(raw & 7) - 1", false, 0},
		{"bounded updates", "slot = (slot + 1) & 7\n    slot = raw & 3", "slot", true, 7},
		{"wide assignment", "if raw != 0:\n        slot = 11", "slot", false, 0},
		{"inout write", "reset(slot)", "slot", false, 0},
		{"base escape", "observe(data)", "slot", false, 0},
		{"base rebind", "data = core.make_i32(1)", "slot", false, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := checkedRangeSource(t, fmt.Sprintf(`module proof

func reset(index: inout Int) -> void:
    index = 99

func observe(data: []i32) -> void:
    return

func evaluate(raw: Int) -> Int uses alloc, mem:
    var data: []i32 = core.make_i32(11)
    var slot: Int = raw & 5
    %s
    return data[%s]

pub func main() -> Int uses alloc, mem:
    return evaluate(-1)
`, tc.prologue, tc.index))
			for _, fn := range p.Funcs {
				if fn.Name != "proof.evaluate" {
					continue
				}
				body := fn.Decl.Body
				index := body[len(body)-1].(*frontend.ReturnStmt).Value.(*frontend.IndexExpr)
				got, ok := CollectStableIndexProofs(fn, p.Types).ForIndex(index)
				if ok != tc.known || ok && (got.Length != 11 || got.Index.Max != tc.high) {
					t.Fatalf("proof = %+v, %v; want upper %d, %v", got, ok, tc.high, tc.known)
				}
				return
			}
			t.Fatal("missing checked evaluate function")
		})
	}
}
