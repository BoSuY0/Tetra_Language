package lower

import (
	"reflect"
	"sort"
	"strings"
	"testing"

	"tetra_language/compiler/internal/allocplan"
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/memorypipeline"
	"tetra_language/compiler/internal/module"
	"tetra_language/compiler/internal/plir"
	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/semantics"
)

func TestReleaseLifecycleDataflowMultisiteV1(t *testing.T) {
	for _, test := range []struct {
		name, body string
		count      int
	}{
		{"consumed_inout_join", `struct Box:
    bytes: []u8
func install(box: inout Box, replacement: consume []u8, flag: Bool) -> Int:
    if flag:
        box.bytes = replacement
    return 0
func main() -> Int
uses alloc, mem:
    var box: Box = Box(bytes: core.make_u8(4))
    let replacement: []u8 = core.make_u8(8)
    return install(box, replacement, true)
`, 2},
		{"fresh_inout_join", `struct Box:
    bytes: []u8
func replace(box: inout Box, flag: Bool) -> Int
uses alloc, mem:
    if flag:
        box.bytes = core.make_u8(8)
    return 0
func main() -> Int
uses alloc, mem:
    var box: Box = Box(bytes: core.make_u8(4))
    var flag: Bool = true
    var i: Int = 0
    while i < 4:
        let status: Int = replace(box, flag)
        i = i + 1
    if flag:
        return box.bytes.len - 8
    return box.bytes.len - 4
`, 2},
		{"nested_producer_inout_alias", `struct Frame:
    pixels: []u8
struct Context:
    frame: Frame
func begin() -> Frame
uses alloc, mem:
    return Frame(pixels: core.make_u8(16))
func draw(ctx: inout Context) -> Int:
    ctx.frame.pixels[0] = 7
    return 0
func present(frame: consume Frame) -> Int:
    return frame.pixels[0] - 7
func main() -> Int
uses alloc, mem:
    var frame: Frame = begin()
    var ctx: Context = Context(frame: frame)
    let status: Int = draw(ctx)
    return present(ctx.frame) + status
`, 0},
		{"consume_alias", `struct Box:
    words: []i32
    count: Int
func pack(words: []i32, count: Int) -> Box:
    return Box(words: words, count: count)
func widen(box: consume Box) -> Int:
    return box.count
func main() -> Int
uses alloc, mem:
    var words: []i32 = core.make_i32(4)
    let box: Box = pack(words, 1)
    return widen(box) - 1
`, 0},
		{"composite_non_entry", `struct Pair:
    a: []u8
    b: []i32
func make() -> Pair
uses alloc, mem:
    return Pair(a: core.make_u8(4), b: core.make_i32(4))
func main() -> Int
uses alloc, mem:
    var pair: Pair = make()
    drop(pair)
    return 0
`, 2},
		{"composite_move", `struct Box:
    bytes: []u8
func main() -> Int
uses alloc, mem:
    var a: Box = Box(bytes: core.make_u8(4))
    var b: Box = a
    if b.bytes.len == 4:
        drop(b)
    else:
        drop(b)
    return 0
`, 2},
		{"diamond", `
    var a: []u8 = core.make_u8(4)
    if flag:
        drop(a)
    else:
        drop(a)
    return 0
`, 2},
		{"return_cleanup", `
    var a: []u8 = core.make_u8(4)
    while flag:
        return 0
    drop(a)
    return 0
`, 2},
		{"break_cleanup", `
    while flag:
        var a: []u8 = core.make_u8(4)
        if flag:
            break
        drop(a)
    return 0
`, 2},
		{"continue_cleanup", `
    while flag:
        var a: []u8 = core.make_u8(4)
        if flag:
            flag = false
            continue
        drop(a)
    return 0
`, 2},
	} {
		t.Run(test.name, func(t *testing.T) {
			source := "func main() -> Int\nuses alloc, mem:\n" +
				"    var flag: Bool = true\n" + test.body
			if strings.HasPrefix(test.body, "struct ") {
				source = test.body
			}
			// The default lane checks and lowers without the canonical
			// release flag; the canonical lowering below always pairs with
			// the canonical checker, as a --memory-runtime-v2 build does.
			if !strings.HasSuffix(test.name, "inout_join") {
				checked, state := aggregateDataflowCheckedStateV1(t, source, false)
				_, defaultErr := LowerPlannedProgram(
					checked, state.Plan, Options{Target: "linux-x64"},
				)
				const defaultDiagnostic = "requires canonical release lowering; " +
					"rebuild with --memory-runtime-v2"
				if test.count != 0 && (defaultErr == nil ||
					!strings.Contains(defaultErr.Error(), defaultDiagnostic)) {
					t.Fatalf("default lane = %v, want %q", defaultErr, defaultDiagnostic)
				}
			}
			checked, state := aggregateDataflowCheckedStateV1(t, source, true)
			result, err := LowerPlannedProgram(checked, state.Plan, Options{
				Target: "linux-x64", CanonicalReleaseLowering: true,
				PhysicalOwnerTokenABI: true,
			})
			if err != nil {
				t.Fatal(err)
			}
			for _, function := range result.Program.Funcs {
				for _, instr := range function.Instrs {
					if instr.Kind == ir.IRDropOwned && instr.ReleasePlan.PlanID == "" {
						t.Fatalf("%s: unplanned drop: %#v", function.Name, instr)
					}
				}
			}
			name := "main"
			if test.name == "consumed_inout_join" {
				name = "install"
			}
			fn := findIRFuncByName(t, result.Program.Funcs, name)
			sites := map[ir.IRReleasePlanRefV1]bool{}
			count := 0
			for _, instruction := range fn.Instrs {
				if instruction.Kind != ir.IRDropOwned {
					continue
				}
				count++
				if instruction.ReleasePlan == (ir.IRReleasePlanRefV1{}) ||
					sites[instruction.ReleasePlan] {
					t.Fatalf("missing or duplicate release plan: %#v", instruction)
				}
				sites[instruction.ReleasePlan] = true
			}
			if count != test.count {
				t.Fatalf("release sites = %d, want %d", count, test.count)
			}
			cached, err := LowerPlannedProgramIncremental(
				checked, state.Plan, Options{
					Target: "linux-x64", CanonicalReleaseLowering: true,
					PhysicalOwnerTokenABI: true,
				}, result, map[string]bool{},
			)
			if err != nil {
				t.Fatalf("incremental release proof: %v", err)
			}
			if !reflect.DeepEqual(result.Program.Funcs, cached.Program.Funcs) {
				t.Fatal("fresh and incremental release lowering differ")
			}
		})
	}
}

