package lower

import (
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/memorypipeline"
	"tetra_language/compiler/internal/module"
	"tetra_language/compiler/internal/semantics"
)

func TestThrowingOwnedErrorPropagationAndCatchLowerV12(t *testing.T) {
	file, err := frontend.ParseFile([]byte(`enum Fault:
    case bytes([]u8)
enum Frame:
    case empty
    case pair([]u8, []u8)
func fill() -> []u8 uses alloc, mem:
    return core.make_u8(64)
func make(fail: Bool) -> []u8 throws Fault uses alloc, mem:
    if fail:
        throw Fault.bytes(fill())
    return fill()
func step(fail: Bool) -> Int throws Fault uses alloc, mem:
    let frame: Frame = Frame.pair(fill(), try make(fail))
    return 0
func main() -> Int uses alloc, mem:
    return catch step(true):
    case Fault.bytes(bytes):
        bytes.len - 64
`), "throwing-owned-error-v12.tetra")
	if err != nil {
		t.Fatal(err)
	}
	checked, err := semantics.CheckWorldOpt(&module.World{
		EntryModule: file.Module,
		Files:       []*frontend.FileAST{file},
		ByModule:    map[string]*frontend.FileAST{file.Module: file},
	}, semantics.CheckOptions{
		RequireMain: true, CanonicalAggregateReleaseV1: true,
		ExplicitMemoryRuntimeV2: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	options := Options{
		Target: "linux-x64", AllowIsolatedLegacyIslandLowering: true,
		PhysicalOwnerTokenABI: true, CanonicalReleaseLowering: true,
	}
	summaryOptions := options
	summaryOptions.OwnedAllocDropLowering = true
	returnSummaries := collectOwnedReturnSummaries(checked, summaryOptions)
	throwSummaries := collectOwnedThrowSummaries(checked, summaryOptions, returnSummaries)
	proofs := map[string]bool{}
	for _, fn := range checked.Funcs {
		if fn.Name == "make" {
			proofs[fn.Name] = semantics.CheckedThrowingOwnedErrorProducerV12(
				fn, checked.FuncSigs, checked.Types,
			)
		}
	}
	for _, name := range []string{"make", "step"} {
		if _, found := throwSummaries[name]; !found {
			t.Fatalf(
				("owned throw summary for %s is absent; proofs=%#v sig=%#v " +
					"returns=%#v throws=%#v"),
				name, proofs, checked.FuncSigs[name], returnSummaries, throwSummaries,
			)
		}
	}
	state, err := memorypipeline.Build(checked, memorypipeline.Options{Target: "linux-x64"})
	if err != nil {
		t.Fatal(err)
	}
	result, err := LowerPlannedProgram(checked, state.Plan, options)
	if err != nil {
		t.Fatal(err)
	}
	if err := VerifyProgram(result.Program); err != nil {
		t.Fatal(err)
	}
	makeFn := findIRFuncByName(t, result.Program.Funcs, "make")
	if countInstrKind(makeFn, ir.IRDropOwned) != 0 ||
		countInstrKind(makeFn, ir.IRReleaseAllocation) != 0 {
		t.Fatalf("producer released a transferred result or error: %#v", makeFn.Instrs)
	}
	stepFn := findIRFuncByName(t, result.Program.Funcs, "step")
	if countInstrKind(stepFn, ir.IRDropOwned) == 0 ||
		countInstrKind(stepFn, ir.IRReleaseAllocation) == 0 {
		t.Fatalf("propagation frame has no staged-owner cleanup: %#v", stepFn.Instrs)
	}
	mainFn := findIRFuncByName(t, result.Program.Funcs, "main")
	assertThrowingOwnedErrorCatchCleanupV12(t, mainFn)
	var mainSource semantics.CheckedFunc
	for _, fn := range checked.Funcs {
		if fn.Name == "main" {
			mainSource = fn
		}
	}
	tampered := mainFn
	tampered.Instrs = append([]ir.IRInstr(nil), mainFn.Instrs...)
	for index := range tampered.Instrs {
		if tampered.Instrs[index].Kind == ir.IRDropOwned {
			tampered.Instrs[index].OwnerTokenLocal++
			break
		}
	}
	if err := validateThrowingOwnedErrorCatchIRV12(
		mainSource, checked, throwSummaries, tampered,
	); err == nil {
		t.Fatal("throwing owned error proof accepted a substituted owner token")
	}
}

func assertThrowingOwnedErrorCatchCleanupV12(t *testing.T, fn ir.IRFunc) {
	t.Helper()
	drops := []int{}
	successLabel := -1
	for index, instr := range fn.Instrs {
		if instr.Kind == ir.IRDropOwned {
			drops = append(drops, index)
		}
		if successLabel < 0 && instr.Kind == ir.IRJmpIfZero {
			successLabel = instr.Label
		}
	}
	if len(drops) != 2 || countInstrKind(fn, ir.IRReleaseAllocation) != 2 {
		t.Fatalf("catch cleanup sites = drops:%d releases:%d, want two disjoint sites",
			len(drops), countInstrKind(fn, ir.IRReleaseAllocation))
	}
	labelIndex := map[int]int{}
	for index, instr := range fn.Instrs {
		if instr.Kind == ir.IRLabel {
			labelIndex[instr.Label] = index
		}
	}
	successIndex, hasSuccess := labelIndex[successLabel]
	endLabel := -1
	wantPlan := ir.IRReleasePlanRefV1{}
	wantToken := -1
	for _, index := range drops {
		if index+2 >= len(fn.Instrs) ||
			fn.Instrs[index+1].Kind != ir.IRReleaseAllocation ||
			fn.Instrs[index+2].Kind != ir.IRJmp || index >= successIndex {
			t.Fatalf("catch cleanup site at %d is not an error-edge drop/release/jump", index)
		}
		drop := fn.Instrs[index]
		release := fn.Instrs[index+1]
		if drop.LayoutID != "layout:owned-allocation:v2" ||
			drop.OwnershipDomain != ir.IROwnershipDomainHeap ||
			drop.ReleaseKind != ir.IRReleaseKindWorkerSpanHeapV2 ||
			drop.ReleasePlan.PlanID == "" || drop.ReleasePlan.PlanDigest == "" ||
			drop.ReleasePlan.Role != "drop" ||
			drop.ReleasePlan.DescriptorAction != "release_allocation" ||
			!drop.ReleasePlan.EarlyReleaseSafe || !drop.HasOwnerToken ||
			drop.OwnerTokenLocal < 0 || !drop.RequiresMemDomain ||
			drop.MemoryDomainLocal != fn.MemoryDomainLocal ||
			drop.AllocatorAuthorityLocal != fn.AllocatorAuthorityLocal ||
			release.ReleasePlan != drop.ReleasePlan ||
			release.OwnerTokenLocal != drop.OwnerTokenLocal ||
			release.HasOwnerToken != drop.HasOwnerToken ||
			release.LayoutID != drop.LayoutID ||
			release.OwnershipDomain != drop.OwnershipDomain ||
			release.ReleaseKind != drop.ReleaseKind ||
			release.RequiresMemDomain != drop.RequiresMemDomain ||
			release.MemoryDomainLocal != drop.MemoryDomainLocal ||
			release.AllocatorAuthorityLocal != drop.AllocatorAuthorityLocal {
			t.Fatalf("catch cleanup metadata is not Memory v2 at %d", index)
		}
		if wantPlan.PlanID == "" {
			wantPlan = drop.ReleasePlan
			wantToken = drop.OwnerTokenLocal
		} else if drop.ReleasePlan != wantPlan || drop.OwnerTokenLocal != wantToken {
			t.Fatalf("catch cleanup capability differs at %d", index)
		}
		if endLabel < 0 {
			endLabel = fn.Instrs[index+2].Label
		} else if fn.Instrs[index+2].Label != endLabel {
			t.Fatal("catch cleanup edges do not join at one label")
		}
	}
	if !hasSuccess || labelIndex[endLabel] <= successIndex {
		t.Fatal("catch success edge does not bypass both error cleanup sites")
	}
	caseBypassesUnmatched := false
	for index, instr := range fn.Instrs[:drops[0]] {
		target := labelIndex[instr.Label]
		if instr.Kind == ir.IRJmp && index < drops[0] &&
			target > drops[0] && target < drops[1] {
			caseBypassesUnmatched = true
		}
	}
	if !caseBypassesUnmatched {
		t.Fatal("matched catch arm does not bypass the invalid-tag cleanup edge")
	}
}
