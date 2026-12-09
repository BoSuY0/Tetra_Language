package lower

import (
	"strings"
	"testing"
	"tetra_language/compiler/frontend/module"
	"tetra_language/compiler/frontend/syntax"
	"tetra_language/compiler/ir/memorypipeline"
	"tetra_language/compiler/ir/model"
	"tetra_language/compiler/sema/semantics"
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

const throwingOwnedErrorFrameSourceV13 = `enum Fault:
    case text(String)
enum Frame:
    case empty
    case pair(String, String)
func make(fail: Bool) -> String throws Fault uses alloc, mem:
    if fail:
        throw Fault.text("abc".copy())
    return "xyz".copy()
func step0(fail: Bool) -> Int throws Fault uses alloc, mem:
    let frame: Frame = Frame.pair("q".copy(), try make(fail))
    return 0
`

func checkThrowingOwnedErrorSourceV13(t *testing.T, source string) *semantics.CheckedProgram {
	t.Helper()
	file, err := frontend.ParseFile([]byte(source), "throwing-owned-error-v13.tetra")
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
	return checked
}

func throwingOwnedErrorSummariesV13(
	checked *semantics.CheckedProgram,
) map[string]ownedThrowSummary {
	options := Options{
		Target: "linux-x64", AllowIsolatedLegacyIslandLowering: true,
		PhysicalOwnerTokenABI: true, CanonicalReleaseLowering: true,
		OwnedAllocDropLowering: true,
	}
	returns := collectOwnedReturnSummaries(checked, options)
	return collectOwnedThrowSummaries(checked, options, returns)
}

func TestThrowingOwnedErrorRelaySummariesV13(t *testing.T) {
	checked := checkThrowingOwnedErrorSourceV13(t, throwingOwnedErrorFrameSourceV13+
		`func step1(fail: Bool) -> Int throws Fault uses alloc, mem:
    let n: Int = try step0(fail)
    return n
func step(fail: Bool) -> Int throws Fault uses alloc, mem:
    let n: Int = try step1(fail)
    return n
func main() -> Int uses alloc, mem:
    return catch step(true):
    case Fault.text(text):
        text.len - 3
`)
	summaries := throwingOwnedErrorSummariesV13(checked)
	for _, name := range []string{"make", "step0", "step1", "step"} {
		summary, found := summaries[name]
		if !found {
			t.Fatalf("owned throw summary for %s is absent: %#v", name, summaries)
		}
		if summary.errorSlot < 0 || summary.layoutID == "" {
			t.Fatalf("summary for %s is incomplete: %#v", name, summary)
		}
	}
}

func TestThrowingOwnedErrorRelayRefusesOwnerLocalV13(t *testing.T) {
	checked := checkThrowingOwnedErrorSourceV13(t, throwingOwnedErrorFrameSourceV13+
		`func step(fail: Bool) -> Int throws Fault uses alloc, mem:
    let keep: String = "k".copy()
    let n: Int = try step0(fail)
    return n + keep.len
func main() -> Int:
    return 0
`)
	summaries := throwingOwnedErrorSummariesV13(checked)
	if _, found := summaries["step0"]; !found {
		t.Fatalf("frame summary is absent: %#v", summaries)
	}
	if _, found := summaries["step"]; found {
		t.Fatalf("relay with an owner local gained a summary: %#v", summaries["step"])
	}
}

const throwingOwnedErrorMultiSourceV14 = `enum Fault:
    case code(Int)
    case bytes([]u8)
    case halt
enum Frame:
    case empty
    case pair([]u8, []u8)
func fill() -> []u8 uses alloc, mem:
    return core.make_u8(64)
func make(mode: Int) -> []u8 throws Fault uses alloc, mem:
    if mode == 1:
        throw Fault.bytes(fill())
    return fill()
func step(mode: Int) -> Int throws Fault uses alloc, mem:
    let frame: Frame = Frame.pair(fill(), try make(mode))
    return 0
func main() -> Int uses alloc, mem:
    return catch step(1):
    case Fault.bytes(bytes):
        bytes.len - 64
    case Fault.code(code):
        code - 5
    case Fault.halt:
        9
`

type throwingOwnedErrorLoweredV14 struct {
	checked   *semantics.CheckedProgram
	summaries map[string]ownedThrowSummary
	program   *ir.IRProgram
}

func lowerThrowingOwnedErrorV14(t *testing.T, source string) (throwingOwnedErrorLoweredV14, error) {
	t.Helper()
	file, err := frontend.ParseFile([]byte(source), "throwing-owned-error-v14.tetra")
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
	returns := collectOwnedReturnSummaries(checked, summaryOptions)
	summaries := collectOwnedThrowSummaries(checked, summaryOptions, returns)
	state, err := memorypipeline.Build(checked, memorypipeline.Options{Target: "linux-x64"})
	if err != nil {
		t.Fatal(err)
	}
	result, err := LowerPlannedProgram(checked, state.Plan, options)
	if err != nil {
		return throwingOwnedErrorLoweredV14{}, err
	}
	if err := VerifyProgram(result.Program); err != nil {
		t.Fatal(err)
	}
	return throwingOwnedErrorLoweredV14{
		checked: checked, summaries: summaries, program: result.Program,
	}, nil
}

func TestThrowingOwnedErrorMultiVariantCatchLowerV14(t *testing.T) {
	lowered, err := lowerThrowingOwnedErrorV14(t, throwingOwnedErrorMultiSourceV14)
	if err != nil {
		t.Fatal(err)
	}
	makeFn := findIRFuncByName(t, lowered.program.Funcs, "make")
	if countInstrKind(makeFn, ir.IRDropOwned) != 0 ||
		countInstrKind(makeFn, ir.IRReleaseAllocation) != 0 {
		t.Fatalf("producer released a transferred result or error: %#v", makeFn.Instrs)
	}
	mainFn := findIRFuncByName(t, lowered.program.Funcs, "main")
	drops := []int{}
	for index, instr := range mainFn.Instrs {
		if instr.Kind == ir.IRDropOwned {
			drops = append(drops, index)
		}
	}
	// Three arms without a default arm give four cleanup sites.
	if len(drops) != 4 || countInstrKind(mainFn, ir.IRReleaseAllocation) != 4 {
		t.Fatalf("catch cleanup sites = %d, want 4", len(drops))
	}
	for _, index := range drops {
		if index < 5 || mainFn.Instrs[index-4].Kind != ir.IRConstI32 ||
			mainFn.Instrs[index-3].Kind != ir.IRCmpEqI32 ||
			mainFn.Instrs[index-2].Kind != ir.IRJmpIfZero {
			t.Fatalf("cleanup at %d is not guarded by the owned tag", index)
		}
	}
	var mainSource semantics.CheckedFunc
	for _, fn := range lowered.checked.Funcs {
		if fn.Name == "main" {
			mainSource = fn
		}
	}
	if err := validateThrowingOwnedErrorCatchIRV12(
		mainSource, lowered.checked, lowered.summaries, mainFn,
	); err != nil {
		t.Fatalf("proof rejected the lowered catch: %v", err)
	}
	for name, tamper := range map[string]func(*ir.IRFunc){
		"guard_ordinal": func(fn *ir.IRFunc) {
			fn.Instrs[drops[1]-4].Imm++
		},
		"guard_removed": func(fn *ir.IRFunc) {
			for offset := 5; offset >= 2; offset-- {
				fn.Instrs[drops[2]-offset] = ir.IRInstr{Kind: ir.IRConstI32}
			}
		},
		"token_substituted": func(fn *ir.IRFunc) {
			fn.Instrs[drops[3]].OwnerTokenLocal++
		},
	} {
		tampered := mainFn
		tampered.Instrs = append([]ir.IRInstr(nil), mainFn.Instrs...)
		tamper(&tampered)
		if err := validateThrowingOwnedErrorCatchIRV12(
			mainSource, lowered.checked, lowered.summaries, tampered,
		); err == nil {
			t.Fatalf("proof accepted the %s tamper", name)
		}
	}
}

func TestThrowingOwnedErrorMultiVariantRefusalsV14(t *testing.T) {
	for name, source := range map[string]string{
		"guarded_arm": strings.Replace(throwingOwnedErrorMultiSourceV14,
			"    case Fault.code(code):\n", "    case Fault.code(code) if code > 0:\n", 1) +
			"    case _:\n        0\n",
		"default_not_last": strings.Replace(throwingOwnedErrorMultiSourceV14,
			"    case Fault.halt:\n        9\n", "", 1),
	} {
		t.Run(name, func(t *testing.T) {
			if name == "default_not_last" {
				source = strings.Replace(source, "    case Fault.bytes(bytes):\n",
					"    case _:\n        0\n    case Fault.bytes(bytes):\n", 1)
			}
			file, err := frontend.ParseFile([]byte(source), "refusal.tetra")
			if err != nil {
				t.Skipf("frontend rejects the shape first: %v", err)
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
				return
			}
			for _, fn := range checked.Funcs {
				if fn.Name != "main" {
					continue
				}
				for _, catch := range throwingOwnedErrorCatchExprsV14(fn.Decl.Body) {
					_, ordinal, _, _ := semantics.ThrowingOwnedErrorLayoutV12(
						catch.ErrorType, checked.Types,
					)
					if _, ok := throwingOwnedErrorCatchArmsV14(
						catch, ordinal, checked.Types,
					); ok {
						t.Fatal("catch arms were admitted")
					}
				}
			}
		})
	}
}

func throwingOwnedErrorCatchExprsV14(body []frontend.Stmt) []*frontend.CatchExpr {
	out := []*frontend.CatchExpr{}
	for _, stmt := range body {
		if ret, ok := stmt.(*frontend.ReturnStmt); ok {
			if catch, ok := ret.Value.(*frontend.CatchExpr); ok {
				out = append(out, catch)
			}
		}
	}
	return out
}