func aggregateDataflowCheckedStateV1(
	t *testing.T, source string, canonical bool,
) (*semantics.CheckedProgram, *memorypipeline.State) {
	t.Helper()
	if !canonical {
		return t06CheckedAndState(t, source, allocplan.Options{})
	}
	file, err := frontend.ParseFile([]byte(source), "aggregate.tetra")
	if err != nil {
		t.Fatal(err)
	}
	world := &module.World{EntryModule: file.Module, Files: []*frontend.FileAST{file},
		ByModule: map[string]*frontend.FileAST{file.Module: file}}
	checked, err := semantics.CheckWorldOpt(world, semantics.CheckOptions{
		RequireMain: true, CanonicalAggregateReleaseV1: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	state, err := memorypipeline.Build(checked, memorypipeline.Options{})
	if err != nil {
		t.Fatal(err)
	}
	return checked, state
}

func TestCanonicalReleaseScheduleEmitsGuardedCompositeEntryCleanup(t *testing.T) {
	derived := pairReleaseDescriptors(t)
	binding := pairReleaseBinding(derived.Root.DescriptorID)
	binding.FunctionID = "dispose"
	binding.ValueID = "param:value"
	binding.BirthID = "entry:param:value"
	types := pairReleaseTypes()
	checked := semantics.CheckedFunc{
		Name:       "dispose",
		ParamSlots: 4,
		LocalSlots: 4,
		Decl: &frontend.FuncDecl{
			Name: "dispose",
			Params: []frontend.ParamDecl{{
				Name:      "value",
				Ownership: "consume",
			}},
		},
		Locals: map[string]semantics.LocalInfo{
			"value": {Base: 0, SlotCount: 4, TypeName: "Pair"},
		},
	}
	root := releasecontract.ReleaseDescriptorV1{}
	for _, descriptor := range derived.Pool.Descriptors {
		if descriptor.ID == derived.Root.DescriptorID {
			root = descriptor
			break
		}
	}
	release := allocplan.ReleasePlanV1{
		ID:               "release:dispose:return",
		ActionID:         "cleanup:0",
		ActionSource:     "return",
		Role:             plir.ReleaseUseDrop,
		BindingID:        binding.ID,
		DescriptorID:     binding.DescriptorID,
		DescriptorAction: root.Action,
		EarlyReleaseSafe: true,
		Tokens: []allocplan.ReleaseTokenPlanV1{
			{LeafPath: "second", TokenValueID: "token.second"},
			{LeafPath: "first", TokenValueID: "token.first"},
		},
		DropFlags: binding.DropFlags,
	}
	releaseFn, err := buildCanonicalReleaseFunction(
		checked,
		plir.Function{
			Name:            "dispose",
			ReleaseBindings: []releasecontract.ReleaseBindingV1{binding},
		},
		allocplan.FunctionPlan{
			Name:            "dispose",
			ReleaseBindings: []releasecontract.ReleaseBindingV1{binding},
			Releases:        []allocplan.ReleasePlanV1{release},
		},
		&allocplan.Plan{ReleaseDescriptorPool: derived.Pool},
		types,
	)
	if err != nil {
		t.Fatalf("buildCanonicalReleaseFunction: %v", err)
	}
	sig := semantics.FuncSig{
		ParamTypes:              []string{"Pair"},
		ParamOwnership:          []string{"consume"},
		ParamReleaseDescriptors: []*releasecontract.ReleaseDescriptorRefV1{derived.Root},
		ParamSlots:              4,
		ReturnType:              "Int",
		ReturnSlots:             1,
	}
	abi, err := deriveLinuxX64OwnerTokenLoweringABI(
		"dispose",
		sig,
		types,
		derived.Pool.Descriptors,
		"linux-x64",
		true,
	)
	if err != nil {
		t.Fatalf("deriveLinuxX64OwnerTokenLoweringABI: %v", err)
	}
	l := &lowerer{
		canonicalRelease:       releaseFn,
		localSlots:             abi.contract.PhysicalParamSlots,
		islandSliceOwnerTokens: map[string]int{},
		budgetFailLabel:        -1,
		privacyFailLabel:       -1,
		privacyStatusLocal:     -1,
	}
	if err := l.installLinuxX64ParamOwnerTokens(checked, abi, releaseFn); err != nil {
		t.Fatalf("installLinuxX64ParamOwnerTokens: %v", err)
	}
	if err := releaseFn.installTokenLocals(l); err != nil {
		t.Fatalf("installTokenLocals: %v", err)
	}
	owned := releaseFn.appendOwnedParams(nil)
	if len(owned) != 2 || owned[0].ReleaseBinding.LeafPath != "second" ||
		owned[1].ReleaseBinding.LeafPath != "first" {
		t.Fatalf("composite owned params = %#v", owned)
	}
	if err := l.emitCanonicalReleaseCleanup("return", frontend.Position{}); err != nil {
		t.Fatalf("emitCanonicalReleaseCleanup: %v", err)
	}
	if err := releaseFn.validateIR(ir.IRFunc{
		Name:        "dispose",
		LocalSlots:  l.localSlots,
		OwnedParams: owned,
		Instrs:      l.instrs,
	}); err != nil {
		t.Fatalf("validateIR: %v", err)
	}
}

func TestCanonicalReleaseLoweringEmitsAuthenticatedConsumedIslandDrop(
	t *testing.T,
) {
	checked, state := t06CheckedAndState(t, `
func dispose(value: consume island) -> Int:
    drop(value)
    return 0

func main() -> Int:
    return 0
`, allocplan.Options{})
	result, err := LowerPlannedProgram(
		checked,
		state.Plan,
		Options{CanonicalReleaseLowering: true},
	)
	if err != nil {
		t.Fatalf("LowerPlannedProgram: %v", err)
	}
	fn := findIRFuncByName(t, result.Program.Funcs, "dispose")
	release := canonicalReleasePlanForRole(
		t,
		state.Plan,
		"dispose",
		plir.ReleaseUseDrop,
	)
	dropIndex := firstInstrKindIndex(fn, ir.IRDropOwned)
	if dropIndex < 0 || dropIndex+1 >= len(fn.Instrs) ||
		fn.Instrs[dropIndex+1].Kind != ir.IRIslandFree {
		t.Fatalf("dispose instructions lack drop/island_free pair: %#v", fn.Instrs)
	}
	want := irReleasePlanRef(release)
	if fn.Instrs[dropIndex].ReleasePlan != want ||
		fn.Instrs[dropIndex+1].ReleasePlan != want {
		t.Fatalf(
			"release refs = %#v/%#v, want %#v",
			fn.Instrs[dropIndex].ReleasePlan,
			fn.Instrs[dropIndex+1].ReleasePlan,
			want,
		)
	}
}

func TestCanonicalReleaseLoweringEmitsAuthenticatedOwnedSliceDrop(
	t *testing.T,
) {
	checked, state := t06CheckedAndState(t, `
func main() -> Int
uses alloc, mem:
    let bytes: []u8 = core.make_u8(16)
    drop(bytes)
    return 0
`, allocplan.Options{})
	result, err := LowerPlannedProgram(
		checked,
		state.Plan,
		Options{
			Target:                   "linux-x64",
			CanonicalReleaseLowering: true,
		},
	)
	if err != nil {
		t.Fatalf("LowerPlannedProgram: %v", err)
	}
	fn := findIRFuncByName(t, result.Program.Funcs, "main")
	produce := canonicalReleasePlanForRole(
		t,
		state.Plan,
		"main",
		plir.ReleaseUseProduce,
	)
	drop := canonicalReleasePlanForRole(
		t,
		state.Plan,
		"main",
		plir.ReleaseUseDrop,
	)
	birthIndex := firstInstrKindIndex(fn, ir.IRMakeSliceU8)
	dropIndex := firstInstrKindIndex(fn, ir.IRDropOwned)
	if birthIndex < 0 ||
		fn.Instrs[birthIndex].ReleasePlan != irReleasePlanRef(produce) ||
		!fn.Instrs[birthIndex].HasOwnerToken ||
		fn.Instrs[birthIndex].ReleaseKind != ir.IRReleaseKindWorkerSpanHeapV2 {
		t.Fatalf("owned slice birth instructions = %#v", fn.Instrs)
	}
	if dropIndex < 0 || dropIndex+1 >= len(fn.Instrs) ||
		fn.Instrs[dropIndex].ReleasePlan != irReleasePlanRef(drop) ||
		!fn.Instrs[dropIndex].HasOwnerToken ||
		fn.Instrs[dropIndex].OwnerTokenLocal !=
			fn.Instrs[birthIndex].OwnerTokenLocal ||
		fn.Instrs[dropIndex+1].Kind != ir.IRReleaseAllocation ||
		fn.Instrs[dropIndex+1].ReleasePlan != irReleasePlanRef(drop) ||
		!fn.Instrs[dropIndex+1].HasOwnerToken ||
		fn.Instrs[dropIndex+1].OwnerTokenLocal !=
			fn.Instrs[birthIndex].OwnerTokenLocal {
		t.Fatalf("owned slice drop instructions = %#v", fn.Instrs)
	}
}

func TestCanonicalReleaseLoweringEmitsOwnedSliceAutomaticCleanup(
	t *testing.T,
) {
	checked, state := t06CheckedAndState(t, `
func main() -> Int
uses alloc, mem:
    let bytes: []u8 = core.make_u8(16)
    return 0
`, allocplan.Options{})
	result, err := LowerPlannedProgram(
		checked,
		state.Plan,
		Options{Target: "linux-x64", CanonicalReleaseLowering: true},
	)
	if err != nil {
		t.Fatalf("LowerPlannedProgram: %v", err)
	}
	fn := findIRFuncByName(t, result.Program.Funcs, "main")
	birthIndex := firstInstrKindIndex(fn, ir.IRMakeSliceU8)
	dropIndex := firstInstrKindIndex(fn, ir.IRDropOwned)
	if birthIndex < 0 || dropIndex < 0 || dropIndex+1 >= len(fn.Instrs) ||
		fn.Instrs[dropIndex+1].Kind != ir.IRReleaseAllocation ||
		fn.Instrs[dropIndex].OwnerTokenLocal !=
			fn.Instrs[birthIndex].OwnerTokenLocal ||
		fn.Instrs[dropIndex+1].OwnerTokenLocal !=
			fn.Instrs[birthIndex].OwnerTokenLocal {
		t.Fatalf("owned slice automatic cleanup instructions = %#v", fn.Instrs)
	}
	drop := canonicalReleasePlanForRole(
		t,
		state.Plan,
		"main",
		plir.ReleaseUseDrop,
	)
	if !strings.HasPrefix(drop.ActionID, "cleanup:") {
		t.Fatalf("automatic owned slice action = %q, want cleanup", drop.ActionID)
	}
}

func TestCanonicalReleaseLoweringEmitsOwnedSliceOverwriteCleanup(
	t *testing.T,
) {
	checked, state := t06CheckedAndState(t, `
func main() -> Int
uses alloc, mem:
    var bytes: []u8 = core.make_u8(4097)
    bytes = core.make_u8(17)
    drop(bytes)
    return 0
`, allocplan.Options{})
	result, err := LowerPlannedProgram(
		checked,
		state.Plan,
		Options{Target: "linux-x64", CanonicalReleaseLowering: true},
	)
	if err != nil {
		t.Fatalf("LowerPlannedProgram: %v", err)
	}
	fn := findIRFuncByName(t, result.Program.Funcs, "main")
	births := 0
	drops := 0
	for _, instr := range fn.Instrs {
		switch instr.Kind {
		case ir.IRMakeSliceU8:
			births++
		case ir.IRDropOwned:
			drops++
		}
	}
	if births != 2 || drops != 2 {
		t.Fatalf("overwrite births/drops = %d/%d: %#v", births, drops, fn.Instrs)
	}
}

func TestCanonicalReleaseIRRejectsReorderedAssignmentTokenRelay(t *testing.T) {
	checked, state := t06CheckedAndState(t, `
func main() -> Int
uses alloc, mem:
    var bytes: []u8 = core.make_u8(4097)
    bytes = core.make_u8(17)
    drop(bytes)
    return 0
`, allocplan.Options{})
	schedule := canonicalReleaseScheduleForTest(t, checked, state)
	result, err := lowerWithVerifiedPlan(
		checked,
		state.Plan,
		Options{Target: "linux-x64", CanonicalReleaseLowering: true},
		schedule,
	)
	if err != nil {
		t.Fatalf("lowerWithVerifiedPlan: %v", err)
	}
	fn := findIRFuncByName(t, result.Program.Funcs, "main")
	transferIndex := -1
	for index, instr := range fn.Instrs {
		if instr.ReleaseTransferPlan.Role == string(plir.ReleaseUseTransfer) &&
			instr.Kind == ir.IRLoadLocal {
			transferIndex = index
			break
		}
	}
	if transferIndex < 0 || transferIndex+1 >= len(fn.Instrs) {
		t.Fatalf("missing assignment token relay: %#v", fn.Instrs)
	}
	fn.Instrs[transferIndex], fn.Instrs[transferIndex+1] =
		fn.Instrs[transferIndex+1], fn.Instrs[transferIndex]
	err = schedule.function("main").validateIR(fn)
	if err == nil || !strings.Contains(err.Error(), "assignment") {
		t.Fatalf("validateIR error = %v, want reordered assignment rejection", err)
	}
}

func TestCanonicalReleaseLoweringMovesOwnedSliceAcrossLocalOverwrite(
	t *testing.T,
) {
	checked, state := t06CheckedAndState(t, `
func main() -> Int
uses alloc, mem:
    var target: []u8 = core.make_u8(4097)
    let source: []u8 = core.make_u8(17)
    target = source
    drop(target)
    return 0
`, allocplan.Options{})
	result, err := LowerPlannedProgram(
		checked,
		state.Plan,
		Options{Target: "linux-x64", CanonicalReleaseLowering: true},
	)
	if err != nil {
		t.Fatalf("LowerPlannedProgram: %v", err)
	}
	fn := findIRFuncByName(t, result.Program.Funcs, "main")
	transferFound := false
	for _, instr := range fn.Instrs {
		if instr.Kind == ir.IRLoadLocal &&
			instr.ReleaseTransferPlan.Role == string(plir.ReleaseUseTransfer) {
			transferFound = true
			break
		}
	}
	if !transferFound {
		t.Fatalf("local overwrite lacks token transfer: %#v", fn.Instrs)
	}
}

func TestCanonicalReleaseIRRejectsOwnedSliceTokenLocalMismatch(t *testing.T) {
	checked, state := t06CheckedAndState(t, `
func main() -> Int
uses alloc, mem:
    let bytes: []u8 = core.make_u8(16)
    drop(bytes)
    return 0
`, allocplan.Options{})
	schedule := canonicalReleaseScheduleForTest(t, checked, state)
	result, err := lowerWithVerifiedPlan(
		checked,
		state.Plan,
		Options{Target: "linux-x64", CanonicalReleaseLowering: true},
		schedule,
	)
	if err != nil {
		t.Fatalf("lowerWithVerifiedPlan: %v", err)
	}
	fn := findIRFuncByName(t, result.Program.Funcs, "main")
	dropIndex := firstInstrKindIndex(fn, ir.IRDropOwned)
	if dropIndex < 0 {
		t.Fatalf("missing owned slice drop: %#v", fn.Instrs)
	}
	fn.Instrs[dropIndex].OwnerTokenLocal++
	err = schedule.function("main").validateIR(fn)
	if err == nil || !strings.Contains(err.Error(), "drop local mismatch") {
		t.Fatalf("validateIR error = %v, want token-local mismatch", err)
	}
}

func TestCanonicalReleaseLoweringAuthenticatesOwnedSliceCallRelay(t *testing.T) {
	checked, state := t06CheckedAndState(t, `
func pass(value: consume []u8) -> []u8:
    return value

func main() -> Int
uses alloc, mem:
    let original: []u8 = core.make_u8(1)
    let returned: []u8 = pass(original)
    drop(returned)
    return 0
`, allocplan.Options{})
	result, err := LowerPlannedProgram(
		checked,
		state.Plan,
		Options{
			Target:                   "linux-x64",
			CanonicalReleaseLowering: true,
			PhysicalOwnerTokenABI:    true,
		},
	)
	if err != nil {
		t.Fatalf("LowerPlannedProgram: %v", err)
	}
	pass := findIRFuncByName(t, result.Program.Funcs, "pass")
	if len(pass.OwnedParams) != 1 || !pass.OwnedParams[0].HasOwnerToken ||
		pass.OwnedParams[0].Local != 2 || pass.OwnedParams[0].OwnerTokenLocal != 4 {
		t.Fatalf("pass owned parameter = %#v", pass.OwnedParams)
	}
	if !pass.RequiresMemDomain || pass.MemoryDomainLocal != 0 ||
		pass.AllocatorAuthorityLocal != 1 || pass.ParamSlots != 5 {
		t.Fatal("consuming relay lacks the hidden Memory pair")
	}
	if len(pass.Instrs) == 0 ||
		pass.Instrs[len(pass.Instrs)-1].ReleaseTransferPlan.Role !=
			string(plir.ReleaseUseTransfer) ||
		!pass.Instrs[len(pass.Instrs)-1].HasOwnerToken {
		t.Fatalf("pass transfer IR = %#v", pass.Instrs)
	}
	mainFn := findIRFuncByName(t, result.Program.Funcs, "main")
	callIndex := -1
	for index, instr := range mainFn.Instrs {
		if instr.Kind == ir.IRCall && instr.Name == "pass" {
			callIndex = index
			break
		}
	}
	if callIndex < 0 {
		t.Fatalf("main has no pass call: %#v", mainFn.Instrs)
	}
	call := mainFn.Instrs[callIndex]
	if call.ReleaseConsumePlan.Role != string(plir.ReleaseUseConsume) ||
		call.ReleaseProducePlan.Role != string(plir.ReleaseUseProduce) ||
		!call.HasOwnerToken || !call.HasConsumeOwnerToken || !call.RequiresMemDomain ||
		call.ArgSlots != pass.ParamSlots || call.CallABIDigest != pass.CallABIDigest {
		t.Fatalf("pass call release refs = %#v", call)
	}
	dropIndex := firstInstrKindIndex(mainFn, ir.IRDropOwned)
	if dropIndex < 0 || mainFn.Instrs[dropIndex].OwnerTokenLocal !=
		call.OwnerTokenLocal {
		t.Fatalf("call/drop token continuity = %#v", mainFn.Instrs)
	}
}

func TestCanonicalReleaseIRRejectsCallConsumeTokenLocalMismatch(t *testing.T) {
	checked, state := t06CheckedAndState(t, `
func pass(value: consume []u8) -> []u8:
    return value

func main() -> Int
uses alloc, mem:
    let original: []u8 = core.make_u8(1)
    let returned: []u8 = pass(original)
    drop(returned)
    return 0
`, allocplan.Options{})
	schedule := canonicalReleaseScheduleForTest(t, checked, state)
	result, err := lowerWithVerifiedPlan(
		checked,
		state.Plan,
		Options{
			Target:                   "linux-x64",
			CanonicalReleaseLowering: true,
			PhysicalOwnerTokenABI:    true,
		},
		schedule,
	)
	if err != nil {
		t.Fatalf("lowerWithVerifiedPlan: %v", err)
	}
	fn := findIRFuncByName(t, result.Program.Funcs, "main")
	callIndex := -1
	for index, instr := range fn.Instrs {
		if instr.Kind == ir.IRCall && instr.Name == "pass" {
			callIndex = index
			break
		}
	}
	if callIndex < 0 {
		t.Fatalf("missing pass call: %#v", fn.Instrs)
	}
	fn.Instrs[callIndex].ConsumeOwnerTokenLocal++
	err = schedule.function("main").validateIR(fn)
	if err == nil || !strings.Contains(err.Error(), "consume token mismatch") {
		t.Fatalf("validateIR error = %v, want consume token mismatch", err)
	}
}

func TestCanonicalReleaseLoweringEmitsAuthenticatedAutomaticCleanup(
	t *testing.T,
) {
	checked, state := t06CheckedAndState(t, `
func abandon(value: consume island) -> Int:
    return 0

func main() -> Int:
    return 0
`, allocplan.Options{})
	result, err := LowerPlannedProgram(
		checked,
		state.Plan,
		Options{CanonicalReleaseLowering: true},
	)
	if err != nil {
		t.Fatalf("LowerPlannedProgram: %v", err)
	}
	fn := findIRFuncByName(t, result.Program.Funcs, "abandon")
	release := canonicalReleasePlanForRole(
		t,
		state.Plan,
		"abandon",
		plir.ReleaseUseDrop,
	)
	if !strings.HasPrefix(release.ActionID, "cleanup:") {
		t.Fatalf("automatic action ID = %q, want cleanup", release.ActionID)
	}
	dropIndex := firstInstrKindIndex(fn, ir.IRDropOwned)
	if dropIndex < 0 || dropIndex+1 >= len(fn.Instrs) ||
		fn.Instrs[dropIndex+1].Kind != ir.IRIslandFree ||
		fn.Instrs[dropIndex].ReleasePlan.PlanID != release.ID {
		t.Fatalf("automatic cleanup instructions = %#v", fn.Instrs)
	}
}

func TestCanonicalReleaseLoweringAnnotatesDirectIslandBirthAndDrop(
	t *testing.T,
) {
	checked, state := t06CheckedAndState(t, `
func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let owner: island = core.island_new(16)
        drop(owner)
        return 0
`, allocplan.Options{})
	result, err := LowerPlannedProgram(
		checked,
		state.Plan,
		Options{CanonicalReleaseLowering: true},
	)
	if err != nil {
		t.Fatalf("LowerPlannedProgram: %v", err)
	}
	fn := findIRFuncByName(t, result.Program.Funcs, "main")
	produce := canonicalReleasePlanForRole(
		t,
		state.Plan,
		"main",
		plir.ReleaseUseProduce,
	)
	drop := canonicalReleasePlanForRole(
		t,
		state.Plan,
		"main",
		plir.ReleaseUseDrop,
	)
	birthIndex := firstInstrKindIndex(fn, ir.IRIslandNew)
	dropIndex := firstInstrKindIndex(fn, ir.IRDropOwned)
	if birthIndex < 0 || fn.Instrs[birthIndex].ReleasePlan != irReleasePlanRef(produce) {
		t.Fatalf("island birth instructions = %#v", fn.Instrs)
	}
	if dropIndex < 0 || dropIndex+1 >= len(fn.Instrs) ||
		fn.Instrs[dropIndex].ReleasePlan != irReleasePlanRef(drop) ||
		fn.Instrs[dropIndex+1].ReleasePlan != irReleasePlanRef(drop) {
		t.Fatalf("island drop instructions = %#v", fn.Instrs)
	}
}

func TestCanonicalReleaseLoweringCleansDirectIslandAtReturn(t *testing.T) {
	checked, state := t06CheckedAndState(t, `
func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let owner: island = core.island_new(16)
        return 0
`, allocplan.Options{})
	result, err := LowerPlannedProgram(
		checked,
		state.Plan,
		Options{CanonicalReleaseLowering: true},
	)
	if err != nil {
		t.Fatalf("LowerPlannedProgram: %v", err)
	}
	fn := findIRFuncByName(t, result.Program.Funcs, "main")
	produce := canonicalReleasePlanForRole(
		t,
		state.Plan,
		"main",
		plir.ReleaseUseProduce,
	)
	drop := canonicalReleasePlanForRole(
		t,
		state.Plan,
		"main",
		plir.ReleaseUseDrop,
	)
	birthIndex := firstInstrKindIndex(fn, ir.IRIslandNew)
	dropIndex := firstInstrKindIndex(fn, ir.IRDropOwned)
	if birthIndex < 0 || fn.Instrs[birthIndex].ReleasePlan != irReleasePlanRef(produce) {
		t.Fatalf("island birth instructions = %#v", fn.Instrs)
	}
	if dropIndex < 0 || dropIndex+1 >= len(fn.Instrs) ||
		fn.Instrs[dropIndex].ReleasePlan != irReleasePlanRef(drop) ||
		fn.Instrs[dropIndex+1].ReleasePlan != irReleasePlanRef(drop) {
		t.Fatalf("island cleanup instructions = %#v", fn.Instrs)
	}
}

func TestCanonicalReleaseLoweringCleansDirectIslandAtBlockExit(t *testing.T) {
	checked, state := t06CheckedAndState(t, `
func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let owner: island = core.island_new(16)
    return 0
`, allocplan.Options{})
	result, err := LowerPlannedProgram(
		checked,
		state.Plan,
		Options{CanonicalReleaseLowering: true},
	)
	if err != nil {
		t.Fatalf("LowerPlannedProgram: %v", err)
	}
	fn := findIRFuncByName(t, result.Program.Funcs, "main")
	drop := canonicalReleasePlanForRole(
		t,
		state.Plan,
		"main",
		plir.ReleaseUseDrop,
	)
	if !strings.HasPrefix(drop.ActionSource, "block@") {
		t.Fatalf("block cleanup source = %q", drop.ActionSource)
	}
	dropIndex := firstInstrKindIndex(fn, ir.IRDropOwned)
	if dropIndex < 0 || dropIndex+1 >= len(fn.Instrs) ||
		fn.Instrs[dropIndex].ReleasePlan != irReleasePlanRef(drop) ||
		fn.Instrs[dropIndex+1].ReleasePlan != irReleasePlanRef(drop) {
		t.Fatalf("block cleanup instructions = %#v", fn.Instrs)
	}
}

func TestCanonicalReleaseLoweringEmitsAutomaticCleanupInPlanOrder(
	t *testing.T,
) {
	checked, state := t06CheckedAndState(t, `
func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let first: island = core.island_new(16)
        let second: island = core.island_new(32)
        return 0
`, allocplan.Options{})
	result, err := LowerPlannedProgram(
		checked,
		state.Plan,
		Options{CanonicalReleaseLowering: true},
	)
	if err != nil {
		t.Fatalf("LowerPlannedProgram: %v", err)
	}
	var want []string
	for _, planFn := range state.Plan.Functions {
		if planFn.Name != "main" {
			continue
		}
		releases := append([]allocplan.ReleasePlanV1(nil), planFn.Releases...)
		sort.Slice(releases, func(i, j int) bool {
			return cleanupReleaseOrder(releases[i]) < cleanupReleaseOrder(releases[j])
		})
		for _, release := range releases {
			if release.Role == plir.ReleaseUseDrop {
				want = append(want, release.ID)
			}
		}
	}
	fn := findIRFuncByName(t, result.Program.Funcs, "main")
	var got []string
	for _, instr := range fn.Instrs {
		if instr.Kind == ir.IRDropOwned {
			got = append(got, instr.ReleasePlan.PlanID)
		}
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("cleanup order = %v, want plan order %v", got, want)
	}
}

func TestCanonicalReleaseLoweringRejectsLegacyOwnedDropConflict(t *testing.T) {
	checked, state := t06CheckedAndState(t, `
func dispose(value: consume island) -> Int:
    drop(value)
    return 0

func main() -> Int:
    return 0
`, allocplan.Options{})
	_, err := LowerPlannedProgram(
		checked,
		state.Plan,
		Options{
			CanonicalReleaseLowering: true,
			OwnedAllocDropLowering:   true,
		},
	)
	if err == nil || !strings.Contains(err.Error(), "conflicts") {
		t.Fatalf("LowerPlannedProgram error = %v, want legacy conflict", err)
	}
}

func TestCanonicalReleaseLoweringAuthenticatesOwnedTransfer(t *testing.T) {
	checked, state := t06CheckedAndState(t, `
func relay(value: consume island) -> island:
    return value

func main() -> Int:
    return 0
`, allocplan.Options{})
	result, err := LowerPlannedProgram(
		checked,
		state.Plan,
		Options{CanonicalReleaseLowering: true},
	)
	if err != nil {
		t.Fatalf("LowerPlannedProgram: %v", err)
	}
	relay := findIRFuncByName(t, result.Program.Funcs, "relay")
	if len(relay.Instrs) == 0 ||
		relay.Instrs[len(relay.Instrs)-1].ReleaseTransferPlan.Role !=
			string(plir.ReleaseUseTransfer) {
		t.Fatalf("relay transfer IR = %#v", relay.Instrs)
	}
}

func TestCanonicalReleaseLoweringRejectsForeignReleasePlan(t *testing.T) {
	_, original := t06CheckedAndState(t, `
func dispose(value: consume island) -> Int:
    drop(value)
    return 0

func main() -> Int:
    return 0
`, allocplan.Options{})
	foreignChecked, _ := t06CheckedAndState(t, `
func dispose(value: consume island) -> Int:

    drop(value)
    return 0

func main() -> Int:
    return 0
`, allocplan.Options{})
	_, err := LowerPlannedProgram(
		foreignChecked,
		original.Plan,
		Options{CanonicalReleaseLowering: true},
	)
	if err == nil || !strings.Contains(err.Error(), "action source") {
		t.Fatalf("LowerPlannedProgram error = %v, want foreign plan rejection", err)
	}
}

func TestCanonicalReleaseLoweringDisabledPreservesStagedIslandLowering(
	t *testing.T,
) {
	checked, state := t06CheckedAndState(t, `
func dispose(value: consume island) -> Int:
    drop(value)
    return 0

func main() -> Int:
    return 0
`, allocplan.Options{})
	result, err := LowerPlannedProgram(checked, state.Plan, Options{})
	if err != nil {
		t.Fatalf("LowerPlannedProgram: %v", err)
	}
	fn := findIRFuncByName(t, result.Program.Funcs, "dispose")
	if firstInstrKindIndex(fn, ir.IRDropOwned) >= 0 {
		t.Fatalf("staged lowering unexpectedly emitted IRDropOwned: %#v", fn.Instrs)
	}
	freeIndex := firstInstrKindIndex(fn, ir.IRIslandFree)
	if freeIndex < 0 || fn.Instrs[freeIndex].ReleasePlan.PlanID != "" {
		t.Fatalf("staged lowering island free = %#v", fn.Instrs)
	}
}

func TestCanonicalReleaseLoweringRejectsReleaseCFG(t *testing.T) {
	checked, state := t06CheckedAndState(t, `
func dispose(value: consume island, flag: Int) -> Int:
    if flag == 0:
        drop(value)
        return 0
    else:
        drop(value)
        return 1

func main() -> Int:
    return 0
`, allocplan.Options{})
	_, err := LowerPlannedProgram(
		checked,
		state.Plan,
		Options{CanonicalReleaseLowering: true},
	)
	if err == nil || !strings.Contains(
		err.Error(),
		plir.ReleaseLifecycleUnsupportedControlFlowReasonV1,
	) {
		t.Fatalf("LowerPlannedProgram error = %v, want CFG rejection", err)
	}
}

func TestCanonicalReleaseLoweringRejectsScopedIslandFallback(t *testing.T) {
	checked, state := t06CheckedAndState(t, `
func main() -> Int
uses alloc, islands, mem:
    island(16) as owner:
        let value: Int = 1
    return 0
`, allocplan.Options{})
	_, err := LowerPlannedProgram(
		checked,
		state.Plan,
		Options{CanonicalReleaseLowering: true},
	)
	if err == nil || !strings.Contains(err.Error(), "scoped island") {
		t.Fatalf("LowerPlannedProgram error = %v, want scoped island rejection", err)
	}
}

func TestCanonicalReleaseLoweringAllowsIsolatedLegacyIslandCFG(
	t *testing.T,
) {
	checked, state := t06CheckedAndState(t, `
func raw_probe(mem: cap.mem) -> Int throws raw.AllocateError
uses mem:
    unsafe:
        let allocator: raw.Allocator = core.memrt_allocator(mem)
        let allocation: raw.Allocation = try core.allocate_raw(
            raw.Layout(bytes: 16, alignment: 16),
            allocator,
            mem
        )
        let pointer: ptr = core.borrow_raw(allocation)
        let _: Int = core.store_i32(pointer, 42, mem)
        return core.load_i32(pointer, mem)

func legacy_cfg(flag: Bool) -> Int
uses alloc, islands, mem:
    island(64) as isl:
        var bytes: []u8 = core.island_make_u8(isl, 1)
        if flag:
            bytes[0] = 7
            return bytes[0]
        return 0
    return 0

func main() -> Int:
    return 0
`, allocplan.Options{})
	result, err := LowerPlannedProgram(
		checked,
		state.Plan,
		Options{
			Target:                            "linux-x64",
			PhysicalOwnerTokenABI:             true,
			CanonicalReleaseLowering:          true,
			AllowIsolatedLegacyIslandLowering: true,
		},
	)
	if err != nil {
		t.Fatalf("LowerPlannedProgram: %v", err)
	}
	raw := findIRFuncByName(t, result.Program.Funcs, "raw_probe")
	if firstInstrKindIndex(raw, ir.IRMemoryRawAllocateV1) < 0 ||
		firstInstrKindIndex(raw, ir.IRMemoryRawDropV1) < 0 {
		t.Fatalf("raw probe did not retain canonical raw release IR: %#v", raw.Instrs)
	}
	legacy := findIRFuncByName(t, result.Program.Funcs, "legacy_cfg")
	if firstInstrKindIndex(legacy, ir.IRIslandFree) < 0 {
		t.Fatalf("legacy CFG did not emit isolated release cleanup: %#v", legacy.Instrs)
	}
}

func TestCanonicalReleaseLoweringRejectsLegacyIslandMixedWithRawMemory(
	t *testing.T,
) {
	checked := semantics.CheckedFunc{
		Name: "mixed",
		Decl: &frontend.FuncDecl{Body: []frontend.Stmt{
			&frontend.IslandStmt{},
		}},
		Locals: map[string]semantics.LocalInfo{
			"allocation": {TypeName: "raw.Allocation"},
		},
	}
	if isolatedLegacyReleaseFunctionAllowed(
		checked,
		plir.Function{Name: "mixed"},
		nil,
		map[string]semantics.FuncSig{"mixed": {}},
	) {
		t.Fatal("mixed raw/island function was accepted for legacy island lowering")
	}
}

func TestCanonicalReleaseLoweringRejectsLegacyIslandHeapRelease(
	t *testing.T,
) {
	checked, state := t06CheckedAndState(t, `
func mixed(flag: Bool) -> Int
uses alloc, islands, mem:
    island(64) as isl:
        var bytes: []u8 = core.make_u8(1)
        if flag:
            return bytes.len
    return 0

func main() -> Int:
    return 0
`, allocplan.Options{})
	_, err := LowerPlannedProgram(
		checked,
		state.Plan,
		Options{
			Target:                            "linux-x64",
			CanonicalReleaseLowering:          true,
			AllowIsolatedLegacyIslandLowering: true,
		},
	)
	if err == nil || !strings.Contains(err.Error(), "unsupported") {
		t.Fatalf("LowerPlannedProgram error = %v, want heap release rejection", err)
	}
}

func TestCanonicalReleaseLoweringRejectsLegacyIslandOwnerTransferBoundary(
	t *testing.T,
) {
	err := validateIsolatedLegacyReleaseBoundaries(
		&plir.Program{Funcs: []plir.Function{{
			Name: "relay",
			Ops: []plir.Operation{{
				Kind:       plir.OpCall,
				CallTarget: "sink",
			}},
		}}},
		map[string]bool{"relay": true},
		map[string]semantics.FuncSig{
			"relay": {},
			"sink": {
				ParamTypes:     []string{"island"},
				ParamOwnership: []string{"consume"},
			},
		},
	)
	if err == nil || !strings.Contains(
		err.Error(),
		"isolated legacy owner-transfer boundary",
	) {
		t.Fatalf("LowerPlannedProgram error = %v, want owner boundary rejection", err)
	}
}

func TestCanonicalReleaseLoweringAcceptsPolicyFailureEdges(
	t *testing.T,
) {
	tests := []struct {
		name string
		src  string
	}{
		{
			name: "budget",
			src: `
func dispose(value: consume island) -> Int
uses budget
budget(8):
    drop(value)
    return 0

func main() -> Int:
    return 0
`,
		},
		{
			name: "consent",
			src: `
func dispose(token: consent.token, value: consume island) -> Int
uses privacy
privacy
consent(token):
    drop(value)
    return 0

func main() -> Int:
    return 0
`,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			checked, state := t06CheckedAndState(t, test.src, allocplan.Options{})
			result, err := LowerPlannedProgram(
				checked,
				state.Plan,
				Options{CanonicalReleaseLowering: true},
			)
			if err != nil {
				t.Fatalf("LowerPlannedProgram: %v", err)
			}
			for _, fn := range result.Program.Funcs {
				if err := VerifyFunc(fn); err != nil {
					t.Fatalf("VerifyFunc(%s): %v", fn.Name, err)
				}
			}
		})
	}
}

func TestCanonicalReleaseIRRejectsMismatchedDropPairRef(t *testing.T) {
	checked, state := t06CheckedAndState(t, `
func dispose(value: consume island) -> Int:
    drop(value)
    return 0

func main() -> Int:
    return 0
`, allocplan.Options{})
	result, err := LowerPlannedProgram(
		checked,
		state.Plan,
		Options{CanonicalReleaseLowering: true},
	)
	if err != nil {
		t.Fatalf("LowerPlannedProgram: %v", err)
	}
	schedule := canonicalReleaseScheduleForTest(t, checked, state)
	fn := cloneIRFunc(findIRFuncByName(t, result.Program.Funcs, "dispose"))
	freeIndex := firstInstrKindIndex(fn, ir.IRIslandFree)
	fn.Instrs[freeIndex].ReleasePlan.ActionID += ":tampered"
	err = schedule.function("dispose").validateIR(fn)
	if err == nil || !strings.Contains(err.Error(), "pair mismatch") {
		t.Fatalf("validateIR error = %v, want pair mismatch", err)
	}
}

func TestCanonicalReleaseIRRejectsDropFromWrongBindingLocal(t *testing.T) {
	checked, state := t06CheckedAndState(t, `
func dispose(value: consume island) -> Int:
    drop(value)
    return 0

func main() -> Int:
    return 0
`, allocplan.Options{})
	result, err := LowerPlannedProgram(
		checked,
		state.Plan,
		Options{CanonicalReleaseLowering: true},
	)
	if err != nil {
		t.Fatalf("LowerPlannedProgram: %v", err)
	}
	schedule := canonicalReleaseScheduleForTest(t, checked, state)
	fn := cloneIRFunc(findIRFuncByName(t, result.Program.Funcs, "dispose"))
	dropIndex := firstInstrKindIndex(fn, ir.IRDropOwned)
	if dropIndex == 0 || fn.Instrs[dropIndex-1].Kind != ir.IRLoadLocal {
		t.Fatalf("drop lacks preceding load: %#v", fn.Instrs)
	}
	fn.Instrs[dropIndex-1].Local++
	err = schedule.function("dispose").validateIR(fn)
	if err == nil || !strings.Contains(err.Error(), "drop local mismatch") {
		t.Fatalf("validateIR error = %v, want drop local mismatch", err)
	}
}

func TestCanonicalReleaseIRRejectsExtraUnannotatedIslandRelease(t *testing.T) {
	checked, state := t06CheckedAndState(t, `
func dispose(value: consume island) -> Int:
    drop(value)
    return 0

func main() -> Int:
    return 0
`, allocplan.Options{})
	result, err := LowerPlannedProgram(
		checked,
		state.Plan,
		Options{CanonicalReleaseLowering: true},
	)
	if err != nil {
		t.Fatalf("LowerPlannedProgram: %v", err)
	}
	schedule := canonicalReleaseScheduleForTest(t, checked, state)
	fn := cloneIRFunc(findIRFuncByName(t, result.Program.Funcs, "dispose"))
	fn.Instrs = append(fn.Instrs, ir.IRInstr{Kind: ir.IRIslandFree})
	err = schedule.function("dispose").validateIR(fn)
	if err == nil || !strings.Contains(err.Error(), "unannotated island IR") {
		t.Fatalf("validateIR error = %v, want unannotated island IR", err)
	}
}

func TestCanonicalReleaseIRRejectsMismatchedOwnedParamBinding(t *testing.T) {
	checked, state := t06CheckedAndState(t, `
func dispose(value: consume island) -> Int:
    drop(value)
    return 0

func main() -> Int:
    return 0
`, allocplan.Options{})
	result, err := LowerPlannedProgram(
		checked,
		state.Plan,
		Options{CanonicalReleaseLowering: true},
	)
	if err != nil {
		t.Fatalf("LowerPlannedProgram: %v", err)
	}
	schedule := canonicalReleaseScheduleForTest(t, checked, state)
	fn := cloneIRFunc(findIRFuncByName(t, result.Program.Funcs, "dispose"))
	if len(fn.OwnedParams) != 1 {
		t.Fatalf("owned params = %#v, want one", fn.OwnedParams)
	}
	fn.OwnedParams[0].ReleaseBinding.BindingID += ":tampered"
	err = schedule.function("dispose").validateIR(fn)
	if err == nil || !strings.Contains(err.Error(), "owned param") {
		t.Fatalf("validateIR error = %v, want owned param mismatch", err)
	}
}

func TestCanonicalReleaseIRRejectsUnconsumedProduce(t *testing.T) {
	checked, state := t06CheckedAndState(t, `
func main() -> Int
uses alloc, islands, mem:
    unsafe:
        let owner: island = core.island_new(16)
        drop(owner)
        return 0
`, allocplan.Options{})
	result, err := LowerPlannedProgram(
		checked,
		state.Plan,
		Options{CanonicalReleaseLowering: true},
	)
	if err != nil {
		t.Fatalf("LowerPlannedProgram: %v", err)
	}
	schedule := canonicalReleaseScheduleForTest(t, checked, state)
	fn := cloneIRFunc(findIRFuncByName(t, result.Program.Funcs, "main"))
	birthIndex := firstInstrKindIndex(fn, ir.IRIslandNew)
	fn.Instrs = append(fn.Instrs[:birthIndex], fn.Instrs[birthIndex+1:]...)
	err = schedule.function("main").validateIR(fn)
	if err == nil || !strings.Contains(err.Error(), "produce") {
		t.Fatalf("validateIR error = %v, want missing produce", err)
	}
}

func TestCanonicalReleasePreflightRejectsGuardsTokensAndDropFlags(
	t *testing.T,
) {
	tests := []struct {
		name   string
		mutate func(*allocplan.FunctionPlan)
		want   string
	}{
		{
			name: "guard",
			mutate: func(fn *allocplan.FunctionPlan) {
				fn.Releases[0].GuardIDs = []string{"guard:present"}
			},
			want: "release guards",
		},
		{
			name: "token",
			mutate: func(fn *allocplan.FunctionPlan) {
				fn.ReleaseBindings[0].Tokens = []releasecontract.ReleaseTokenBindingV1{{}}
			},
			want: "release tokens",
		},
		{
			name: "drop flag",
			mutate: func(fn *allocplan.FunctionPlan) {
				fn.ReleaseBindings[0].DropFlags =
					[]releasecontract.ReleaseDropFlagBindingV1{{}}
			},
			want: "release drop flags",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			checked, prog, planned, plan := canonicalReleasePreflightFixture()
			test.mutate(&planned)
			_, err := buildCanonicalReleaseFunction(checked, prog, planned, plan, nil)
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("preflight error = %v, want %q", err, test.want)
			}
		})
	}
}

