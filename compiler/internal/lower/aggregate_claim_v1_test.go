package lower

import (
	"fmt"
	"runtime"
	"testing"

	"tetra_language/compiler/internal/allocplan"
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/plir"
	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/semantics"
)

func aggregateClaimFixtureV1(t *testing.T) (*lowerer, *frontend.CallExpr, plir.Function) {
	t.Helper()
	derived := pairReleaseDescriptors(t)
	types := pairReleaseTypes()
	types["[]u8"] = &semantics.TypeInfo{Name: "[]u8", Kind: semantics.TypeSlice, SlotCount: 2}
	var leafID string
	actions := map[string]releasecontract.ReleaseActionV1{}
	for _, descriptor := range derived.Pool.Descriptors {
		actions[descriptor.ID] = descriptor.Action
		if descriptor.Action.Kind == releasecontract.ReleaseActionAllocation {
			leafID = descriptor.ID
		}
	}
	var bindings []releasecontract.ReleaseBindingV1
	for _, name := range []string{"first", "second"} {
		bindings = append(bindings, releasecontract.ReleaseBindingV1{
			ID: "binding:combine:" + name, FunctionID: "combine", ValueID: "param:" + name,
			BirthID: "entry:param:" + name, TypeName: "[]u8", DescriptorID: leafID,
			Tokens: []releasecontract.ReleaseTokenBindingV1{{TokenValueID: "source." + name,
				Allocation: releasecontract.ReleaseAllocationRefV1{
					Kind: releasecontract.ReleaseAllocationInherited,
				}}},
		})
	}
	target := pairReleaseBinding(derived.Root.DescriptorID)
	target.ID, target.FunctionID = "binding:combine:pair", "combine"
	target.ValueID, target.BirthID = "local:pair", "claim:output:0"
	for index := range target.Tokens {
		target.Tokens[index].TokenOrdinal = uint32(index)
		target.Tokens[index].Allocation.Kind = releasecontract.ReleaseAllocationInherited
	}
	for index := range target.DropFlags {
		flag := &target.DropFlags[index]
		flag.Mode, flag.StateValueID = releasecontract.ReleaseDropFlagAlwaysSet, ""
		flag.WordIndex, flag.BitIndex = 0, 0
	}
	bindings = append(bindings, target)
	rows := []plir.ReleaseAggregateTransferV1{
		{TargetLeafPath: "second", SourceBindingID: bindings[1].ID,
			SourceTokenValueID: "source.second"},
		{TargetLeafPath: "first", SourceBindingID: bindings[0].ID,
			SourceTokenValueID: "source.first"},
	}
	claim := plir.Operation{
		ID: "claim", Kind: plir.OpAggregate, Inputs: []string{"param:second", "param:first"},
		Outputs: []string{"local:pair"}, AggregateOrigin: "constructor", AggregateTransfers: rows,
	}
	call := &frontend.CallExpr{
		At:   frontend.Position{File: "fixture", Line: 8, Col: 4},
		Name: "dispose", Args: []frontend.Expr{&frontend.IdentExpr{Name: "pair"}},
	}
	var releases []allocplan.ReleasePlanV1
	addPlan := func(
		binding releasecontract.ReleaseBindingV1, role plir.ReleaseUseRole, action string,
	) {
		plan := allocplan.ReleasePlanV1{
			ID: "release:" + binding.ID + ":" + string(role), ActionID: action,
			ActionSource: releaseSource(call.At), Role: role, BindingID: binding.ID,
			DescriptorID: binding.DescriptorID, DescriptorAction: actions[binding.DescriptorID],
			EarlyReleaseSafe: true, DropFlags: binding.DropFlags,
		}
		if action == "claim" {
			// PLIR claims use the argument position; the call has its own source.
			plan.ActionSource = releaseSource(frontend.Position{File: "fixture", Line: 8, Col: 12})
		}
		for _, token := range binding.Tokens {
			plan.Tokens = append(plan.Tokens, allocplan.ReleaseTokenPlanV1{
				LeafPath: token.LeafPath, TokenValueID: token.TokenValueID,
			})
		}
		releases = append(releases, plan)
		if action == "claim" {
			claim.ReleaseUses = append(claim.ReleaseUses, plir.ReleaseUseV1{
				Role: role, BindingID: binding.ID, DescriptorID: binding.DescriptorID,
			})
		}
	}
	addPlan(bindings[1], plir.ReleaseUseTransfer, "claim")
	addPlan(bindings[0], plir.ReleaseUseTransfer, "claim")
	addPlan(target, plir.ReleaseUseProduce, "claim")
	addPlan(target, plir.ReleaseUseConsume, "consume")
	prog := plir.Function{Name: "combine", ReleaseBindings: bindings, Ops: []plir.Operation{
		{ID: "constructor", Kind: plir.OpAggregate, Inputs: []string{"first", "second"},
			Outputs:              []string{"pair"},
			AggregateConstructor: []plir.ReleaseAggregateTransferV1{rows[1], rows[0]}},
		claim, {ID: "consume", Kind: plir.OpCall, CallTarget: "dispose"},
	}}
	checked := semantics.CheckedFunc{
		Name: "combine", ParamSlots: 4, LocalSlots: 8,
		Decl: &frontend.FuncDecl{Name: "combine", Params: []frontend.ParamDecl{
			{Name: "first", Ownership: "consume"}, {Name: "second", Ownership: "consume"},
		}}, Locals: map[string]semantics.LocalInfo{
			"first":  {Base: 0, SlotCount: 2, TypeName: "[]u8"},
			"second": {Base: 2, SlotCount: 2, TypeName: "[]u8"},
			"pair":   {Base: 4, SlotCount: 4, TypeName: "Pair"},
		},
	}
	f, err := buildCanonicalReleaseFunction(checked, prog, allocplan.FunctionPlan{
		Name: "combine", ReleaseBindings: bindings, Releases: releases,
	}, &allocplan.Plan{ReleaseDescriptorPool: derived.Pool}, types)
	if err != nil {
		t.Fatal(err)
	}
	leafRef := &releasecontract.ReleaseDescriptorRefV1{
		Kind: releasecontract.DescriptorRefConcrete, DescriptorID: leafID,
	}
	entrySig := semantics.FuncSig{
		ParamTypes: []string{"[]u8", "[]u8"}, ParamOwnership: []string{"consume", "consume"},
		ParamReleaseDescriptors: []*releasecontract.ReleaseDescriptorRefV1{leafRef, leafRef},
		ParamSlots:              4, ReturnType: "Int", ReturnSlots: 1,
	}
	abi, err := deriveLinuxX64OwnerTokenLoweringABI("combine", entrySig, types,
		derived.Pool.Descriptors, "linux-x64", true)
	if err != nil {
		t.Fatal(err)
	}
	checked = shiftCheckedFuncLocalsForHiddenOwnerTokens(checked, abi.contract.PhysicalParamSlots-4)
	l := &lowerer{
		canonicalRelease: f, types: types, locals: checked.Locals,
		localSlots: checked.LocalSlots, releaseDescriptors: derived.Pool.Descriptors,
		target: "linux-x64", physicalOwnerTokenEnabled: true, policyFailLabel: -1,
		islandSliceOwnerTokens: map[string]int{}, funcs: map[string]semantics.FuncSig{
			"dispose": {
				ParamTypes: []string{"Pair"}, ParamOwnership: []string{"consume"},
				ParamReleaseDescriptors: []*releasecontract.ReleaseDescriptorRefV1{derived.Root},
				ParamSlots:              4, ReturnType: "Int", ReturnSlots: 1,
			},
		},
	}
	if err := l.installLinuxX64ParamOwnerTokens(checked, abi, f); err != nil {
		t.Fatal(err)
	}
	if err := f.installTokenLocals(l); err != nil {
		t.Fatal(err)
	}
	if f.bindings[target.ID].local != l.locals["pair"].Base {
		t.Fatal("aggregate binding did not move past hidden parameter token slots")
	}
	return l, call, prog
}

