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

func TestDeterministicCleanupPlanLowersDeferredOwnedDropsOnExitV1(t *testing.T) {
	for _, test := range []struct {
		name, source, function string
		exit                   ir.IRInstrKind
		wantDrops              int
	}{
		{
			name: "return_lifo",
			source: `
func main() -> Int
uses alloc, mem:
    let first: []u8 = core.make_u8(4)
    defer:
        drop(first)
    let before: Int = first.len
    let second: []u8 = core.make_u8(8)
    defer:
        drop(second)
    return before - 4
`,
			function:  "main",
			exit:      ir.IRReturn,
			wantDrops: 2,
		},
		{
			name: "throw",
			source: `
enum Failure:
    case failed
func work() -> Int throws Failure
uses alloc, mem:
    let bytes: []u8 = core.make_u8(4)
    defer:
        drop(bytes)
    throw Failure.failed
func main() -> Int:
    return 0
`,
			function:  "work",
			exit:      ir.IRReturn,
			wantDrops: 1,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			checked, state := aggregateDataflowCheckedStateV1(t, test.source, true)
			result, err := LowerPlannedProgram(checked, state.Plan, Options{
				Target: "linux-x64", CanonicalReleaseLowering: true,
				PhysicalOwnerTokenABI: true,
			})
			if err != nil {
				t.Fatalf("LowerPlannedProgram: %v", err)
			}
			fn := findIRFuncByName(t, result.Program.Funcs, test.function)
			if got := len(dropLayoutOrder(fn)); got != test.wantDrops {
				t.Fatalf("deferred drop count = %d, want %d", got, test.wantDrops)
			}
			exitIndex := firstInstrKindIndex(fn, test.exit)
			if exitIndex < 0 {
				t.Fatalf("missing exit %v: %#v", test.exit, fn.Instrs)
			}
			seenPlans := map[string]bool{}
			for index, instr := range fn.Instrs {
				if instr.Kind != ir.IRDropOwned {
					continue
				}
				if index > exitIndex || instr.ReleasePlan.PlanID == "" ||
					seenPlans[instr.ReleasePlan.PlanID] {
					t.Fatalf("invalid deferred release at %d: %#v", index, instr)
				}
				seenPlans[instr.ReleasePlan.PlanID] = true
			}
			if err := VerifyProgram(result.Program); err != nil {
				t.Fatalf("VerifyProgram: %v", err)
			}
		})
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
