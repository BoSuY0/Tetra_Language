package validation

import (
	"slices"
	"strings"
	"testing"

	"tetra_language/compiler/internal/allocplan"
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/plir"
	"tetra_language/compiler/internal/releasecontract"
)

// The unit fixture supplies an exact plan/reference table. It exercises
// physical lifetime inference, not checked-source or canonical-plan admission.
func conditionalIslandFixtureRefV2(
	c islandCallLifetimesV2, function, binding, role, action string, line int,
) ir.IRReleasePlanRefV1 {
	fn := c.plans[function]
	id := function + ":" + binding
	found := false
	for _, prior := range fn.ReleaseBindings {
		found = found || prior.ID == id
	}
	if !found {
		fn.ReleaseBindings = append(fn.ReleaseBindings, releasecontract.ReleaseBindingV1{
			ID: id, Digest: id + ":digest", TypeName: "island", DescriptorID: "island-descriptor",
		})
	}
	pos := frontend.Position{File: "conditional.tetra", Line: line, Col: 1}
	ref := ir.IRReleasePlanRefV1{
		PlanID: id + ":" + action, PlanDigest: id + ":" + action + ":digest",
		ActionID: action, ActionSource: frontend.FormatPos(pos), Role: role,
		BindingID: id, BindingDigest: id + ":digest", DescriptorID: "island-descriptor",
		DescriptorAction: string(releasecontract.ReleaseActionIsland), EarlyReleaseSafe: true,
	}
	fn.Releases = append(fn.Releases, allocplan.ReleasePlanV1{
		ID: ref.PlanID, Digest: ref.PlanDigest, FunctionID: function,
		ActionID: action, ActionSource: ref.ActionSource, Role: plir.ReleaseUseRole(role),
		BindingID: id, BindingDigest: ref.BindingDigest, DescriptorID: ref.DescriptorID,
		DescriptorAction: releasecontract.ReleaseActionV1{Kind: releasecontract.ReleaseActionIsland},
		EarlyReleaseSafe: true,
	})
	c.plans[function] = fn
	return ref
}