func aggregateClaimIRV1(t *testing.T) (*canonicalReleaseFunction, ir.IRFunc) {
	t.Helper()
	l, call, _ := aggregateClaimFixtureV1(t)
	constructor := &frontend.StructLitExpr{Type: frontend.TypeRef{Name: "Pair"},
		Fields: []frontend.StructFieldInit{
			{Name: "first", Value: &frontend.IdentExpr{Name: "first"}},
			{Name: "second", Value: &frontend.IdentExpr{Name: "second"}},
		}}
	if slots, err := l.lowerExpr(constructor); err != nil || slots != 4 {
		t.Fatalf("constructor lowering: slots=%d error=%v", slots, err)
	}
	for slot := 3; slot >= 0; slot-- {
		l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: l.locals["pair"].Base + slot})
	}
	if _, err := l.lowerExpr(call); err != nil {
		t.Fatal(err)
	}
	l.emit(ir.IRInstr{Kind: ir.IRReturn})
	return l.canonicalRelease, ir.IRFunc{
		Name: "combine", ParamSlots: 6, LocalSlots: l.localSlots, ReturnSlots: 1,
		OwnedParams: l.canonicalRelease.appendOwnedParams(nil), Instrs: l.instrs,
	}
}

func TestAggregateClaimMaterializesRealSourceTokenMoves(t *testing.T) {
	f, fn := aggregateClaimIRV1(t)
	if err := f.validateIR(fn); err != nil {
		t.Fatal(err)
	}
	if err := VerifyFunc(fn); err != nil {
		t.Fatal(err)
	}
}

