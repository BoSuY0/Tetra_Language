package lower

import (
	"fmt"
	"strings"
	"testing"

	"tetra_language/compiler/ir/model"
)

func TestCopyBulkV1LowerPreservesProofLoopForSubstrings(t *testing.T) {
	for _, length := range []int{0, 1, 15, 16, 17, 4096, 65537} {
		t.Run(fmt.Sprint(length), func(t *testing.T) {
			source := fmt.Sprintf(`
func main() -> Int uses alloc, mem:
    let text: String = %q
    let owned: String = text.window(3, %d).copy()
    return owned.len
`, strings.Repeat("x", length+5), length)
			checked := checkCallableProgram(t, source)
			prog, err := lowerTestProgramWithOptions(checked, Options{Target: "linux-x64"})
			if err != nil {
				t.Fatal(err)
			}
			fn := findIRFunc(t, prog, "main")
			matched := 0
			for i := range fn.Instrs {
				if _, ok := ir.MatchCopyBulkV1(fn, i); ok {
					matched++
				}
			}
			if matched != 1 {
				t.Fatalf("matched %d primitive copy loops, want 1", matched)
			}
			if err := VerifyFunc(fn); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestCopyIntoScratchFollowsDisjointOperandLifetimes(t *testing.T) {
	slots := func(count int) int {
		t.Helper()
		body := strings.Repeat("    n = n + src.copy_into(dst)\n", count)
		source := `
func copy_count(src: []u8, dst: inout []u8) -> Int uses mem:
    var n: Int = 0
` + body + `    return n
func main() -> Int:
    return 0
`
		prog, err := lowerTestProgramWithOptions(checkCallableProgram(t, source),
			Options{Target: "linux-x64"})
		if err != nil {
			t.Fatal(err)
		}
		fn := findIRFunc(t, prog, "copy_count")
		if err := VerifyFunc(fn); err != nil {
			t.Fatal(err)
		}
		matched := 0
		for i := range fn.Instrs {
			if _, ok := ir.MatchCopyBulkV1(fn, i); ok {
				matched++
			}
		}
		if matched != count || countInstrKind(fn, ir.IRSlicePrefix) != count {
			t.Fatalf("expected %d guarded primitive copies, matched %d", count, matched)
		}
		return fn.LocalSlots
	}
	// Only the per-loop proof index and value need distinct identities.
	first, many := slots(1), slots(12)
	if many > first+11*2 {
		t.Fatalf("copy_into frame grew from %d to %d slots for 11 more copies", first, many)
	}
}

func TestCopyBulkV1LowerPrimitivePairs(t *testing.T) {
	for _, tc := range []struct {
		elem  string
		shift int32
	}{
		{"u8", 0}, {"u16", 1}, {"i32", 2}, {"bool", 2},
	} {
		t.Run(tc.elem, func(t *testing.T) {
			source := fmt.Sprintf(`
func copy_count(src: []%s, dst: inout []%s) -> Int uses mem:
    return src.copy_into(dst)
func main() -> Int:
    return 0
`, tc.elem, tc.elem)
			prog, err := lowerTestProgramWithOptions(checkCallableProgram(t, source),
				Options{Target: "linux-x64"})
			if err != nil {
				t.Fatal(err)
			}
			fn := findIRFunc(t, prog, "copy_count")
			matched := false
			for i := range fn.Instrs {
				if op, ok := ir.MatchCopyBulkV1(fn, i); ok {
					matched = true
					if op.ElementShift != tc.shift {
						t.Fatalf("shift %d, want %d", op.ElementShift, tc.shift)
					}
				}
			}
			if !matched {
				t.Fatal("no primitive proof loop")
			}
		})
	}
}
