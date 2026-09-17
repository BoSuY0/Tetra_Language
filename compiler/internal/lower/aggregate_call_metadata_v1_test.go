package lower

import (
	"testing"

	"tetra_language/compiler/internal/allocplan"
	"tetra_language/compiler/internal/callabi"
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/plir"
	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/semantics"
)

func compositeForwardingFixtureV1(t *testing.T) (
	*lowerer, *frontend.CallExpr, *linuxX64OwnerTokenLoweringABI,
) {
	t.Helper()
	derived := pairReleaseDescriptors(t)
	binding := pairReleaseBinding(derived.Root.DescriptorID)
	binding.FunctionID, binding.ValueID, binding.BirthID =
		"forward", "param:value", "entry:param:value"
	checked := compositeEntryCheckedFunc()
	checked.Name = "forward"
	checked.ParamSlots, checked.LocalSlots = 4, 4
	checked.Locals = map[string]semantics.LocalInfo{
		"value": {Base: 0, SlotCount: 4, TypeName: "Pair"},
	}
	call := &frontend.CallExpr{
		Name: "dispose", Args: []frontend.Expr{&frontend.IdentExpr{Name: "value"}},
	}
	release := allocplan.ReleasePlanV1{
		ID: "release:forward:consume", ActionID: "op:call", ActionSource: releaseSource(call.At),
		Role: plir.ReleaseUseConsume, BindingID: binding.ID, DescriptorID: binding.DescriptorID,
		EarlyReleaseSafe: true, DropFlags: binding.DropFlags,
		Tokens: []allocplan.ReleaseTokenPlanV1{
			{LeafPath: "second", TokenValueID: "token.second"},
			{LeafPath: "first", TokenValueID: "token.first"},
		},
	}
	for _, descriptor := range derived.Pool.Descriptors {
		if descriptor.ID == derived.Root.DescriptorID {
			release.DescriptorAction = descriptor.Action
		}
	}
	f, err := buildCanonicalReleaseFunction(checked, plir.Function{
		Name: "forward", ReleaseBindings: []releasecontract.ReleaseBindingV1{binding},
		Ops: []plir.Operation{{ID: "op:call", Kind: plir.OpCall, CallTarget: "dispose"}},
	}, allocplan.FunctionPlan{
		Name: "forward", ReleaseBindings: []releasecontract.ReleaseBindingV1{binding},
		Releases: []allocplan.ReleasePlanV1{release},
	}, &allocplan.Plan{ReleaseDescriptorPool: derived.Pool}, pairReleaseTypes())
	if err != nil {
		t.Fatal(err)
	}
	sig := semantics.FuncSig{
		ParamTypes: []string{"Pair"}, ParamOwnership: []string{"consume"},
		ParamReleaseDescriptors: []*releasecontract.ReleaseDescriptorRefV1{derived.Root},
		ParamSlots:              4, ReturnType: "Int", ReturnSlots: 1,
	}
	abi, err := deriveLinuxX64OwnerTokenLoweringABI("dispose", sig, pairReleaseTypes(),
		derived.Pool.Descriptors, "linux-x64", true)
	if err != nil {
		t.Fatal(err)
	}
	l := &lowerer{
		canonicalRelease: f, funcs: map[string]semantics.FuncSig{"dispose": sig},
		localSlots: abi.contract.PhysicalParamSlots, islandSliceOwnerTokens: map[string]int{},
		policyFailLabel: -1, types: pairReleaseTypes(), locals: checked.Locals,
		releaseDescriptors: derived.Pool.Descriptors, target: "linux-x64",
		physicalOwnerTokenEnabled: true,
	}
	if err := l.installLinuxX64ParamOwnerTokens(checked, abi, f); err != nil {
		t.Fatal(err)
	}
	if err := f.installTokenLocals(l); err != nil {
		t.Fatal(err)
	}
	return l, call, abi
}

func compositeForwardingIRV1(t *testing.T) (*canonicalReleaseFunction, ir.IRFunc) {
	t.Helper()
	l, call, abi := compositeForwardingFixtureV1(t)
	if slots, err := l.lowerExpr(call); err != nil || slots != 1 {
		t.Fatalf("real call expression lowering: slots=%d error=%v", slots, err)
	}
	l.emit(ir.IRInstr{Kind: ir.IRReturn})
	return l.canonicalRelease, ir.IRFunc{
		Name: "forward", ParamSlots: abi.contract.PhysicalParamSlots, ReturnSlots: 1,
		LocalSlots: l.localSlots, OwnedParams: l.canonicalRelease.appendOwnedParams(nil),
		Instrs: l.instrs,
	}
}