func TestCanonicalReleasePreflightRejectsUnusedNonIslandDescriptor(
	t *testing.T,
) {
	plan := &allocplan.Plan{
		ReleaseDescriptorPool: releasecontract.ReleaseDescriptorPoolV1{
			Descriptors: []releasecontract.ReleaseDescriptorV1{{
				OwnershipClass: releasecontract.ReleaseSemanticOwned,
				Layout: releasecontract.ReleaseLayoutShapeV1{
					Kind: releasecontract.ReleaseLayoutSlice,
				},
				Action: releasecontract.ReleaseActionV1{
					Kind: releasecontract.ReleaseActionAllocation,
				},
			}},
		},
	}
	_, err := buildCanonicalReleaseProgram(
		&semantics.CheckedProgram{},
		&plir.Program{},
		plan,
	)
	if err == nil || !strings.Contains(err.Error(), "non-island") {
		t.Fatalf("preflight error = %v, want non-island descriptor rejection", err)
	}
}

func TestCanonicalReleasePreflightRejectsReleaseUnsupportedMarker(
	t *testing.T,
) {
	marker, err := plir.NewReleaseLifecycleUnsupportedControlFlowV1()
	if err != nil {
		t.Fatalf("NewReleaseLifecycleUnsupportedControlFlowV1: %v", err)
	}
	prog := &plir.Program{Funcs: []plir.Function{{
		Name:               "branch",
		ReleaseUnsupported: marker,
	}}}
	plan := &allocplan.Plan{Functions: []allocplan.FunctionPlan{{
		Name:               "branch",
		ReleaseUnsupported: marker,
	}}}
	_, err = buildCanonicalReleaseProgram(
		&semantics.CheckedProgram{},
		prog,
		plan,
	)
	if err == nil || !strings.Contains(
		err.Error(),
		plir.ReleaseLifecycleUnsupportedControlFlowReasonV1,
	) {
		t.Fatalf("preflight error = %v, want release marker rejection", err)
	}
}

