package lower

import (
	"reflect"
	"strings"
	"testing"

	"tetra_language/compiler/internal/allocplan"
	"tetra_language/compiler/internal/backend/islandv2"
	"tetra_language/compiler/internal/ir"
)

var islandCapabilitySourcesForTest = []struct{ name, source string }{
	{"explicit", `
func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let owner: island = core.island_new(64)
        let bytes: []u8 = core.island_make_u8(owner, 3)
        let result: Int = bytes[0]
        drop(owner)
        return result
`},
	{"scoped", `
func main() -> Int
uses alloc, islands, mem:
    island(64) as owner:
        var words: []u16 = core.island_make_u16(owner, 3)
        words[2] = 23
        return words[2] - 23
    return 1
`},
	{"successor", `
func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let owner: island = core.island_new(64)
        let next: island = core.island_reset(owner)
        let words: []i32 = core.island_make_i32(next, 3)
        let result: Int = words[0]
        drop(next)
        return result
`},
	{"returned", islandDropSource},
	{"pass-through", `
func pass(owner: consume island) -> island:
    return owner

func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let owner: island = core.island_new(64)
        let next: island = pass(owner)
        drop(next)
        return 0
`},
	{"returned-successor", `
func advance(owner: consume island) -> island
uses islands, mem:
    unsafe:
        return core.island_reset(owner)

func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let owner: island = core.island_new(64)
        let next: island = advance(owner)
        let words: []i32 = core.island_make_i32(next, 3)
        let result: Int = words[0]
        drop(next)
        return result
`},
	{"consumed-cleanup", `
func dispose(owner: consume island) -> Int:
    return 0

func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let owner: island = core.island_new(64)
        return dispose(owner)
`},
}

func TestLowerIslandAdmissionRequiresCanonicalABI(t *testing.T) {
	for _, test := range []struct {
		name string
		edit func(*ir.IRFunc)
	}{
		{"legacy-lane", func(fn *ir.IRFunc) { fn.NativeIslandCapabilityV2 = false }},
		{"unbound-call-abi", func(fn *ir.IRFunc) { fn.RequiresCallABIDigest = false }},
		{"missing-call-abi", func(fn *ir.IRFunc) { fn.CallABIDigest = "" }},
		{"unbound-contract", func(fn *ir.IRFunc) { fn.RequiresContractDigest = false }},
		{"missing-contract", func(fn *ir.IRFunc) { fn.ContractDigest = "" }},
	} {
		t.Run(test.name, func(t *testing.T) {
			checked, _ := aggregateDataflowCheckedStateV1(t, islandDropSource, true)
			program, err := lowerTestProgramWithOptions(checked, memoryRuntimeV2LowerOptions())
			if err != nil {
				t.Fatal(err)
			}
			fn := findIRFuncByName(t, program.Funcs, "main")
			if err := islandv2.ValidateCodegenTarget("linux-x64", []ir.IRFunc{fn}); err != nil {
				t.Fatal(err)
			}
			test.edit(&fn)
			if err := islandv2.ValidateCodegenTarget("linux-x64", []ir.IRFunc{fn}); err == nil ||
				!strings.Contains(err.Error(), "ISLANDV2001") {
				t.Fatalf("unbound native Island admission = %v", err)
			}
		})
	}
}