func conditionalIslandFixtureV2(kind string) (islandCallLifetimesV2, ir.IRFunc) {
	c := islandCallLifetimesV2{
		functions: map[string]ir.IRFunc{}, plans: map[string]allocplan.FunctionPlan{},
		guarded: newIslandConditionalLifetimesV2(),
	}
	pos := func(line int) frontend.Position {
		return frontend.Position{File: "conditional.tetra", Line: line, Col: 1}
	}
	producer := ir.IRFunc{Name: "producer", ParamSlots: 1, LocalSlots: 2, ReturnSlots: 2,
		NativeIslandCapabilityV2: true, RequiresContractDigest: true, ContractDigest: "contract",
		CallABIDigest: "physical", LogicalCallABIDigest: "logical"}
	shape := ir.IRIslandResultPlanV2{Slot: 1, Guards: []ir.IRIslandResultGuardV2{{
		Slot: 0, Kind: ir.IRIslandResultEnumTagEqV2, ExpectedOrdinal: 1,
	}}}
	if kind == "optional" {
		shape.Slot = 0
		shape.Guards = []ir.IRIslandResultGuardV2{{Slot: 1, Kind: ir.IRIslandResultOptionalPresentV2}}
	}
	if kind == "nested" {
		producer.ReturnSlots = 3
		shape.Guards = append(shape.Guards,
			ir.IRIslandResultGuardV2{Slot: 2, Kind: ir.IRIslandResultOptionalPresentV2})
	}
	if kind == "throwing" {
		producer.ReturnSlots = 3
		shape.StatusSlot = 2
	}
	born := conditionalIslandFixtureRefV2(c, "producer", "a", "produce", "new-a", 1)
	transfer := conditionalIslandFixtureRefV2(c, "producer", "a", "transfer", "return-a", 2)
	producer.Instrs = []ir.IRInstr{
		{Kind: ir.IRLoadLocal, Local: 0}, {Kind: ir.IRJmpIfZero, Label: 100},
		{Kind: ir.IRConstI32, Imm: 64}, {Kind: ir.IRIslandNew, Pos: pos(1), ReleasePlan: born},
		{Kind: ir.IRStoreLocal, Local: 1},
	}
	if kind == "optional" {
		producer.Instrs = append(producer.Instrs,
			ir.IRInstr{Kind: ir.IRLoadLocal, Local: 1}, ir.IRInstr{Kind: ir.IRConstI32, Imm: 1})
	} else {
		producer.Instrs = append(producer.Instrs,
			ir.IRInstr{Kind: ir.IRConstI32, Imm: 1}, ir.IRInstr{Kind: ir.IRLoadLocal, Local: 1})
	}
	if kind == "nested" || kind == "throwing" {
		value := int32(1)
		if kind == "throwing" {
			value = 0
		}
		producer.Instrs = append(producer.Instrs, ir.IRInstr{Kind: ir.IRConstI32, Imm: value})
	}
	returned := ir.CloneIslandResultPlansV2([]ir.IRIslandResultPlanV2{shape})
	returned[0].Plan = transfer
	producer.Instrs = append(producer.Instrs,
		ir.IRInstr{Kind: ir.IRReturn, Pos: pos(2), ReleaseTransferPlan: transfer,
			IslandResultPlansV2: returned}, ir.IRInstr{Kind: ir.IRLabel, Label: 100})
	if kind == "cases" {
		born = conditionalIslandFixtureRefV2(c, "producer", "b", "produce", "new-b", 3)
		transfer = conditionalIslandFixtureRefV2(c, "producer", "b", "transfer", "return-b", 4)
		returned = ir.CloneIslandResultPlansV2(returned)
		returned[0].Plan, returned[0].Guards[0].ExpectedOrdinal = transfer, 2
		producer.Instrs = append(producer.Instrs,
			ir.IRInstr{Kind: ir.IRConstI32, Imm: 128},
			ir.IRInstr{Kind: ir.IRIslandNew, Pos: pos(3), ReleasePlan: born},
			ir.IRInstr{Kind: ir.IRStoreLocal, Local: 1},
			ir.IRInstr{Kind: ir.IRConstI32, Imm: 2}, ir.IRInstr{Kind: ir.IRLoadLocal, Local: 1},
			ir.IRInstr{Kind: ir.IRReturn, Pos: pos(4), ReleaseTransferPlan: transfer,
				IslandResultPlansV2: returned})
	} else {
		a, b := int32(0), int32(7)
		if kind == "optional" {
			a, b = b, a
		}
		if kind == "throwing" {
			b = 0
		}
		producer.Instrs = append(producer.Instrs,
			ir.IRInstr{Kind: ir.IRConstI32, Imm: a}, ir.IRInstr{Kind: ir.IRConstI32, Imm: b})
		if kind == "nested" {
			// The outer case is absent. Its inner tag is deliberately unknown.
			producer.Instrs = append(producer.Instrs, ir.IRInstr{Kind: ir.IRLoadLocal, Local: 0})
		}
		if kind == "throwing" {
			producer.Instrs = append(producer.Instrs, ir.IRInstr{Kind: ir.IRConstI32, Imm: 1})
		}
		producer.Instrs = append(producer.Instrs, ir.IRInstr{Kind: ir.IRReturn, Pos: pos(4)})
	}
	c.functions[producer.Name] = producer
	caller := ir.IRFunc{Name: "caller", LocalSlots: producer.ReturnSlots + 1,
		ReturnSlots: 1, NativeIslandCapabilityV2: true}
	produce := conditionalIslandFixtureRefV2(c, "caller", "a", "produce", "call", 5)
	results := ir.CloneIslandResultPlansV2([]ir.IRIslandResultPlanV2{shape})
	results[0].Plan = produce
	if kind == "cases" {
		second := ir.CloneIslandResultPlansV2(results)[0]
		second.Plan = conditionalIslandFixtureRefV2(c, "caller", "b", "produce", "call", 5)
		second.Guards[0].ExpectedOrdinal = 2
		results = append(results, second)
	}
	caller.Instrs = []ir.IRInstr{{Kind: ir.IRCall, Name: "producer", ArgSlots: 1,
		RetSlots: producer.ReturnSlots, CallABIDigest: "physical", LogicalCallABIDigest: "logical",
		Pos: pos(5), ReleaseProducePlan: produce, IslandResultPlansV2: results}}
	for slot := producer.ReturnSlots - 1; slot >= 0; slot-- {
		caller.Instrs = append(caller.Instrs, ir.IRInstr{Kind: ir.IRStoreLocal, Local: 1 + slot})
	}
	if kind == "throwing" {
		caller.Instrs = append(caller.Instrs,
			ir.IRInstr{Kind: ir.IRLoadLocal, Local: 3}, ir.IRInstr{Kind: ir.IRJmpIfZero, Label: 50},
			ir.IRInstr{Kind: ir.IRConstI32}, ir.IRInstr{Kind: ir.IRReturn},
			ir.IRInstr{Kind: ir.IRLabel, Label: 50})
	}
	for i, result := range results {
		for _, guard := range result.Guards {
			caller.Instrs = append(caller.Instrs, ir.IRInstr{Kind: ir.IRLoadLocal, Local: 1 + guard.Slot})
			if guard.Kind == ir.IRIslandResultEnumTagEqV2 {
				caller.Instrs = append(caller.Instrs,
					ir.IRInstr{Kind: ir.IRConstI32, Imm: guard.ExpectedOrdinal},
					ir.IRInstr{Kind: ir.IRCmpEqI32})
			}
			caller.Instrs = append(caller.Instrs, ir.IRInstr{Kind: ir.IRJmpIfZero, Label: 200 + i})
		}
		binding := "a"
		if i == 1 {
			binding = "b"
		}
		drop := conditionalIslandFixtureRefV2(c, "caller", binding, "drop", "drop-"+binding, 6+i)
		caller.Instrs = append(caller.Instrs,
			ir.IRInstr{Kind: ir.IRLoadLocal, Local: 1 + result.Slot},
			ir.IRInstr{Kind: ir.IRIslandFree, Pos: pos(6 + i), ReleasePlan: drop},
			ir.IRInstr{Kind: ir.IRLabel, Label: 200 + i})
	}
	caller.Instrs = append(caller.Instrs,
		ir.IRInstr{Kind: ir.IRConstI32}, ir.IRInstr{Kind: ir.IRReturn})
	c.functions[caller.Name] = caller
	return c, caller
}