func TestAggregateCallMetadataForwardsLeafTokensAndDropState(t *testing.T) {
	f, fn := compositeForwardingIRV1(t)
	if err := f.validateIR(fn); err != nil {
		t.Fatal(err)
	}
	if err := VerifyFunc(fn); err != nil {
		t.Fatal(err)
	}
	// Data slots are followed by exactly the incoming two authority lanes and
	// the live state word. No new allocation authority or all-live mask is made.
	for index := 0; index < 7; index++ {
		if fn.Instrs[index].Kind != ir.IRLoadLocal || fn.Instrs[index].Local != index {
			t.Fatalf("physical input %d was not forwarded from its exact entry slot", index)
		}
	}
}

func TestAggregateCallMetadataRejectsChangedNativeInputs(t *testing.T) {
	for _, kind := range []string{"token", "state", "constant", "callee", "slots", "missing"} {
		t.Run(kind, func(t *testing.T) {
			f, fn := compositeForwardingIRV1(t)
			switch kind {
			case "token":
				fn.Instrs[4].Local = 5
			case "state":
				fn.Instrs[6].Local = 4
			case "constant":
				fn.Instrs[6] = ir.IRInstr{Kind: ir.IRConstI32, Imm: 3}
			case "callee":
				fn.Instrs[7].Name = "other"
			case "slots":
				fn.Instrs[7].ArgSlots--
			case "missing":
				fn.Instrs = append(fn.Instrs[:6], fn.Instrs[7:]...)
			}
			if err := f.validateIR(fn); err == nil {
				t.Fatal("modified composite call metadata was accepted")
			}
		})
	}
}

func TestAggregateCallMetadataRejectsUnprovenInputsBeforeEmission(t *testing.T) {
	for _, kind := range []string{
		"token", "state", "argument", "descriptor", "lane", "repeat", "bit_order",
	} {
		t.Run(kind, func(t *testing.T) {
			l, call, abi := compositeForwardingFixtureV1(t)
			switch kind {
			case "token":
				delete(l.canonicalRelease.tokenLocals, "token.first")
			case "state":
				delete(l.canonicalRelease.dropStateLocals, "drop-state:param:0:0")
			case "bit_order":
				for id, binding := range l.canonicalRelease.bindings {
					binding.binding.DropFlags[0].BitIndex = 1
					binding.binding.DropFlags[1].BitIndex = 0
					l.canonicalRelease.bindings[id] = binding
				}
			case "argument":
				call.Args[0] = &frontend.IdentExpr{Name: "other"}
			case "descriptor":
				sig := l.funcs[call.Name]
				sig.ParamReleaseDescriptors = nil
				l.funcs[call.Name] = sig
			case "lane":
				abi.contract.ParamTokenSlots[1] = abi.contract.ParamTokenSlots[0]
			case "repeat":
				if err := l.emitLinuxX64CallOwnerTokens(call, abi); err != nil {
					t.Fatal(err)
				}
			}
			before := len(l.instrs)
			if err := l.emitLinuxX64CallOwnerTokens(call, abi); err == nil {
				t.Fatal("unproven metadata was accepted")
			}
			if len(l.instrs) != before {
				t.Fatal("rejected call partially emitted metadata")
			}
		})
	}
}

func TestAggregateCallMetadataMatchesInoutLaneSite(t *testing.T) {
	for _, wrongSite := range []bool{false, true} {
		l, call, _ := compositeForwardingFixtureV1(t)
		sig := l.funcs[call.Name]
		sig.ParamOwnership = []string{"inout"}
		l.funcs[call.Name] = sig
		abi, err := deriveLinuxX64OwnerTokenLoweringABI(call.Name, sig, pairReleaseTypes(),
			l.releaseDescriptors, "linux-x64", true)
		if err != nil {
			t.Fatal(err)
		}
		if wrongSite {
			abi.contract.ParamTokenSlots[0].Lane.Site = callabi.OwnerTokenLaneSiteParamV1
		}
		before := len(l.instrs)
		err = l.emitLinuxX64CallOwnerTokens(call, abi)
		if wrongSite {
			if err == nil || len(l.instrs) != before {
				t.Fatal("wrong inout lane site was accepted or partially emitted")
			}
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		plans := l.canonicalRelease.consumeBySource[releaseSource(call.At)]
		ref := releasePlanIRRef(plans[0])
		l.emit(ir.IRInstr{Kind: ir.IRCall, Name: call.Name,
			ArgSlots: abi.contract.PhysicalParamSlots, RetSlots: abi.contract.ResultSlotCount,
			ReleaseConsumePlan: ref})
		fn := ir.IRFunc{Instrs: l.instrs}
		if !l.canonicalRelease.validCompositeCallMetadataV1(fn, len(fn.Instrs)-1, ref.PlanID) {
			t.Fatal("inout metadata did not retain its exact incoming authority loads")
		}
	}
}
