package lower

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/allocplan"
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/memorypipeline"
	"tetra_language/compiler/internal/module"
	"tetra_language/compiler/internal/plir"
	corerangeproof "tetra_language/compiler/internal/rangeproof"
	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/semantics"
)

func TestNestedConsumedParamCheckedDescriptorPathV2(t *testing.T) {
	for _, tc := range []struct {
		name, cases string
		ordinal     int32
	}{
		{"empty-first", "    case empty\n    case held(island, []u8)\n", 1},
		{"held-first", "    case held(island, []u8)\n    case empty\n", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			source := "enum Inner:\n" + tc.cases +
				"func take(value: consume Inner?) -> Int:\n    return 0\n" +
				"func main() -> Int:\n    return 0\n"
			file, err := frontend.ParseFile([]byte(source), tc.name+".tetra")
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
			prog, err := plir.FromCheckedProgram(checked)
			if err != nil {
				t.Fatal(err)
			}
			var checkedTake semantics.CheckedFunc
			var take plir.Function
			for _, fn := range checked.Funcs {
				if fn.Name == "take" {
					checkedTake = fn
				}
			}
			for _, fn := range prog.Funcs {
				if fn.Name == "take" {
					take = fn
				}
			}
			if checkedTake.Decl == nil || len(take.ReleaseBindings) != 2 {
				t.Fatalf("checked take or release leaves missing: %+v", take.ReleaseBindings)
			}
			descriptors := map[string]releasecontract.ReleaseDescriptorV1{}
			for _, descriptor := range checked.ReleaseDescriptors {
				descriptors[descriptor.ID] = descriptor
			}
			entryBindings := map[string]canonicalReleaseBinding{}
			for _, binding := range take.ReleaseBindings {
				entry, applicable, err := canonicalNestedConsumedParamEntryV2(
					checkedTake, take, binding, checked.Types, descriptors,
				)
				if err != nil || !applicable || entry.paramIndex != 0 ||
					entry.rootName != "value" || entry.rootType != "Inner?" ||
					len(entry.guards) != 2 ||
					entry.guards[1].ExpectedOrdinal != tc.ordinal {
					t.Fatalf("entry %s = %+v, applicable=%t, err=%v", binding.ValueID, entry, applicable, err)
				}
				switch binding.TypeName {
				case "island":
					if entry.leafPath != "value.held.0" || entry.leafOffset != 1 ||
						entry.lanePath != "value/held.0" {
						t.Fatalf("Island entry = %+v", entry)
					}
				case "[]u8":
					if entry.leafPath != "value.held.1" || entry.leafOffset != 2 ||
						entry.lanePath != "value/held.1" {
						t.Fatalf("heap entry = %+v", entry)
					}
				default:
					t.Fatalf("unexpected leaf binding %+v", binding)
				}
				storage, slots := canonicalReleaseStorageIsland, 1
				if binding.TypeName != "island" {
					storage, slots = canonicalReleaseStorageAllocation, 2
				}
				entryCopy := entry
				entryBindings[binding.ID] = canonicalReleaseBinding{
					binding: binding, entry: true, storage: storage,
					local: checkedTake.Locals["value"].Base + entry.leafOffset,
					slots: slots, guardedParam: &entryCopy,
				}
				wrong := binding
				wrong.DescriptorID = "missing:leaf"
				if _, applicable, err := canonicalNestedConsumedParamEntryV2(
					checkedTake, take, wrong, checked.Types, descriptors,
				); !applicable || err == nil {
					t.Fatal("changed leaf descriptor gained guarded entry authority")
				}
				wrong = binding
				wrong.TypeName = "[]i32"
				if _, applicable, err := canonicalNestedConsumedParamEntryV2(
					checkedTake, take, wrong, checked.Types, descriptors,
				); !applicable || err == nil {
					t.Fatal("changed leaf type gained guarded entry authority")
				}
				wrong = binding
				wrong.ValueID = "param:value.value.empty.0"
				wrong.BirthID = "entry:param:value.value.empty.0"
				if _, applicable, err := canonicalNestedConsumedParamEntryV2(
					checkedTake, take, wrong, checked.Types, descriptors,
				); !applicable || err == nil {
					t.Fatal("changed arm gained guarded entry authority")
				}
				wrongTake := take
				wrongSummary := *take.Summary
				wrongTake.Summary = &wrongSummary
				wrongSummary.ParamReleaseDescriptors = append(
					[]*plir.ReleaseDescriptorRefV1(nil), take.Summary.ParamReleaseDescriptors...,
				)
				wrongRoot := *wrongSummary.ParamReleaseDescriptors[0]
				wrongRoot.DescriptorID = "missing:root"
				wrongSummary.ParamReleaseDescriptors[0] = &wrongRoot
				if _, applicable, err := canonicalNestedConsumedParamEntryV2(
					checkedTake, wrongTake, binding, checked.Types, descriptors,
				); !applicable || err == nil {
					t.Fatal("changed root gained guarded entry authority")
				}
			}
			f := &canonicalReleaseFunction{name: "take", bindings: entryBindings}
			if err := f.bindNestedConsumedParamEntriesV2(&lowerer{locals: checkedTake.Locals}); err != nil {
				t.Fatal(err)
			}
			for _, binding := range f.bindings {
				if binding.guardedRootLocal != checkedTake.Locals["value"].Base ||
					len(binding.guardedIRGuards) != 2 ||
					binding.guardedIRGuards[0].Kind != ir.IRIslandResultOptionalPresentV2 ||
					binding.guardedIRGuards[1].Kind != ir.IRIslandResultEnumTagEqV2 {
					t.Fatalf("physical guarded entry = %+v", binding)
				}
			}
		})
	}
}