func walkConditionalIslandCallerV2(c islandCallLifetimesV2, fn ir.IRFunc) error {
	labels := map[int]int{}
	for i, instr := range fn.Instrs {
		if instr.Kind == ir.IRLabel {
			labels[instr.Label] = i
		}
	}
	work := []islandLifetimeState{{stack: []string{islandI32ConstTag(1)},
		locals: make([]string, fn.LocalSlots), freed: map[string]bool{}}}
	seen := map[string]bool{}
	for len(work) != 0 {
		cur := work[len(work)-1]
		work = work[:len(work)-1]
		key := islandLifetimeStateKey(cur)
		if seen[key] {
			continue
		}
		seen[key] = true
		next, err := stepExplicitIslandLifetimeState(fn, cur, labels, nil, nil, c)
		if err != nil {
			return err
		}
		work = append(work, next...)
	}
	return nil
}

func TestConditionalIslandPhysicalOutcomesV2(t *testing.T) {
	for _, kind := range []string{"enum", "optional", "nested", "cases", "throwing"} {
		t.Run(kind, func(t *testing.T) {
			c, caller := conditionalIslandFixtureV2(kind)
			outcomes, handled, err := c.applyConditionalIslandCallV2(caller, 0,
				[]string{islandI32ConstTag(1)}, nil, nil, map[string]bool{})
			if err != nil || !handled || len(outcomes) != 2 {
				t.Fatalf("physical outcomes = %d, handled=%t, err=%v", len(outcomes), handled, err)
			}
			if err := walkConditionalIslandCallerV2(c, caller); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestConditionalIslandZeroOrdinalIsAnOwnedCaseV2(t *testing.T) {
	c, caller := conditionalIslandFixtureV2("enum")
	producer := c.functions["producer"]
	producer.Instrs[5].Imm = 0
	producer.Instrs[7].IslandResultPlansV2[0].Guards[0].ExpectedOrdinal = 0
	producer.Instrs[len(producer.Instrs)-3].Imm = 9
	c.functions["producer"] = producer
	caller.Instrs[0].IslandResultPlansV2[0].Guards[0].ExpectedOrdinal = 0
	for i, instr := range caller.Instrs {
		if instr.Kind == ir.IRConstI32 && instr.Imm == 1 {
			caller.Instrs[i].Imm = 0
		}
	}
	if err := walkConditionalIslandCallerV2(c, caller); err != nil {
		t.Fatal(err)
	}
}

func TestConditionalIslandMetadataCannotSkipLifetimeValidationV2(t *testing.T) {
	fn := ir.IRFunc{Name: "forged", ReturnSlots: 2, NativeIslandCapabilityV2: true,
		Instrs: []ir.IRInstr{{Kind: ir.IRConstI32, Imm: 1}, {Kind: ir.IRConstI32, Imm: 7},
			{Kind: ir.IRReturn, IslandResultPlansV2: []ir.IRIslandResultPlanV2{{Slot: 1,
				Guards: []ir.IRIslandResultGuardV2{{Slot: 0,
					Kind: ir.IRIslandResultEnumTagEqV2, ExpectedOrdinal: 1}}}}}}}
	program := &ir.IRProgram{Funcs: []ir.IRFunc{fn}}
	if !hasNativeIslandAuthorityV2(program) {
		t.Fatal("result metadata did not request lifetime validation")
	}
	err := validateExplicitIslandLifetimes(&allocplan.Plan{}, program, program, nil)
	if err == nil || !strings.Contains(err.Error(), "invalid return authority") {
		t.Fatalf("unbound result metadata = %v", err)
	}
}

func TestConditionalIslandInactiveOutcomeDoesNotReviveOwnerV2(t *testing.T) {
	for _, kind := range []string{"enum", "throwing", "cases"} {
		t.Run(kind, func(t *testing.T) {
			c, caller := conditionalIslandFixtureV2(kind)
			tag := islandBoundResultTagV2(caller.Name, 0, caller.Instrs[0].IslandResultPlansV2[0])
			outcomes, _, err := c.applyConditionalIslandCallV2(caller, 0, nil, nil, nil,
				map[string]bool{tag: true})
			if err != nil {
				t.Fatal(err)
			}
			active, inactive := 0, 0
			for _, outcome := range outcomes {
				if firstExplicitIslandHandleTag(outcome.tags) == tag {
					active++
					if outcome.freed[tag] {
						t.Fatal("active result did not establish its new lifetime")
					}
				} else {
					inactive++
					if !outcome.freed[tag] {
						t.Fatal("inactive result revived a previous lifetime at this call site")
					}
				}
			}
			if active != 1 || inactive != 1 {
				t.Fatalf("active=%d inactive=%d", active, inactive)
			}
		})
	}
}

func TestConditionalIslandRejectsUnprovedOutcomesV2(t *testing.T) {
	for _, mutation := range []string{
		"caller-guard", "caller-binding", "call-abi", "missing-return", "unknown-tag",
		"inactive-owner", "forged-owner", "freed-owner", "local-address", "fallthrough", "recursive",
		"empty-enabled",
	} {
		t.Run(mutation, func(t *testing.T) {
			c, caller := conditionalIslandFixtureV2("enum")
			producer := c.functions["producer"]
			switch mutation {
			case "caller-guard":
				caller.Instrs[0].IslandResultPlansV2[0].Guards[0].ExpectedOrdinal++
			case "caller-binding":
				caller.Instrs[0].IslandResultPlansV2[0].Plan.BindingID += "wrong"
			case "call-abi":
				caller.Instrs[0].CallABIDigest += "wrong"
			case "missing-return":
				producer.Instrs[7].IslandResultPlansV2 = nil
			case "unknown-tag":
				producer.Instrs[5] = ir.IRInstr{Kind: ir.IRLoadLocal, Local: 0}
			case "inactive-owner":
				producer.Instrs[5].Imm = 0
			case "empty-enabled":
				producer.Instrs[len(producer.Instrs)-3].Imm = 1
			case "forged-owner":
				producer.Instrs[6] = ir.IRInstr{Kind: ir.IRConstI32, Imm: 999}
			case "freed-owner":
				drop := conditionalIslandFixtureRefV2(c, "producer", "a", "drop", "drop-a", 8)
				insert := []ir.IRInstr{{Kind: ir.IRLoadLocal, Local: 1},
					{Kind: ir.IRIslandFree, Pos: frontend.Position{File: "conditional.tetra", Line: 8, Col: 1},
						ReleasePlan: drop}}
				producer.Instrs = append(producer.Instrs[:5], append(insert, producer.Instrs[5:]...)...)
			case "local-address":
				producer.Instrs[0].Kind = ir.IRLocalAddr
			case "fallthrough":
				producer.Instrs = producer.Instrs[:len(producer.Instrs)-1]
			case "recursive":
				call := caller.Instrs[0]
				ref := conditionalIslandFixtureRefV2(c, "producer", "recursive", "produce", "call", 9)
				call.Pos = frontend.Position{File: "conditional.tetra", Line: 9, Col: 1}
				call.ReleaseProducePlan = ref
				call.IslandResultPlansV2 = ir.CloneIslandResultPlansV2(call.IslandResultPlansV2)
				call.IslandResultPlansV2[0].Plan = ref
				producer.Instrs = append([]ir.IRInstr{{Kind: ir.IRConstI32}, call}, producer.Instrs...)
			}
			c.functions["producer"] = producer
			err := walkConditionalIslandCallerV2(c, caller)
			if err == nil {
				t.Fatal("unproved conditional outcome was accepted")
			}
			if mutation == "recursive" && !strings.Contains(err.Error(), "recursive result proof") {
				t.Fatalf("recursion was not the rejected proof boundary: %v", err)
			}
		})
	}
}

func TestConditionalIslandRejectsDropOnEmptyOutcomeV2(t *testing.T) {
	c, caller := conditionalIslandFixtureV2("enum")
	for i, instr := range caller.Instrs {
		if instr.Kind == ir.IRJmpIfZero {
			caller.Instrs[i] = ir.IRInstr{Kind: ir.IRStoreLocal, Local: 0}
		}
	}
	if err := walkConditionalIslandCallerV2(c, caller); err == nil ||
		!strings.Contains(err.Error(), "invalid Island drop authority") {
		t.Fatalf("empty outcome drop = %v", err)
	}
}

func TestConditionalIslandProofDiscardsOnlyDeadScalarsV2(t *testing.T) {
	c, caller := conditionalIslandFixtureV2("enum")
	producer := c.functions["producer"]
	var prefix []ir.IRInstr
	for i := 0; i < 48; i++ {
		prefix = append(prefix,
			ir.IRInstr{Kind: ir.IRLoadLocal, Local: 0},
			ir.IRInstr{Kind: ir.IRJmpIfZero, Label: 1000 + i*2},
			ir.IRInstr{Kind: ir.IRConstI32, Imm: int32(i)},
			ir.IRInstr{Kind: ir.IRStoreLocal, Local: 2 + i},
			ir.IRInstr{Kind: ir.IRJmp, Label: 1001 + i*2},
			ir.IRInstr{Kind: ir.IRLabel, Label: 1000 + i*2},
			ir.IRInstr{Kind: ir.IRConstI32, Imm: int32(i + 100)},
			ir.IRInstr{Kind: ir.IRStoreLocal, Local: 2 + i},
			ir.IRInstr{Kind: ir.IRLabel, Label: 1001 + i*2})
	}
	producer.LocalSlots = 50
	producer.Instrs = append(prefix, producer.Instrs...)
	c.functions["producer"] = producer
	if err := walkConditionalIslandCallerV2(c, caller); err != nil {
		t.Fatal(err)
	}
	state := islandLifetimeState{locals: []string{
		islandI32ConstTag(2), explicitIslandHandleTag("fn", 1), explicitIslandSliceTag("slice", "owner"),
	}}
	pruneConditionalIslandScalarsV2(&state, nil)
	if !slices.Equal(state.locals, []string{
		"", explicitIslandHandleTag("fn", 1), explicitIslandSliceTag("slice", "owner"),
	}) {
		t.Fatalf("dead-scalar pruning erased a lifetime: %v", state.locals)
	}
}

func TestConditionalIslandForwardedOutcomesV2(t *testing.T) {
	for _, forged := range []bool{false, true} {
		t.Run(fmtBoolV2(forged), func(t *testing.T) {
			c, caller := conditionalIslandFixtureV2("enum")
			produce := conditionalIslandFixtureRefV2(c, "wrapper", "value", "produce", "call", 5)
			transfer := conditionalIslandFixtureRefV2(c, "wrapper", "value", "transfer", "return", 9)
			call := caller.Instrs[0]
			call.ReleaseProducePlan = produce
			call.IslandResultPlansV2 = ir.CloneIslandResultPlansV2(call.IslandResultPlansV2)
			call.IslandResultPlansV2[0].Plan = produce
			results := ir.CloneIslandResultPlansV2(call.IslandResultPlansV2)
			results[0].Plan = transfer
			wrapper := ir.IRFunc{Name: "wrapper", ParamSlots: 1, LocalSlots: 3, ReturnSlots: 2,
				NativeIslandCapabilityV2: true, RequiresContractDigest: true, ContractDigest: "wrapper",
				CallABIDigest: "wrapper-physical", LogicalCallABIDigest: "wrapper-logical",
				Instrs: []ir.IRInstr{
					{Kind: ir.IRLoadLocal, Local: 0}, call,
					{Kind: ir.IRStoreLocal, Local: 2}, {Kind: ir.IRStoreLocal, Local: 1},
					{Kind: ir.IRLoadLocal, Local: 1}, {Kind: ir.IRLoadLocal, Local: 2},
					{Kind: ir.IRReturn, Pos: frontend.Position{File: "conditional.tetra", Line: 9, Col: 1},
						ReleaseTransferPlan: transfer, IslandResultPlansV2: results},
				}}
			if forged {
				wrapper.Instrs[5] = ir.IRInstr{Kind: ir.IRConstI32, Imm: 7}
			}
			c.functions[wrapper.Name] = wrapper
			caller.Instrs[0].Name = wrapper.Name
			caller.Instrs[0].CallABIDigest = wrapper.CallABIDigest
			caller.Instrs[0].LogicalCallABIDigest = wrapper.LogicalCallABIDigest
			err := walkConditionalIslandCallerV2(c, caller)
			if forged && err == nil || !forged && err != nil {
				t.Fatalf("forwarded result = %v", err)
			}
			if !forged && (len(c.guarded.summaries["producer"]) != 2 ||
				len(c.guarded.summaries["wrapper"]) != 2) {
				t.Fatal("forwarding lost a physical result outcome")
			}
		})
	}
}

func fmtBoolV2(value bool) string {
	if value {
		return "forged"
	}
	return "valid"
}

func TestConditionalIslandFailureRequiresZeroAndKnownStatusV2(t *testing.T) {
	for _, mutation := range []string{"payload", "unknown-status", "invalid-status"} {
		t.Run(mutation, func(t *testing.T) {
			c, caller := conditionalIslandFixtureV2("throwing")
			producer := c.functions["producer"]
			last := len(producer.Instrs) - 1
			switch mutation {
			case "payload":
				producer.Instrs[last-2].Imm = 7
			case "unknown-status":
				producer.Instrs[last-1] = ir.IRInstr{Kind: ir.IRLoadLocal, Local: 0}
			case "invalid-status":
				producer.Instrs[last-1].Imm = 2
			}
			c.functions["producer"] = producer
			if err := walkConditionalIslandCallerV2(c, caller); err == nil {
				t.Fatal("unproved throwing outcome was accepted")
			}
		})
	}
}

func TestConditionalIslandInactiveCaseKeepsNonIslandAuthorityV2(t *testing.T) {
	for _, kind := range []string{"valid", "wrong-plan", "failed-success-plan"} {
		t.Run(kind, func(t *testing.T) {
			shape := "enum"
			if kind == "failed-success-plan" {
				shape = "throwing"
			}
			c, caller := conditionalIslandFixtureV2(shape)
			ref := conditionalIslandFixtureRefV2(c, "producer", "heap", "transfer", "return-heap", 4)
			ref.DescriptorAction = string(releasecontract.ReleaseActionAllocation)
			ref.DescriptorID = "heap-descriptor"
			plan := c.plans["producer"]
			for i := range plan.ReleaseBindings {
				if plan.ReleaseBindings[i].ID == ref.BindingID {
					plan.ReleaseBindings[i].TypeName = "[]u8"
					plan.ReleaseBindings[i].DescriptorID = ref.DescriptorID
				}
			}
			for i := range plan.Releases {
				if plan.Releases[i].ID == ref.PlanID {
					plan.Releases[i].DescriptorAction.Kind = releasecontract.ReleaseActionAllocation
					plan.Releases[i].DescriptorID = ref.DescriptorID
				}
			}
			c.plans["producer"] = plan
			if kind == "wrong-plan" {
				ref.PlanDigest += "wrong"
			}
			producer := c.functions["producer"]
			producer.Instrs[len(producer.Instrs)-1].ReleaseTransferPlan = ref
			c.functions["producer"] = producer
			err := walkConditionalIslandCallerV2(c, caller)
			if kind == "valid" && err != nil || kind != "valid" && err == nil {
				t.Fatalf("inactive non-Island transfer = %v", err)
			}
		})
	}
}

func TestConditionalIslandEmptyOnlyProducerNeedsPhysicalProofV2(t *testing.T) {
	for _, kind := range []string{"empty", "unknown", "active", "changed-cached-layout"} {
		t.Run(kind, func(t *testing.T) {
			c, caller := conditionalIslandFixtureV2("enum")
			producer := c.functions["producer"]
			producer.Instrs = []ir.IRInstr{
				{Kind: ir.IRConstI32}, {Kind: ir.IRConstI32, Imm: 7},
				{Kind: ir.IRReturn, Pos: frontend.Position{File: "conditional.tetra", Line: 4, Col: 1}},
			}
			if kind == "unknown" {
				producer.Instrs[0] = ir.IRInstr{Kind: ir.IRLoadLocal, Local: 0}
			}
			if kind == "active" {
				producer.Instrs[0].Imm = 1
			}
			c.functions["producer"] = producer
			if kind == "changed-cached-layout" {
				if err := walkConditionalIslandCallerV2(c, caller); err != nil {
					t.Fatal(err)
				}
				caller.Instrs[0].IslandResultPlansV2[0].Guards[0].ExpectedOrdinal = 0
			}
			err := walkConditionalIslandCallerV2(c, caller)
			if kind == "empty" && err != nil || kind != "empty" && err == nil {
				t.Fatalf("empty-only producer proof = %v", err)
			}
		})
	}
}

func TestConditionalIslandCallConsumesBeforeEveryOutcomeV2(t *testing.T) {
	for _, kind := range []string{"valid", "freed", "borrowed"} {
		t.Run(kind, func(t *testing.T) {
			c, caller := conditionalIslandFixtureV2("enum")
			producer := c.functions["producer"]
			param := producer.Instrs[3].ReleasePlan
			transfer := producer.Instrs[7]
			drop := conditionalIslandFixtureRefV2(c, "producer", "a", "drop", "drop-a", 12)
			producer.ParamSlots = 2
			producer.OwnedParams = []ir.IROwnedParam{{Local: 0,
				OwnershipDomain: ir.IROwnershipDomainIsland, LayoutID: "layout:island:v1",
				ReleaseKind: ir.IRReleaseKindIslandMappingV1, ReleaseBinding: ir.IRReleaseBindingRefV1{
					BindingID: param.BindingID, BindingDigest: param.BindingDigest,
					DescriptorID: param.DescriptorID}}}
			producer.Instrs = []ir.IRInstr{
				{Kind: ir.IRLoadLocal, Local: 1}, {Kind: ir.IRJmpIfZero, Label: 100},
				{Kind: ir.IRConstI32, Imm: 1}, {Kind: ir.IRLoadLocal, Local: 0}, transfer,
				{Kind: ir.IRLabel, Label: 100}, {Kind: ir.IRLoadLocal, Local: 0},
				{Kind: ir.IRIslandFree, ReleasePlan: drop,
					Pos: frontend.Position{File: "conditional.tetra", Line: 12, Col: 1}},
				{Kind: ir.IRConstI32}, {Kind: ir.IRConstI32, Imm: 7}, {Kind: ir.IRReturn},
			}
			c.functions["producer"] = producer
			birth := conditionalIslandFixtureRefV2(c, "caller", "input", "produce", "new-input", 13)
			incoming := explicitIslandHandleTag(caller.Name, len(caller.Instrs))
			caller.Instrs = append(caller.Instrs, ir.IRInstr{Kind: ir.IRIslandNew, ReleasePlan: birth,
				Pos: frontend.Position{File: "conditional.tetra", Line: 13, Col: 1}})
			caller.Instrs[0].ArgSlots = 2
			caller.Instrs[0].ReleaseConsumePlan =
				conditionalIslandFixtureRefV2(c, "caller", "input", "consume", "call", 5)
			freed := map[string]bool{incoming: kind == "freed"}
			var locals []string
			if kind == "borrowed" {
				locals = []string{explicitIslandSliceTag("live", incoming)}
			}
			outcomes, _, err := c.applyConditionalIslandCallV2(caller, 0,
				[]string{islandI32ConstTag(1), incoming}, nil, locals, freed)
			if kind != "valid" {
				if err == nil {
					t.Fatal("invalid consumed predecessor was accepted")
				}
				return
			}
			if err != nil || len(outcomes) != 2 {
				t.Fatalf("consumed outcomes = %d, err=%v", len(outcomes), err)
			}
			for _, outcome := range outcomes {
				if !outcome.freed[incoming] {
					t.Fatal("an outcome retained the consumed predecessor")
				}
			}
		})
	}
}