func TestLowerIslandAdmissionRebuildsChangedLane(t *testing.T) {
	checked, state := aggregateDataflowCheckedStateV1(
		t, islandCapabilitySourcesForTest[1].source, true,
	)
	for _, enable := range []bool{false, true} {
		beforeOptions, afterOptions := memoryRuntimeV2LowerOptions(), Options{Target: "linux-x64"}
		if enable {
			beforeOptions, afterOptions = afterOptions, beforeOptions
		}
		previous, err := LowerPlannedProgram(checked, state.Plan, beforeOptions)
		if err != nil {
			t.Fatal(err)
		}
		changed := false
		for f := range previous.Program.Funcs {
			for i := range previous.Program.Funcs[f].Instrs {
				instr := &previous.Program.Funcs[f].Instrs[i]
				if instr.Kind == ir.IRConstI32 && instr.Imm == 64 {
					instr.Imm = 17
					changed = true
				}
			}
		}
		if !changed {
			t.Fatal("missing old-lane capacity to distinguish cached IR")
		}
		fresh, err := LowerPlannedProgram(checked, state.Plan, afterOptions)
		if err != nil {
			t.Fatal(err)
		}
		incremental, err := LowerPlannedProgramIncremental(
			checked, state.Plan, afterOptions, previous, map[string]bool{},
		)
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(incremental.Program, fresh.Program) {
			t.Fatalf("lane enable=%t reused old-lane IR instead of lowering the checked source", enable)
		}
	}
}

var islandCapabilityStructuredSourcesForTest = []struct{ name, source string }{
	{"budget-return-cleanup", `
func create() -> island
uses alloc, islands, mem, budget
budget(1024):
    unsafe:
        let unused: island = core.island_new(32)
        return core.island_new(64)

func main() -> Int
uses alloc, islands, mem, budget
budget(4096):
    let owner: island = create()
    drop(owner)
    return 0
`},
	{"budget-successor-cleanup", `
func advance(owner: consume island) -> island
uses alloc, islands, mem, budget
budget(1024):
    unsafe:
        let unused: island = core.island_new(32)
        return core.island_reset(owner)

func main() -> Int
uses alloc, islands, mem, budget
budget(4096):
    unsafe:
        let owner: island = core.island_new(64)
        let next: island = advance(owner)
        drop(next)
        return 0
`},
	{"loop-cleanup", `
func main() -> Int
uses alloc, islands, mem:
    var total: Int = 0
    for index in 0..<5:
        unsafe:
            let owner: island = core.island_new(64)
            if index == 1:
                continue
            if index == 3:
                break
            let words: []i32 = core.island_make_i32(owner, 1)
            total = total + words[0] + 1
    return total - 2
`},
	{"scoped-loop", `
func main() -> Int
uses alloc, islands, mem:
    var total: Int = 0
    for index in 0..<3:
        island(64) as owner:
            var flags: []bool = core.island_make_bool(owner, 1)
            flags[0] = true
            if flags[0]:
                total = total + 1
    return total - 3
`},
	{"loop-local", `
func main() -> Int
uses alloc, islands, mem:
    var total: Int = 0
    for index in 0..<3:
        unsafe:
            let owner: island = core.island_new(64)
            let next: island = core.island_reset(owner)
            var words: []u16 = core.island_make_u16(next, 3)
            words[1] = 7
            total = total + words[1]
            drop(next)
    return total - 21
`},
	{"branch-successor", `
func advance(owner: consume island, reset: bool) -> island
uses islands, mem:
    if reset:
        unsafe:
            return core.island_reset(owner)
    return owner

func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let owner: island = core.island_new(64)
        let next: island = advance(owner, true)
        let same: island = advance(next, false)
        drop(same)
        return 0
`},
	{"return-with-cleanup", `
func create() -> island
uses alloc, islands, mem:
    unsafe:
        let unused: island = core.island_new(32)
        return core.island_new(64)

func main() -> Int
uses alloc, islands, mem:
    let owner: island = create()
    drop(owner)
    return 0
`},
	{"budget-successor", `
func advance(owner: consume island) -> island
uses islands, mem, budget
budget(1024):
    unsafe:
        return core.island_reset(owner)

func main() -> Int
uses alloc, islands, mem, budget
budget(4096):
    unsafe:
        let owner: island = core.island_new(64)
        let next: island = advance(owner)
        drop(next)
        return 0
`},
	{"branch-cleanup", `
func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let owner: island = core.island_new(64)
        let bytes: []u8 = core.island_make_u8(owner, 1)
        if bytes[0] == 0:
            let other: island = core.island_new(32)
            drop(other)
            return 0
        return 1
`},
}