func TestNestedConsumedParamDirectCallerTransportV2(t *testing.T) {
	for _, tc := range []struct{ name, cases, value string }{
		{"held-empty-first", "    case empty\n    case held(island, []u8)\n",
			"Inner.held(core.island_new(64), core.make_u8(3))"},
		{"held-first", "    case held(island, []u8)\n    case empty\n",
			"Inner.held(core.island_new(64), core.make_u8(3))"},
		{"none", "    case empty\n    case held(island, []u8)\n", "none"},
		{"empty", "    case empty\n    case held(island, []u8)\n", "Inner.empty"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			source := "enum Inner:\n" + tc.cases +
				"func take(value: consume Inner?) -> Int:\n    return 0\n" +
				"func main() -> Int\nuses alloc, islands, mem:\n    unsafe:\n" +
				"        let value: Inner? = " + tc.value + "\n" +
				"        return take(value)\n"
			file, err := frontend.ParseFile([]byte(source), tc.name+".tetra")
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
			prog, err := plir.FromCheckedProgram(checked)
			if err != nil {
				t.Fatal(err)
			}
			var main semantics.CheckedFunc
			var mainPLIR plir.Function
			var mainPlan allocplan.FunctionPlan
			for _, fn := range checked.Funcs {
				if fn.Name == "main" {
					main = fn
				}
			}
			for _, fn := range prog.Funcs {
				if fn.Name == "main" {
					mainPLIR = fn
				}
			}
			for _, fn := range state.Plan.Functions {
				if fn.Name == "main" {
					mainPlan = fn
				}
			}
			if main.Decl == nil || mainPLIR.Name == "" {
				t.Fatal("missing checked caller or plan")
			}
			if mainPlan.Name == "" {
				mainPlan.Name = "main"
			}
			releaseFn, err := buildCanonicalReleaseFunction(main, mainPLIR,
				mainPlan, state.Plan, checked.Types)
			if err != nil {
				t.Fatal(err)
			}
			fn, err := lowerCheckedFuncWithOptions(main, checked.Types,
				checked.ReleaseDescriptors, checked.FuncSigs, nil,
				typedTaskStagedTarget{}, nil, nil, nil, nil,
				Options{Target: "linux-x64", CanonicalReleaseLowering: true,
					PhysicalOwnerTokenABI: true},
				releaseFn, allocationPlanByFunction(state.Plan)["main"],
				corerangeproof.CallBoundaryLenProof{},
				corerangeproof.HelperSummaryProof{},
				corerangeproof.HelperOffsetProof{},
			)
			if err != nil {
				t.Fatal(err)
			}
			if err := releaseFn.rebaseGuardedCallTransportsV2(&fn); err != nil {
				t.Fatal(err)
			}
			if err := VerifyFunc(fn); err != nil {
				t.Fatal(err)
			}
			if err := releaseFn.validateIR(fn); err != nil {
				t.Fatal(err)
			}
			found := 0
			for index, instr := range fn.Instrs {
				if instr.Kind != ir.IRCall || instr.Name != "take" {
					continue
				}
				if !instr.HasGuardedConsumeTransportV2 ||
					!ir.VerifyGuardedConsumeTransportV2(fn, index,
						instr.GuardedConsumeTransportV2) {
					t.Fatalf("direct guarded call %d lacks exact transport", index)
				}
				if tc.name == "none" || tc.name == "empty" {
					witness := instr.GuardedConsumeTransportV2
					if witness.SourceLoadIndex < 2*witness.RootSlots {
						t.Fatal("inactive root has no complete physical initialization")
					}
					start := witness.SourceLoadIndex - 2*witness.RootSlots
					for slot := 0; slot < witness.RootSlots; slot++ {
						value := fn.Instrs[start+slot]
						store := fn.Instrs[start+witness.RootSlots+slot]
						want := int32(0)
						if tc.name == "empty" && slot == witness.RootSlots-1 {
							want = 1
						}
						if value.Kind != ir.IRConstI32 || value.Imm != want ||
							store.Kind != ir.IRStoreLocal ||
							store.Local != witness.SourceRootLocal+witness.RootSlots-1-slot {
							t.Fatalf("inactive root slot %d lacks checked zero/tag store", slot)
						}
					}
				}
				found++
				if strings.HasPrefix(tc.name, "held") {
					witness := instr.GuardedConsumeTransportV2
					for _, mutation := range []struct {
						name   string
						change func(*ir.IRFunc)
					}{
						{"wrong-root", func(bad *ir.IRFunc) {
							bad.Instrs[witness.SourceLoadIndex].Local++
						}},
						{"wrong-discriminator-spill", func(bad *ir.IRFunc) {
							for at := index - 1; at > witness.SourceLoadIndex; at-- {
								if bad.Instrs[at].Kind == ir.IRLoadLocal &&
									bad.Instrs[at].Local == witness.SourceRootLocal+9 {
									bad.Instrs[at].Local++
									return
								}
							}
							t.Fatal("missing discriminator spill for mutation")
						}},
						{"wrong-heap-token", func(bad *ir.IRFunc) {
							bad.Instrs[index].GuardedConsumeTransportV2.Tokens[0].SourceLocal++
						}},
					} {
						t.Run(mutation.name, func(t *testing.T) {
							bad := cloneIRFunc(fn)
							mutation.change(&bad)
							if err := releaseFn.validateIR(bad); err == nil {
								t.Fatal("changed source-backed call transport was accepted")
							}
							if err := releaseFn.validateIR(fn); err != nil {
								t.Fatalf("mutation aliased retained proof: %v", err)
							}
						})
					}
				}
			}
			if found != 1 {
				t.Fatalf("guarded calls=%d, want 1", found)
			}
		})
	}
}