func TestCanonicalReleasePreflightRejectsAggregateTransferMarker(
	t *testing.T,
) {
	marker, err := plir.NewReleaseLifecycleUnsupportedAggregateTransferV1()
	if err != nil {
		t.Fatalf("NewReleaseLifecycleUnsupportedAggregateTransferV1: %v", err)
	}
	prog := &plir.Program{Funcs: []plir.Function{{
		Name:               "aggregate",
		ReleaseUnsupported: marker,
	}}}
	plan := &allocplan.Plan{Functions: []allocplan.FunctionPlan{{
		Name:               "aggregate",
		ReleaseUnsupported: marker,
	}}}
	_, err = buildCanonicalReleaseProgram(
		&semantics.CheckedProgram{},
		prog,
		plan,
	)
	if err == nil || !strings.Contains(
		err.Error(),
		plir.ReleaseLifecycleUnsupportedAggregateTransferReasonV1,
	) {
		t.Fatalf("preflight error = %v, want aggregate marker rejection", err)
	}
}

func TestCanonicalReleasePreflightRejectsAuthenticatedCleanupFrameMarker(
	t *testing.T,
) {
	checked, state := t06CheckedAndState(t, `
async func hold() -> Int
uses alloc, mem:
    let bytes: []u8 = core.make_u8(1)
    return bytes.len - 1

func main() -> Int:
    return 0
`, allocplan.Options{})
	var marker *plir.ReleaseUnsupportedV1
	for _, fn := range state.PLIR.Funcs {
		if fn.Name == "hold" {
			marker = fn.ReleaseUnsupported
			break
		}
	}
	if marker == nil ||
		marker.Reason != plir.ReleaseLifecycleUnsupportedCleanupFrameReasonV1 ||
		marker.FunctionID != "hold" || marker.ContractDigest == "" {
		t.Fatalf("authenticated cleanup-frame marker = %#v", marker)
	}
	_, err := LowerPlannedProgram(
		checked,
		state.Plan,
		Options{CanonicalReleaseLowering: true},
	)
	if err == nil || !strings.Contains(
		err.Error(),
		plir.ReleaseLifecycleUnsupportedCleanupFrameReasonV1,
	) {
		t.Fatalf("LowerPlannedProgram error = %v, want cleanup-frame rejection", err)
	}
}