func TestLowerIslandCapabilityCarriesExactHiddenPair(t *testing.T) {
	for _, test := range islandCapabilitySourcesForTest {
		t.Run(test.name, func(t *testing.T) {
			checked, _ := aggregateDataflowCheckedStateV1(t, test.source, true)
			program, err := lowerTestProgramWithOptions(checked, memoryRuntimeV2LowerOptions())
			if err != nil {
				t.Fatal(err)
			}
			births := 0
			for _, fn := range program.Funcs {
				for _, instr := range fn.Instrs {
					if instr.Kind != ir.IRIslandNew {
						continue
					}
					births++
					if !fn.RequiresMemDomain || !instr.RequiresMemDomain ||
						instr.MemoryDomainLocal != fn.MemoryDomainLocal ||
						instr.AllocatorAuthorityLocal != fn.AllocatorAuthorityLocal ||
						instr.MemoryDomainLocal == instr.AllocatorAuthorityLocal {
						t.Fatal("Island birth did not retain its exact physical Memory pair")
					}
				}
			}
			if births != 1 {
				t.Fatalf("Island births = %d, want 1", births)
			}
		})
	}
}

func TestLowerIslandCapabilityRejectsAbsentHiddenPair(t *testing.T) {
	for _, pair := range [][2]int{{-1, -1}, {0, -1}, {-1, 1}, {0, 0}} {
		l := &lowerer{target: "linux-x64", memoryDomainLocal: pair[0],
			allocatorAuthorityLocal: pair[1]}
		_, err := l.islandCapabilityBirthV2(ir.IRReleasePlanRefV1{}, ir.IRInstr{}.Pos)
		if err == nil || !strings.Contains(err.Error(), "hidden Memory pair") {
			t.Fatalf("invalid Island caller pair %v was accepted: %v", pair, err)
		}
	}
}

func TestLowerIslandCapabilityRejectsResetTampering(t *testing.T) {
	for _, test := range []struct {
		name string
		edit func(*ir.IRFunc, int)
	}{
		{"missing-consume", func(fn *ir.IRFunc, i int) {
			fn.Instrs[i].ReleaseConsumePlan = ir.IRReleasePlanRefV1{}
		}},
		{"missing-produce", func(fn *ir.IRFunc, i int) {
			fn.Instrs[i].ReleaseProducePlan = ir.IRReleasePlanRefV1{}
		}},
		{"wrong-produce-action", func(fn *ir.IRFunc, i int) {
			fn.Instrs[i].ReleaseProducePlan = fn.Instrs[firstInstrKindIndex(*fn, ir.IRIslandNew)].ReleasePlan
		}},
		{"consume-sidecar", func(fn *ir.IRFunc, i int) {
			fn.Instrs[i].HasConsumeOwnerToken = true
		}},
		{"produce-sidecar", func(fn *ir.IRFunc, i int) {
			fn.Instrs[i].HasOwnerToken = true
		}},
		{"forged-capability", func(fn *ir.IRFunc, i int) {
			fn.Instrs[i-1].Kind = ir.IRConstI64
			fn.Instrs[i-1].Imm64 = 1 << 16
		}},
		{"wrong-input-local", func(fn *ir.IRFunc, i int) {
			fn.Instrs[i-1].Local = fn.MemoryDomainLocal
		}},
		{"wrong-successor-local", func(fn *ir.IRFunc, i int) {
			fn.Instrs[i+1].Local++
		}},
		{"wrong-source", func(fn *ir.IRFunc, i int) {
			fn.Instrs[i].Pos = fn.Instrs[0].Pos
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			checked, state := t06CheckedAndState(t,
				islandCapabilitySourcesForTest[2].source, allocplan.Options{})
			schedule := canonicalReleaseScheduleForTest(t, checked, state)
			result, err := lowerWithVerifiedPlan(checked, state.Plan,
				memoryRuntimeV2LowerOptions(), schedule)
			if err != nil {
				t.Fatal(err)
			}
			fn := findIRFuncByName(t, result.Program.Funcs, "main")
			index := firstInstrKindIndex(fn, ir.IRIslandReset)
			if index <= 0 || index+1 >= len(fn.Instrs) ||
				fn.Instrs[index-1].Kind != ir.IRLoadLocal ||
				fn.Instrs[index+1].Kind != ir.IRStoreLocal {
				t.Fatal("reset fixture lost its input or successor store")
			}
			test.edit(&fn, index)
			if err := schedule.function("main").validateIR(fn); err == nil {
				t.Fatal("modified reset acquired canonical owner-return authority")
			}
		})
	}
}