func TestNestedConsumedParamPhysicalEntryV2(t *testing.T) {
	for _, tc := range []struct{ name, payload string }{
		{"island", "island"},
		{"mixed", "island, []u8"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			source := "enum Inner:\n    case empty\n    case held(" + tc.payload + ")\n" +
				"func take(value: consume Inner?) -> Int:\n    return 0\n" +
				"func main() -> Int:\n    return 0\n"
			file, err := frontend.ParseFile([]byte(source), tc.name+".tetra")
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
			for _, legacy := range []bool{false, true} {
				result, err := LowerPlannedProgram(checked, state.Plan, Options{
					Target: "linux-x64", CanonicalReleaseLowering: true,
					PhysicalOwnerTokenABI:             true,
					AllowIsolatedLegacyIslandLowering: legacy,
				})
				if err != nil {
					t.Fatal(err)
				}
				if result == nil || result.Program == nil {
					t.Fatal("missing guarded IR")
				}
				if tc.name == "mixed" && !legacy {
					plirProg, probeErr := plir.FromCheckedProgram(checked)
					if probeErr != nil {
						t.Fatal(probeErr)
					}
					var take semantics.CheckedFunc
					var takePLIR plir.Function
					var takePlan allocplan.FunctionPlan
					for _, candidate := range checked.Funcs {
						if candidate.Name == "take" {
							take = candidate
						}
					}
					for _, candidate := range plirProg.Funcs {
						if candidate.Name == "take" {
							takePLIR = candidate
						}
					}
					for _, candidate := range state.Plan.Functions {
						if candidate.Name == "take" {
							takePlan = candidate
						}
					}
					releaseFn, probeErr := buildCanonicalReleaseFunction(
						take,
						takePLIR,
						takePlan,
						state.Plan,
						checked.Types,
					)
					if probeErr != nil {
						t.Fatal(probeErr)
					}
					fn, probeErr := lowerCheckedFuncWithOptions(take, checked.Types,
						checked.ReleaseDescriptors, checked.FuncSigs, nil,
						typedTaskStagedTarget{}, nil, nil, nil, nil,
						Options{Target: "linux-x64", CanonicalReleaseLowering: true,
							PhysicalOwnerTokenABI: true}, releaseFn,
						allocationPlanByFunction(state.Plan)["take"],
						corerangeproof.CallBoundaryLenProof{},
						corerangeproof.HelperSummaryProof{},
						corerangeproof.HelperOffsetProof{})
					if probeErr != nil {
						t.Fatal(probeErr)
					}
					guardedDrops := 0
					for index, instr := range fn.Instrs {
						if instr.Kind != ir.IRDropOwned {
							continue
						}
						binding, found := releaseFn.bindings[instr.ReleasePlan.BindingID]
						if !found || binding.guardedParam == nil {
							continue
						}
						if !releaseFn.guardedConsumedParamCleanupPhysicalV2(fn, index, binding) {
							t.Fatalf("guarded cleanup %d reads payload before guards", index)
						}
						guardedDrops++
					}
					if guardedDrops != 2 {
						t.Fatalf("physical guarded cleanup drops=%d, want 2", guardedDrops)
					}
				}
				guarded := 0
				for _, fn := range result.Program.Funcs {
					if fn.Name != "take" {
						continue
					}
					for _, param := range fn.OwnedParams {
						if len(param.Guards) != 2 || param.GuardedRootDescriptor == "" {
							t.Fatalf("guarded entry metadata absent: %+v", param)
						}
						guarded++
					}
				}
				want := 1
				if tc.name == "mixed" {
					want = 2
				}
				if guarded != want {
					t.Fatalf("guarded leaves=%d, want %d", guarded, want)
				}
			}
		})
	}
}