func TestCanonicalReleasePreflightRejectsPlanOnlyReleaseMarker(
	t *testing.T,
) {
	marker, err := plir.NewReleaseLifecycleUnsupportedControlFlowV1()
	if err != nil {
		t.Fatalf("NewReleaseLifecycleUnsupportedControlFlowV1: %v", err)
	}
	prog := &plir.Program{Funcs: []plir.Function{{Name: "branch"}}}
	plan := &allocplan.Plan{Functions: []allocplan.FunctionPlan{{
		Name:               "branch",
		ReleaseUnsupported: marker,
	}}}
	_, err = buildCanonicalReleaseProgram(
		&semantics.CheckedProgram{},
		prog,
		plan,
	)
	if err == nil || !strings.Contains(
		err.Error(),
		"PLIR/allocation-plan release lifecycle marker mismatch",
	) {
		t.Fatalf("preflight error = %v, want plan-only marker rejection", err)
	}
}

func TestCanonicalReleasePreflightRejectsEarlyReleaseUnsafeIsland(
	t *testing.T,
) {
	checked, prog, planned, plan := canonicalReleasePreflightFixture()
	plan.ReleaseDescriptorPool.Descriptors[0].EarlyReleaseSafe = false
	_, err := buildCanonicalReleaseFunction(checked, prog, planned, plan, nil)
	if err == nil || !strings.Contains(err.Error(), "early-release-unsafe") {
		t.Fatalf("preflight error = %v, want early-release-unsafe rejection", err)
	}
}