func TestLowerIslandCapabilityRejectsProducerCallTampering(t *testing.T) {
	for _, test := range []struct {
		name string
		edit func(*ir.IRInstr)
	}{
		{"callee", func(in *ir.IRInstr) { in.Name = "other" }},
		{"logical-contract", func(in *ir.IRInstr) { in.LogicalCallABIDigest = "other" }},
		{"missing-physical-contract", func(in *ir.IRInstr) { in.CallABIDigest = "" }},
		{"missing-memory", func(in *ir.IRInstr) { in.RequiresMemDomain = false }},
	} {
		t.Run(test.name, func(t *testing.T) {
			checked, state := t06CheckedAndState(t, islandDropSource, allocplan.Options{})
			schedule := canonicalReleaseScheduleForTest(t, checked, state)
			result, err := lowerWithVerifiedPlan(checked, state.Plan,
				memoryRuntimeV2LowerOptions(), schedule)
			if err != nil {
				t.Fatal(err)
			}
			fn := findIRFuncByName(t, result.Program.Funcs, "main")
			index := firstInstrKindIndex(fn, ir.IRCall)
			if index < 0 || fn.Instrs[index].Name != "make_island" {
				t.Fatal("producer fixture lost its call")
			}
			test.edit(&fn.Instrs[index])
			if err := schedule.function("main").validateIR(fn); err == nil {
				t.Fatal("modified producer acquired canonical release authority")
			}
		})
	}
}

func TestLowerIslandCapabilityRejectsReturnValueSubstitution(t *testing.T) {
	for _, test := range []struct {
		name, function string
		source         int
	}{
		{"fresh", "make_island", 3},
		{"pass-through", "pass", 4},
		{"successor", "advance", 5},
	} {
		t.Run(test.name, func(t *testing.T) {
			checked, state := t06CheckedAndState(t,
				islandCapabilitySourcesForTest[test.source].source, allocplan.Options{})
			schedule := canonicalReleaseScheduleForTest(t, checked, state)
			result, err := lowerWithVerifiedPlan(checked, state.Plan,
				memoryRuntimeV2LowerOptions(), schedule)
			if err != nil {
				t.Fatal(err)
			}
			fn := findIRFuncByName(t, result.Program.Funcs, test.function)
			index := firstInstrKindIndex(fn, ir.IRReturn)
			if index <= 0 || fn.Instrs[index].ReleaseTransferPlan.PlanID == "" {
				t.Fatal("return fixture lost its transfer")
			}
			// Keep every authenticated release reference, but put a forged
			// capability above the value that the transfer actually names.
			instrs := append([]ir.IRInstr(nil), fn.Instrs[:index]...)
			instrs = append(instrs, ir.IRInstr{Kind: ir.IRConstI64, Imm64: 1 << 16})
			fn.Instrs = append(instrs, fn.Instrs[index:]...)
			if err := schedule.function(test.function).validateIR(fn); err == nil {
				t.Fatal("return annotation authorized a substituted capability")
			}
		})
	}
}