func TestNestedConsumedParamNoncanonicalRoutesStayClosedV2(t *testing.T) {
	for _, tc := range []struct {
		name, source string
		closed       bool
	}{
		{
			"guarded-island",
			"enum Inner:\n    case empty\n    case held(island)\nfunc take(value: consume Inner?) -> " +
				"Int:\n    return 0\nfunc main() -> Int:\n    return 0\n",
			true,
		},
		{
			"guarded-mixed",
			"enum Inner:\n    case empty\n    case held(island, []u8)\nfunc take(value: consume Inner?) " +
				"-> Int:\n    return 0\nfunc main() -> Int:\n    return 0\n",
			true,
		},
		{
			"plain",
			"func take(value: Int) -> Int:\n    return value\nfunc main() -> Int:\n    return take(0)\n",
			false,
		},
		{
			"unguarded-island",
			"func take(value: consume island) -> Int:\n    return 0\nfunc main() -> Int:\n    return 0\n",
			false,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			file, err := frontend.ParseFile([]byte(tc.source), tc.name+".tetra")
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
			opt := Options{Target: "linux-x64", PhysicalOwnerTokenABI: true}
			ordinary, err := LowerPlannedProgram(checked, state.Plan, opt)
			if tc.closed {
				if err == nil ||
					!strings.Contains(err.Error(), "guarded consumed parameter requires canonical") {
					t.Fatalf("noncanonical guarded entry accepted: result=%v err=%v", ordinary, err)
				}
			} else if err != nil {
				t.Fatal(err)
			}
			previous := ordinary
			if previous == nil {
				previous = &ProgramResult{Program: &ir.IRProgram{}}
			}
			incremental, err := LowerPlannedProgramIncrementalFunctions(
				checked, state.Plan, opt, previous, map[string]bool{}, map[string]bool{},
			)
			if tc.closed {
				if err == nil ||
					!strings.Contains(err.Error(), "guarded consumed parameter requires canonical") {
					t.Fatalf("incremental guarded entry accepted: result=%v err=%v", incremental, err)
				}
			} else if err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestNestedConsumedParamPhysicalCleanupPrefixV2(t *testing.T) {
	entry := &canonicalGuardedParamEntryV2{
		rootName: "value", rootType: "Inner?", leafOffset: 1,
	}
	guards := []canonicalReleaseLeafGuard{
		{kind: releasecontract.ReleaseGuardOptionalPresent, valueLocal: 2},
		{kind: releasecontract.ReleaseGuardEnumTagEq, valueLocal: 0, expectedOrdinal: 1},
	}
	binding := canonicalReleaseBinding{
		binding: releasecontract.ReleaseBindingV1{ID: "held"},
		entry:   true, storage: canonicalReleaseStorageIsland,
		local: 1, slots: 1, guardedParam: entry,
		guardedRootLocal: 0, islandGuards: guards,
	}
	f := &canonicalReleaseFunction{
		bindings: map[string]canonicalReleaseBinding{"held": binding},
		types: map[string]*semantics.TypeInfo{
			"Inner?": {SlotCount: 3},
		},
	}
	fn := ir.IRFunc{ParamSlots: 3, LocalSlots: 3, Instrs: []ir.IRInstr{
		{Kind: ir.IRLoadLocal, Local: 2},
		{Kind: ir.IRJmpIfZero, Label: 7},
		{Kind: ir.IRLoadLocal, Local: 0},
		{Kind: ir.IRConstI32, Imm: 1},
		{Kind: ir.IRCmpEqI32},
		{Kind: ir.IRJmpIfZero, Label: 7},
		{Kind: ir.IRLoadLocal, Local: 1},
		{Kind: ir.IRDropOwned, ReleasePlan: ir.IRReleasePlanRefV1{BindingID: "held"}},
		{Kind: ir.IRIslandFree},
		{Kind: ir.IRLabel, Label: 7},
		{Kind: ir.IRConstI32, Imm: 0},
		{Kind: ir.IRReturn},
	}}
	if !f.guardedConsumedParamCleanupPhysicalV2(fn, 7, binding) {
		t.Fatal("checked prefix was rejected")
	}
	for _, tc := range []struct {
		name   string
		mutate func(*ir.IRFunc)
	}{
		{"wrong-ordinal", func(fn *ir.IRFunc) { fn.Instrs[3].Imm = 0 }},
		{"wrong-root-slot", func(fn *ir.IRFunc) { fn.Instrs[0].Local = 0 }},
		{"payload-before-guards", func(fn *ir.IRFunc) {
			fn.Instrs = append([]ir.IRInstr{{Kind: ir.IRLoadLocal, Local: 1}}, fn.Instrs...)
		}},
		{"guard-clobber", func(fn *ir.IRFunc) {
			fn.Instrs = append([]ir.IRInstr{{Kind: ir.IRStoreLocal, Local: 2}}, fn.Instrs...)
		}},
		{"payload-address", func(fn *ir.IRFunc) {
			fn.Instrs = append([]ir.IRInstr{{Kind: ir.IRLocalAddr, Local: 1}}, fn.Instrs...)
		}},
		{"wrong-plan", func(fn *ir.IRFunc) { fn.Instrs[7].ReleasePlan.BindingID = "other" }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			bad := fn
			bad.Instrs = append([]ir.IRInstr(nil), fn.Instrs...)
			tc.mutate(&bad)
			drop := 7
			if len(bad.Instrs) != len(fn.Instrs) {
				drop++
			}
			if f.guardedConsumedParamCleanupPhysicalV2(bad, drop, binding) {
				t.Fatal("changed physical entry gained release authority")
			}
		})
	}
}

func TestNestedConsumedParamInactiveTokenSourceV2(t *testing.T) {
	for _, tc := range []struct{ name, value string }{
		{"none", "none"}, {"empty", "Inner.empty"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			source := "enum Inner:\n    case empty\n    case held(island, []u8)\n" +
				"func take(value: consume Inner?) -> Int:\n    return 0\n" +
				"func main() -> Int\nuses alloc, islands, mem:\n    unsafe:\n" +
				"        let value: Inner? = " + tc.value + "\n" +
				"        return take(value)\n"
			file, err := frontend.ParseFile([]byte(source), tc.name+".tetra")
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
			var main semantics.CheckedFunc
			for _, fn := range checked.Funcs {
				if fn.Name == "main" {
					main = fn
				}
			}
			if main.Decl == nil || len(main.Decl.Body) != 1 {
				t.Fatal("missing checked main")
			}
			unsafe, ok := main.Decl.Body[0].(*frontend.UnsafeStmt)
			if !ok || len(unsafe.Body) != 2 {
				t.Fatalf("unexpected source body: %+v", main.Decl.Body)
			}
			ret, ok := unsafe.Body[1].(*frontend.ReturnStmt)
			if !ok {
				t.Fatal("missing return")
			}
			call, ok := ret.Value.(*frontend.CallExpr)
			if !ok || len(call.Args) != 1 {
				t.Fatal("missing call")
			}
			l := &lowerer{types: checked.Types,
				canonicalRelease: &canonicalReleaseFunction{sourceBody: main.Decl.Body}}
			if !l.nestedConsumedParamInactiveTokenV2(call, call.Args[0],
				"Inner?", "value/held.1") {
				t.Fatal("checked inactive heap token was not zeroable")
			}
			if l.nestedConsumedParamInactiveTokenV2(call, call.Args[0],
				"Inner?", "value/held.0") ||
				l.nestedConsumedParamInactiveTokenV2(call, call.Args[0],
					"Inner?", "value/other.1") {
				t.Fatal("wrong heap lane gained zero-token proof")
			}
			bad := *call
			if l.nestedConsumedParamInactiveTokenV2(&bad, call.Args[0],
				"Inner?", "value/held.1") {
				t.Fatal("unrelated call gained source proof")
			}
		})
	}
}

func TestNestedConsumedParamPhysicalEntryTokenLaneV2(t *testing.T) {
	const source = "enum Inner:\n    case empty\n    case held(island, []u8)\n" +
		"func take(value: consume Inner?) -> Int:\n    return 0\n" +
		"func main() -> Int:\n    return 0\n"
	file, err := frontend.ParseFile([]byte(source), "guarded-entry-token.tetra")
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
	prog, err := plir.FromCheckedProgram(checked)
	if err != nil {
		t.Fatal(err)
	}
	var take semantics.CheckedFunc
	var planFn plir.Function
	for _, fn := range checked.Funcs {
		if fn.Name == "take" {
			take = fn
		}
	}
	for _, fn := range prog.Funcs {
		if fn.Name == "take" {
			planFn = fn
		}
	}
	if take.Decl == nil || planFn.Summary == nil {
		t.Fatal("missing checked entry")
	}
	descriptors := map[string]releasecontract.ReleaseDescriptorV1{}
	for _, descriptor := range checked.ReleaseDescriptors {
		descriptors[descriptor.ID] = descriptor
	}
	f := &canonicalReleaseFunction{name: "take", bindings: map[string]canonicalReleaseBinding{},
		tokenLocals: map[string]int{}, dropStateLocals: map[string]int{},
		types: checked.Types, descriptors: descriptors}
	for _, planFnRow := range state.Plan.Functions {
		if planFnRow.Name != "take" {
			continue
		}
		for _, binding := range planFnRow.ReleaseBindings {
			entry, applicable, err := canonicalNestedConsumedParamEntryV2(
				take, planFn, binding, checked.Types, descriptors,
			)
			if err != nil || !applicable {
				t.Fatalf("entry=%+v applicable=%t err=%v", entry, applicable, err)
			}
			storage, slots := canonicalReleaseStorageIsland, 1
			if binding.TypeName != "island" {
				storage, slots = canonicalReleaseStorageAllocation, 2
			}
			root := take.Locals[entry.rootName]
			entryCopy := entry
			row := canonicalReleaseBinding{binding: binding, entry: true,
				localName: strings.TrimPrefix(binding.ValueID, "param:"),
				local:     root.Base + entry.leafOffset, slots: slots, storage: storage,
				guardedParam: &entryCopy}
			if len(binding.Tokens) != 0 {
				row.tokenValueID = binding.Tokens[0].TokenValueID
			}
			f.bindings[binding.ID] = row
		}
	}
	abi, err := deriveLinuxX64OwnerTokenLoweringABI("take", checked.FuncSigs["take"],
		checked.Types, checked.ReleaseDescriptors, "linux-x64", true)
	if err != nil || abi == nil {
		t.Fatalf("physical ABI=%+v err=%v", abi, err)
	}
	shifted := shiftCheckedFuncLocalsForCallABIV3(take, abi, f)
	l := &lowerer{locals: shifted.Locals, types: checked.Types,
		islandSliceOwnerTokens: map[string]int{}}
	if err := f.installLinuxX64EntryMetadataLocals(shifted, abi, l); err != nil {
		t.Fatal(err)
	}
	if err := f.bindNestedConsumedParamEntriesV2(l); err != nil {
		t.Fatal(err)
	}
	root := shifted.Locals["value"]
	if root.Base != physicalSourceValueBaseSlot(abi) {
		t.Fatalf("root base=%d", root.Base)
	}
	for _, binding := range f.bindings {
		if binding.guardedRootLocal != root.Base || len(binding.guardedIRGuards) != 2 {
			t.Fatalf("physical binding=%+v", binding)
		}
		if binding.storage == canonicalReleaseStorageAllocation {
			token, found := f.tokenLocals[binding.tokenValueID]
			if !found || token < root.Base+root.SlotCount ||
				token >= physicalParamSlots(take.ParamSlots, abi) {
				t.Fatalf("heap token lane=%d found=%t root=%+v", token, found, root)
			}
		}
	}
}

func TestNestedConsumedParamHeapCleanupTokenLaneV2(t *testing.T) {
	entry := &canonicalGuardedParamEntryV2{
		rootName: "value", rootType: "Inner?", leafOffset: 2,
	}
	guards := []canonicalReleaseLeafGuard{
		{kind: releasecontract.ReleaseGuardOptionalPresent, valueLocal: 4},
		{kind: releasecontract.ReleaseGuardEnumTagEq, valueLocal: 0, expectedOrdinal: 1},
	}
	binding := canonicalReleaseBinding{
		binding: releasecontract.ReleaseBindingV1{ID: "heap"},
		entry:   true, storage: canonicalReleaseStorageAllocation,
		local: 2, slots: 2, tokenValueID: "token", guardedParam: entry,
		guardedRootLocal: 0, heapResultGuards: guards,
	}
	f := &canonicalReleaseFunction{bindings: map[string]canonicalReleaseBinding{"heap": binding},
		tokenLocals: map[string]int{"token": 5},
		types:       map[string]*semantics.TypeInfo{"Inner?": {SlotCount: 5}}}
	fn := ir.IRFunc{ParamSlots: 6, LocalSlots: 6, Instrs: []ir.IRInstr{
		{Kind: ir.IRLoadLocal, Local: 4}, {Kind: ir.IRJmpIfZero, Label: 7},
		{Kind: ir.IRLoadLocal, Local: 0}, {Kind: ir.IRConstI32, Imm: 1},
		{Kind: ir.IRCmpEqI32}, {Kind: ir.IRJmpIfZero, Label: 7},
		{Kind: ir.IRLoadLocal, Local: 2},
		{Kind: ir.IRDropOwned, ReleasePlan: ir.IRReleasePlanRefV1{BindingID: "heap"}},
		{Kind: ir.IRReleaseAllocation}, {Kind: ir.IRLabel, Label: 7},
		{Kind: ir.IRConstI32, Imm: 0}, {Kind: ir.IRReturn},
	}}
	if !f.guardedConsumedParamCleanupPhysicalV2(fn, 7, binding) {
		t.Fatal("checked heap token lane was rejected")
	}
	wrong := *f
	wrong.tokenLocals = map[string]int{"token": 4}
	if wrong.guardedConsumedParamCleanupPhysicalV2(fn, 7, binding) {
		t.Fatal("root payload or discriminator acquired heap token authority")
	}
	bad := fn
	bad.Instrs = append([]ir.IRInstr{{Kind: ir.IRLoadLocal, Local: 3}}, fn.Instrs...)
	if f.guardedConsumedParamCleanupPhysicalV2(bad, 8, binding) {
		t.Fatal("heap payload read before guards was accepted")
	}
}