func canonicalReleasePlanForRole(
	t *testing.T,
	plan *allocplan.Plan,
	function string,
	role plir.ReleaseUseRole,
) allocplan.ReleasePlanV1 {
	t.Helper()
	for _, fn := range plan.Functions {
		if fn.Name != function {
			continue
		}
		for _, release := range fn.Releases {
			if release.Role == role {
				return release
			}
		}
	}
	t.Fatalf("missing %s release role %q", function, role)
	return allocplan.ReleasePlanV1{}
}

func irReleasePlanRef(release allocplan.ReleasePlanV1) ir.IRReleasePlanRefV1 {
	return ir.IRReleasePlanRefV1{
		PlanID:           release.ID,
		PlanDigest:       release.Digest,
		ActionID:         release.ActionID,
		ActionSource:     release.ActionSource,
		Role:             string(release.Role),
		BindingID:        release.BindingID,
		BindingDigest:    release.BindingDigest,
		DescriptorID:     release.DescriptorID,
		DescriptorAction: string(release.DescriptorAction.Kind),
		EarlyReleaseSafe: release.EarlyReleaseSafe,
	}
}

func canonicalReleaseScheduleForTest(
	t *testing.T,
	checked *semantics.CheckedProgram,
	state *memorypipeline.State,
) *canonicalReleaseProgram {
	t.Helper()
	schedule, err := buildCanonicalReleaseProgram(checked, state.PLIR, state.Plan)
	if err != nil {
		t.Fatalf("buildCanonicalReleaseProgram: %v", err)
	}
	return schedule
}