func TestAggregateClaimRejectsOverlappingNativeTokenLocals(t *testing.T) {
	for _, kind := range []string{"sources", "targets", "cross_source"} {
		t.Run(kind, func(t *testing.T) {
			l, call, _ := aggregateClaimFixtureV1(t)
			f := l.canonicalRelease
			claim := f.aggregateClaimsV1["binding:combine:pair"]
			switch kind {
			case "sources":
				f.tokenLocals[claim.sources[0]] = f.tokenLocals[claim.sources[1]]
			case "targets":
				f.tokenLocals[claim.targets[0]] = f.tokenLocals[claim.targets[1]]
			case "cross_source":
				f.tokenLocals[claim.targets[0]] = f.tokenLocals[claim.sources[1]]
			}
			if _, err := f.aggregateClaimInputsV1("binding:combine:pair", call.At); err == nil {
				t.Fatal("overlapping native token locals were accepted")
			}
			if len(l.instrs) != 0 || len(claim.inputs) != 0 {
				t.Fatal("rejected claim emitted partial ownership operations")
			}
		})
	}
}

func TestAggregateClaimNativePreparationRechecksConstructorOrigin(t *testing.T) {
	l, _, prog := aggregateClaimFixtureV1(t)
	prog.Ops[1].AggregateOrigin = "forged"
	var descriptors []releasecontract.ReleaseDescriptorV1
	for _, descriptor := range l.canonicalRelease.descriptors {
		descriptors = append(descriptors, descriptor)
	}
	pool, err := releasecontract.FinalizeReleaseDescriptorPoolV1(descriptors)
	if err != nil {
		t.Fatal(err)
	}
	if err := l.canonicalRelease.prepareAggregateClaimsV1(prog, pool); err == nil {
		t.Fatal("native preparation ignored forged constructor provenance")
	}
}

func TestAggregateClaimRejectsChangedNativeMoves(t *testing.T) {
	for _, kind := range []string{"source", "target", "produce", "duplicate", "after_call"} {
		t.Run(kind, func(t *testing.T) {
			f, fn := aggregateClaimIRV1(t)
			start := -1
			for index, instr := range fn.Instrs {
				if instr.ReleaseTransferPlan.PlanID != "" {
					start = index
					break
				}
			}
			if start < 0 {
				t.Fatal("missing native claim")
			}
			switch kind {
			case "source":
				fn.Instrs[start].Local = 0
			case "target":
				fn.Instrs[start+1].Local++
			case "produce":
				fn.Instrs[start+3].ReleaseProducePlan = ir.IRReleasePlanRefV1{}
			case "duplicate":
				fn.Instrs = append(fn.Instrs, fn.Instrs[start:start+4]...)
			case "after_call":
				moved := append([]ir.IRInstr(nil), fn.Instrs[start:start+4]...)
				fn.Instrs = append(fn.Instrs[:start], fn.Instrs[start+4:]...)
				fn.Instrs = append(fn.Instrs, moved...)
			}
			if err := f.validateIR(fn); err == nil {
				t.Fatal("changed native ownership claim was accepted")
			}
		})
	}
}

func TestAggregateClaimNativePreservesDataAndAllocationAuthority(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("native constructor claim requires linux/amd64")
	}
	f, combine := aggregateClaimIRV1(t)
	if err := f.validateIR(combine); err != nil {
		t.Fatal(err)
	}
	for selected := 0; selected < 7; selected++ {
		t.Run(fmt.Sprint(selected), func(t *testing.T) {
			main := ir.IRFunc{Name: "main", ReturnSlots: 1}
			for input := 0; input < 6; input++ {
				main.Instrs = append(main.Instrs, aggregateWideSentinelV1(input, 0)...)
			}
			main.Instrs = append(main.Instrs,
				ir.IRInstr{Kind: ir.IRCall, Name: "combine", ArgSlots: 6, RetSlots: 1},
				ir.IRInstr{Kind: ir.IRReturn})
			expected := uint64(0x8123456789abcdef) + uint64(selected)
			if selected == 4 {
				expected = 3 // The canonical state lane precedes authority lanes.
			} else if selected > 4 {
				expected--
			}
			dispose := ir.IRFunc{Name: "dispose", ParamSlots: 7, LocalSlots: 7, ReturnSlots: 1,
				Instrs: []ir.IRInstr{
					{Kind: ir.IRLoadLocal, Local: selected}, {Kind: ir.IRConstU64, ImmU64: expected},
					{Kind: ir.IRCmpEqI64}, {Kind: ir.IRReturn},
				}}
			assertNativeAggregateProbeV1(t, []ir.IRFunc{main, combine, dispose})
		})
	}
}
