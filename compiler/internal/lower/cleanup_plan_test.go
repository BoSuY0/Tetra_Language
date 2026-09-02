package lower

import (
	"reflect"
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/semantics"
)

func TestDeterministicCleanupPlanLowerOwnedAllocReverseDeclaration(t *testing.T) {
	prog := lowerDeterministicCleanupProgram(t, `
func main() -> Int
uses alloc, mem:
    unsafe:
        let left: ptr = core.__alloc_bytes_internal(16)
        let right: ptr = core.__alloc_bytes_internal(32)
        return 0
`, Options{OwnedAllocDropLowering: true})
	fn := findIRFunc(t, prog, "main")
	got := dropLayoutOrder(fn)
	want := []string{
		"layout:core.__alloc_bytes_internal:right",
		"layout:core.__alloc_bytes_internal:left",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf(
			"owned cleanup order = %#v, want %#v\ninstrs=%#v",
			got,
			want,
			fn.Instrs,
		)
	}
}

func TestDeterministicCleanupPlanLowerDeferBeforeOwnedAllocation(t *testing.T) {
	prog := lowerDeterministicCleanupProgram(t, `
func main() -> Int
uses alloc, mem, io:
    unsafe:
        let p: ptr = core.__alloc_bytes_internal(16)
        defer:
            print("cleanup")
        return 0
`, Options{OwnedAllocDropLowering: true})
	fn := findIRFunc(t, prog, "main")
	writeIndex := firstInstrKindIndex(fn, ir.IRWrite)
	dropIndex := firstInstrKindIndex(fn, ir.IRDropOwned)
	if writeIndex < 0 || dropIndex < 0 || writeIndex > dropIndex {
		t.Fatalf(
			"defer cleanup must lower before owned allocation cleanup: write=%d drop=%d instrs=%#v",
			writeIndex,
			dropIndex,
			fn.Instrs,
		)
	}
}

func TestDeterministicCleanupPlanLowerDeferBeforeScopedIsland(t *testing.T) {
	prog := lowerDeterministicCleanupProgram(t, `
func main() -> Int
uses alloc, islands, io, mem:
    island(64) as isl:
        let msg: []u8 = core.island_make_u8(isl, 2)
        defer:
            print(msg)
    return 0
`, Options{})
	fn := findIRFunc(t, prog, "main")
	writeIndex := firstInstrKindIndex(fn, ir.IRWrite)
	freeIndex := firstInstrKindIndex(fn, ir.IRIslandFree)
	if writeIndex < 0 || freeIndex < 0 || writeIndex > freeIndex {
		t.Fatalf(
			"defer cleanup must lower before Island cleanup: write=%d free=%d instrs=%#v",
			writeIndex,
			freeIndex,
			fn.Instrs,
		)
	}
}

func TestDeterministicCleanupPlanLowerTransferredOwnershipNotCleaned(t *testing.T) {
	prog := lowerDeterministicCleanupProgram(t, `
func sink(raw: consume ptr) -> Int:
    return 0

func main() -> Int
uses alloc, mem:
    unsafe:
        let p: ptr = core.__alloc_bytes_internal(16)
        return sink(p)
`, Options{OwnedAllocDropLowering: true})
	fn := findIRFunc(t, prog, "main")
	if got := dropLayoutOrder(fn); len(got) != 0 {
		t.Fatalf(
			"transferred pointer must not be cleaned by caller: %#v\ninstrs=%#v",
			got,
			fn.Instrs,
		)
	}
}

func TestDeterministicCleanupPlanLowerOptimizedUnoptimizedOrderParity(t *testing.T) {
	src := `
func main() -> Int
uses alloc, mem:
    unsafe:
        let left: ptr = core.__alloc_bytes_internal(16)
        let right: ptr = core.__alloc_bytes_internal(32)
        return 0
`
	unoptimized := lowerDeterministicCleanupProgram(
		t,
		src,
		Options{OwnedAllocDropLowering: true},
	)
	optimized := lowerDeterministicCleanupProgram(t, src, Options{
		OwnedAllocDropLowering:     true,
		StackAllocationLowering:    true,
		FunctionTempRegionLowering: true,
	})
	left := dropLayoutOrder(findIRFunc(t, unoptimized, "main"))
	right := dropLayoutOrder(findIRFunc(t, optimized, "main"))
	if !reflect.DeepEqual(left, right) {
		t.Fatalf("cleanup order changed across lowering options: %v vs %v", left, right)
	}
}

func lowerDeterministicCleanupProgram(
	t *testing.T,
	src string,
	opt Options,
) *ir.IRProgram {
	t.Helper()
	prog, err := frontend.Parse([]byte(src))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	checked, err := semantics.Check(prog)
	if err != nil {
		t.Fatalf("Check: %v", err)
	}
	out, err := lowerTestProgramWithOptions(checked, opt)
	if err != nil {
		t.Fatalf("LowerWithOptions: %v", err)
	}
	return out
}

func dropLayoutOrder(fn ir.IRFunc) []string {
	out := []string(nil)
	for _, instr := range fn.Instrs {
		if instr.Kind == ir.IRDropOwned {
			out = append(out, instr.LayoutID)
		}
	}
	return out
}

func firstInstrKindIndex(fn ir.IRFunc, kind ir.IRInstrKind) int {
	for i, instr := range fn.Instrs {
		if instr.Kind == kind {
			return i
		}
	}
	return -1
}