func canonicalReleasePreflightFixture() (
	semantics.CheckedFunc,
	plir.Function,
	allocplan.FunctionPlan,
	*allocplan.Plan,
) {
	descriptor := releasecontract.ReleaseDescriptorV1{
		ID:               "release:test:island",
		OwnershipClass:   releasecontract.ReleaseSemanticOwned,
		EarlyReleaseSafe: true,
		Layout: releasecontract.ReleaseLayoutShapeV1{
			Kind: releasecontract.ReleaseLayoutIsland,
		},
		Action: releasecontract.ReleaseActionV1{
			Kind: releasecontract.ReleaseActionIsland,
		},
	}
	binding := releasecontract.ReleaseBindingV1{
		ID:           "binding:main:owner",
		ValueID:      "local:owner",
		BirthID:      "op0:output:0",
		DescriptorID: descriptor.ID,
	}
	checked := semantics.CheckedFunc{
		Name: "main",
		Locals: map[string]semantics.LocalInfo{
			"owner": {Base: 0, SlotCount: 1, TypeName: "island"},
		},
	}
	prog := plir.Function{
		Name: "main",
		Ops: []plir.Operation{
			{
				ID:         "op0",
				Kind:       plir.OpCall,
				CallTarget: "core.island_new",
				Outputs:    []string{"local:owner"},
			},
			{ID: "op1", Kind: plir.OpRelease},
		},
	}
	planned := allocplan.FunctionPlan{
		Name:            "main",
		ReleaseBindings: []releasecontract.ReleaseBindingV1{binding},
		Releases: []allocplan.ReleasePlanV1{
			{
				ID:           "produce",
				ActionID:     "op0",
				ActionSource: "test.tetra:1:1",
				Role:         plir.ReleaseUseProduce,
				BindingID:    binding.ID,
				DescriptorID: descriptor.ID,
			},
			{
				ID:           "drop",
				ActionID:     "op1",
				ActionSource: "test.tetra:2:1",
				Role:         plir.ReleaseUseDrop,
				BindingID:    binding.ID,
				DescriptorID: descriptor.ID,
			},
		},
	}
	plan := &allocplan.Plan{
		ReleaseDescriptorPool: releasecontract.ReleaseDescriptorPoolV1{
			Descriptors: []releasecontract.ReleaseDescriptorV1{descriptor},
		},
	}
	return checked, prog, planned, plan
}

// Extra leaf plans belong to the instruction whose site took the primary
// plans. An unrelated call or return emitted first at the same source position
// must not pick them up, which is what the former implicit attachment in emit
// did.
func TestCanonicalReleaseLeafPlansBindToTheirSiteV1(t *testing.T) {
	pos := frontend.Position{File: "anchor.tetra", Line: 3, Col: 5}
	for _, test := range []struct {
		name string
		kind ir.IRInstrKind
		role plir.ReleaseUseRole
	}{
		{"call", ir.IRCall, plir.ReleaseUseProduce},
		{"return", ir.IRReturn, plir.ReleaseUseTransfer},
	} {
		t.Run(test.name, func(t *testing.T) {
			plans := []allocplan.ReleasePlanV1{
				{ID: "plan:a", Role: test.role, BindingID: "binding:a"},
				{ID: "plan:b", Role: test.role, BindingID: "binding:b"},
			}
			f := &canonicalReleaseFunction{
				name: "anchor",
				bindings: map[string]canonicalReleaseBinding{
					"binding:a": {tokenValueID: "token:a"},
					"binding:b": {tokenValueID: "token:b"},
				},
				tokenLocals:      map[string]int{"token:a": 7, "token:b": 8},
				produceBySource:  map[string][]allocplan.ReleasePlanV1{},
				consumeBySource:  map[string][]allocplan.ReleasePlanV1{},
				transferBySource: map[string][]allocplan.ReleasePlanV1{},
			}
			source := releaseSource(pos)
			take := f.takeRemainingCallLeafPlansV1
			if test.kind == ir.IRCall {
				f.produceBySource[source] = plans
			} else {
				f.transferBySource[source] = plans
				take = f.takeRemainingTransferLeafPlansV1
			}
			l := &lowerer{canonicalRelease: f, budgetFailLabel: -1}
			l.emit(ir.IRInstr{Kind: test.kind, Name: "unrelated", Pos: pos})
			l.emitWithLeafPlansV1(ir.IRInstr{Kind: test.kind, Name: "intended", Pos: pos},
				take(pos))
			if _, misanchored := f.leafPlanSites[0]; misanchored {
				t.Fatalf("leaf plans bound to the unrelated instruction: %#v", f.leafPlanSites)
			}
			site, ok := f.leafPlanSites[1]
			if !ok || site.name != "intended" || site.kind != test.kind ||
				len(site.leaves) != 2 || site.leaves[0].TokenLocal != 7 ||
				site.leaves[1].TokenLocal != 8 {
				t.Fatalf("leaf plan site = %#v, want both leaves on the intended instruction",
					f.leafPlanSites)
			}
			if len(f.produceBySource[source])+len(f.transferBySource[source]) != 0 {
				t.Fatal("leaf plans left behind after the site took them")
			}
		})
	}
}
