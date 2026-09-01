package fromplir

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/memoryfacts"
	"tetra_language/compiler/internal/plir"
	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/semantics"
)

func TestBuildProjectsExactReleaseContractFacts(t *testing.T) {
	prog, binding, descriptor := releaseProgramForMemoryFactsTest(t)
	graph, err := Build("program", &prog)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}

	claims := map[string][]memoryfacts.Fact{}
	for _, fact := range graph.Facts() {
		claims[fact.Claim] = append(claims[fact.Claim], fact)
	}
	descriptorFacts := claims[memoryfacts.ClaimReleaseDescriptor]
	if len(descriptorFacts) != 1 ||
		descriptorFacts[0].ReleaseDescriptorID != descriptor.ID ||
		descriptorFacts[0].ReleaseBindingID != "" ||
		descriptorFacts[0].ReleaseAction != string(descriptor.Action.Kind) ||
		len(descriptorFacts[0].ReleaseGuardIDs) != 1 ||
		descriptorFacts[0].ReleaseGuardIDs[0] != "guard.init" {
		t.Fatalf("release descriptor facts = %#v", descriptorFacts)
	}
	assertReleaseFactForMemoryFactsTest(
		t,
		claims[memoryfacts.ClaimReleaseBinding],
		binding,
		descriptor,
	)
	assertReleaseFactForMemoryFactsTest(
		t,
		claims[memoryfacts.ClaimMayRelease],
		binding,
		descriptor,
	)
	if got := claims[memoryfacts.ClaimReleaseTokenBinding]; len(got) != 1 ||
		got[0].ReleaseTokenOrdinal == nil || *got[0].ReleaseTokenOrdinal != 0 ||
		got[0].ReleaseAllocationKind != string(
			releasecontract.ReleaseAllocationIntent,
		) || got[0].ReleaseAllocationValueID != "allocation" {
		t.Fatalf("release token facts = %#v", got)
	}
	if got := claims[memoryfacts.ClaimReleaseDropFlagBinding]; len(got) != 1 ||
		got[0].ReleaseDropFlagID != "value.initialized" ||
		got[0].ReleaseDropFlagMode != string(
			releasecontract.ReleaseDropFlagBitset,
		) || got[0].ReleaseDropFlagStateValueID != "drop.state" {
		t.Fatalf("release drop-flag facts = %#v", got)
	}
	if got := claims[memoryfacts.ClaimEarlyReleaseSafe]; len(got) != 1 ||
		!got[0].EarlyReleaseSafe {
		t.Fatalf("early-release facts = %#v", got)
	}
}

func TestBuildReleaseContractsProduceValidMemoryReportProjection(t *testing.T) {
	prog, binding, descriptor := releaseProgramForMemoryFactsTest(t)
	graph, err := Build("program", &prog)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	report := memoryfacts.BuildReportFromGraph(graph)
	if err := memoryfacts.ValidateReportProjection(graph, report); err != nil {
		t.Fatalf("ValidateReportProjection: %v", err)
	}
	bindingRow := -1
	for index, row := range report.Rows {
		if row.Claim != memoryfacts.ClaimReleaseBinding {
			continue
		}
		bindingRow = index
		if row.ReleaseDescriptorID != descriptor.ID ||
			row.ReleaseBindingID != binding.ID ||
			row.ReleaseBindingDigest != binding.Digest ||
			row.ReleaseValueID != binding.ValueID ||
			row.ReleaseBirthID != binding.BirthID ||
			row.ReleaseAction != string(descriptor.Action.Kind) ||
			!row.EarlyReleaseSafe {
			t.Fatalf("release binding report row = %#v", row)
		}
	}
	if bindingRow < 0 {
		t.Fatal("missing release binding report row")
	}
	report.Rows[bindingRow].ReleaseBindingDigest = ""
	if err := memoryfacts.ValidateReport(report); err == nil ||
		!strings.Contains(err.Error(), "incomplete identity") {
		t.Fatalf("tampered release report error = %v", err)
	}
}

func TestBuildProjectsAuthenticatedReleaseUnsupportedMarker(t *testing.T) {
	marker, err := plir.NewReleaseLifecycleUnsupportedControlFlowV1()
	if err != nil {
		t.Fatalf("NewReleaseLifecycleUnsupportedControlFlowV1: %v", err)
	}
	pool, err := releasecontract.FinalizeReleaseDescriptorPoolV1(nil)
	if err != nil {
		t.Fatalf("FinalizeReleaseDescriptorPoolV1: %v", err)
	}
	summary, err := plir.FunctionSummaryFromFuncSig("branch", semantics.FuncSig{
		ReturnType:          "i32",
		ReturnRegionParam:   semantics.SummaryParamNone,
		ReturnResourceParam: semantics.SummaryParamNone,
		ReleaseLifecycleUnsupported: semantics.
			ReleaseLifecycleUnsupportedControlFlowV1,
	})
	if err != nil {
		t.Fatalf("FunctionSummaryFromFuncSig: %v", err)
	}
	marker, err = plir.BindReleaseLifecycleUnsupportedV1(
		marker,
		"branch",
		summary.ContractDigest,
	)
	if err != nil {
		t.Fatalf("BindReleaseLifecycleUnsupportedV1: %v", err)
	}
	prog := &plir.Program{
		Schema:                plir.PLIRSchemaV3,
		MemoryCallABI:         plir.MemoryCallABIContractV3,
		ReleaseABI:            releasecontract.ReleaseABIV1,
		ReleaseDescriptorPool: pool,
		Funcs: []plir.Function{{
			Name:               "branch",
			Summary:            summary,
			ReleaseUnsupported: marker,
			Ops: []plir.Operation{{
				ID:   "branch.boundary",
				Kind: plir.OpControlFlowBoundary,
			}},
		}},
	}
	graph, err := Build("program", prog)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	for _, fact := range graph.Facts() {
		if fact.Claim != memoryfacts.ClaimReleaseLifecycleUnsupported {
			continue
		}
		if fact.FunctionID != "branch" ||
			fact.ContractSchema != marker.Schema ||
			fact.ContractDigest != marker.Digest ||
			fact.Reason != marker.Reason ||
			fact.ValidationState != memoryfacts.ValidationPass {
			t.Fatalf("release unsupported fact = %#v", fact)
		}
		return
	}
	t.Fatal("missing authenticated release unsupported fact")
}

func TestBuildProjectsAuthenticatedAggregateReleaseUnsupportedMarker(
	t *testing.T,
) {
	marker, err := plir.NewReleaseLifecycleUnsupportedAggregateTransferV1()
	if err != nil {
		t.Fatalf("NewReleaseLifecycleUnsupportedAggregateTransferV1: %v", err)
	}
	pool, err := releasecontract.FinalizeReleaseDescriptorPoolV1(nil)
	if err != nil {
		t.Fatalf("FinalizeReleaseDescriptorPoolV1: %v", err)
	}
	summary, err := plir.FunctionSummaryFromFuncSig("aggregate", semantics.FuncSig{
		ReturnType:          "i32",
		ReturnRegionParam:   semantics.SummaryParamNone,
		ReturnResourceParam: semantics.SummaryParamNone,
		ReleaseLifecycleUnsupported: semantics.
			ReleaseLifecycleUnsupportedAggregateTransferV1,
	})
	if err != nil {
		t.Fatalf("FunctionSummaryFromFuncSig: %v", err)
	}
	marker, err = plir.BindReleaseLifecycleUnsupportedV1(
		marker,
		"aggregate",
		summary.ContractDigest,
	)
	if err != nil {
		t.Fatalf("BindReleaseLifecycleUnsupportedV1: %v", err)
	}
	prog := &plir.Program{
		Schema:                plir.PLIRSchemaV3,
		MemoryCallABI:         plir.MemoryCallABIContractV3,
		ReleaseABI:            releasecontract.ReleaseABIV1,
		ReleaseDescriptorPool: pool,
		Funcs: []plir.Function{{
			Name:               "aggregate",
			ReleaseUnsupported: marker,
			Summary:            summary,
		}},
	}
	graph, err := Build("program", prog)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	for _, fact := range graph.Facts() {
		if fact.Claim == memoryfacts.ClaimReleaseLifecycleUnsupported &&
			fact.FunctionID == "aggregate" &&
			fact.ContractDigest == marker.Digest &&
			fact.Reason == marker.Reason &&
			fact.ValidationState == memoryfacts.ValidationPass {
			return
		}
	}
	t.Fatal("missing authenticated aggregate release unsupported fact")
}

func TestBuildDoesNotInferIslandDomainFromBareReleaseOperation(t *testing.T) {
	prog := &plir.Program{Funcs: []plir.Function{{
		Name: "dispose",
		Ops: []plir.Operation{{
			ID:     "op0",
			Kind:   plir.OpRelease,
			Source: "line 2:5",
			Inputs: []string{"value"},
		}},
	}}}
	graph, err := Build("program", prog)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	for _, fact := range graph.Facts() {
		if fact.FunctionID == "dispose" && fact.Claim == memoryfacts.ClaimMayRelease {
			if fact.DomainKind != "" {
				t.Fatalf("bare release inferred domain %q: %#v", fact.DomainKind, fact)
			}
			return
		}
	}
	t.Fatalf("missing may_release fact: %#v", graph.Facts())
}

func TestBuildRejectsTamperedReleaseDescriptorReference(t *testing.T) {
	prog, _, _ := releaseProgramForMemoryFactsTest(t)
	prog.Funcs[0].Ops[0].ReleaseUses[0].DescriptorID =
		"release:sha256:" + strings.Repeat("9", 64)
	_, err := Build("program", &prog)
	if err == nil || !strings.Contains(err.Error(), "does not match binding") {
		t.Fatalf("Build error = %v, want exact release rejection", err)
	}
}

func TestBuildProjectsReleaseUsesForEveryOperationRole(t *testing.T) {
	prog, binding, descriptor := releaseProgramForMemoryFactsTest(t)
	movedDropFlags := append(
		[]releasecontract.ReleaseDropFlagBindingV1(nil),
		binding.DropFlags...,
	)
	for index := range movedDropFlags {
		movedDropFlags[index].StateValueID = "moved.drop.state"
	}
	moved, err := releasecontract.FinalizeReleaseBindingV1(
		releasecontract.ReleaseBindingV1{
			ID:           "binding:main:moved:0",
			FunctionID:   "main",
			ValueID:      "moved",
			BirthID:      "move.value:output:0",
			TypeName:     binding.TypeName,
			DescriptorID: binding.DescriptorID,
			Tokens: []releasecontract.ReleaseTokenBindingV1{{
				TokenOrdinal: 0,
				TokenValueID: "moved.token",
				Allocation:   binding.Tokens[0].Allocation,
			}},
			DropFlags: movedDropFlags,
		},
		prog.ReleaseDescriptorPool,
	)
	if err != nil {
		t.Fatalf("FinalizeReleaseBindingV1: %v", err)
	}
	prog.Funcs[0].ReleaseBindings = append(
		prog.Funcs[0].ReleaseBindings,
		moved,
	)
	prog.Funcs[0].Values = append(
		prog.Funcs[0].Values,
		plir.Value{ID: "moved", Kind: plir.ValueLocal, Type: "OwnedBuffer"},
		plir.Value{
			ID:   "moved.token",
			Kind: plir.ValueOwnerToken,
			Type: "u64",
			Lifetime: plir.Lifetime{
				Birth: moved.BirthID,
				Owner: moved.ValueID,
			},
		},
		plir.Value{
			ID:   "moved.drop.state",
			Kind: plir.ValueDropState,
			Type: "u64",
			Lifetime: plir.Lifetime{
				Birth: moved.BirthID,
				Owner: moved.ValueID,
			},
		},
	)
	operation := &prog.Funcs[0].Ops[len(prog.Funcs[0].Ops)-1]
	operation.ID = "move.value"
	operation.Kind = plir.OpAssign
	operation.Outputs = []string{"moved"}
	operation.ReleaseUses[0].Role = plir.ReleaseUseTransfer
	operation.ReleaseUses = append(operation.ReleaseUses, plir.ReleaseUseV1{
		Role:         plir.ReleaseUseProduce,
		BindingID:    moved.ID,
		DescriptorID: moved.DescriptorID,
		GuardIDs:     []string{"guard.init"},
	})
	prog.Funcs[0].Ops = append(prog.Funcs[0].Ops, plir.Operation{
		ID:     "drop.moved",
		Kind:   plir.OpRelease,
		Inputs: []string{"moved"},
		ReleaseUses: []plir.ReleaseUseV1{{
			Role:         plir.ReleaseUseDrop,
			BindingID:    moved.ID,
			DescriptorID: moved.DescriptorID,
			GuardIDs:     []string{"guard.init"},
		}},
	})
	graph, err := Build("program", &prog)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	for _, fact := range graph.Facts() {
		if fact.Claim != memoryfacts.ClaimReleaseUse ||
			fact.ReleaseUseRole != string(plir.ReleaseUseTransfer) {
			continue
		}
		if fact.ReleaseBindingID != binding.ID ||
			fact.ReleaseDescriptorID != descriptor.ID ||
			fact.ReleaseAction != string(descriptor.Action.Kind) {
			t.Fatalf("transfer release-use fact = %#v", fact)
		}
		return
	}
	t.Fatalf("missing transfer release-use fact: %#v", graph.Facts())
}

func TestBuildProjectsRecursiveDescriptorGuardsOnReleaseBinding(t *testing.T) {
	leaf, err := releasecontract.FinalizeReleaseDescriptorV1(
		releasecontract.ReleaseDescriptorV1{
			Schema:         releasecontract.ReleaseDescriptorSchemaV1,
			OwnershipClass: releasecontract.ReleaseSemanticOwned,
			Layout: releasecontract.ReleaseLayoutShapeV1{
				Kind:    releasecontract.ReleaseLayoutAllocation,
				ShapeID: "shape:sha256:" + strings.Repeat("2", 64),
			},
			Action: releasecontract.ReleaseActionV1{
				Kind: releasecontract.ReleaseActionAllocation,
			},
			Guards: []releasecontract.ReleaseGuardV1{{
				ID:     "leaf.initialized.guard",
				Kind:   releasecontract.ReleaseGuardDropFlagSet,
				FlagID: "leaf.initialized",
			}},
			EarlyReleaseSafe: true,
		},
	)
	if err != nil {
		t.Fatalf("FinalizeReleaseDescriptorV1 leaf: %v", err)
	}
	root, err := releasecontract.FinalizeReleaseDescriptorV1(
		releasecontract.ReleaseDescriptorV1{
			Schema:         releasecontract.ReleaseDescriptorSchemaV1,
			OwnershipClass: releasecontract.ReleaseSemanticOwned,
			Layout: releasecontract.ReleaseLayoutShapeV1{
				Kind:    releasecontract.ReleaseLayoutStruct,
				ShapeID: "shape:sha256:" + strings.Repeat("3", 64),
				Arity:   1,
			},
			Action: releasecontract.ReleaseActionV1{
				Kind: releasecontract.ReleaseActionChildren,
			},
			Children: []releasecontract.ReleaseChildV1{{
				Path:         "payload",
				DescriptorID: leaf.ID,
				Guards: []releasecontract.ReleaseGuardV1{{
					ID:     "payload.initialized.guard",
					Kind:   releasecontract.ReleaseGuardDropFlagSet,
					FlagID: "payload.initialized",
				}},
			}},
			EarlyReleaseSafe: true,
		},
	)
	if err != nil {
		t.Fatalf("FinalizeReleaseDescriptorV1 root: %v", err)
	}
	pool, err := releasecontract.FinalizeReleaseDescriptorPoolV1(
		[]releasecontract.ReleaseDescriptorV1{root, leaf},
	)
	if err != nil {
		t.Fatalf("FinalizeReleaseDescriptorPoolV1: %v", err)
	}
	binding, err := releasecontract.FinalizeReleaseBindingV1(
		releasecontract.ReleaseBindingV1{
			ID:           "binding:main:aggregate:0",
			FunctionID:   "main",
			ValueID:      "aggregate",
			BirthID:      "produce.aggregate:output:0",
			TypeName:     "Aggregate",
			DescriptorID: root.ID,
			Tokens: []releasecontract.ReleaseTokenBindingV1{{
				LeafPath:     "payload",
				TokenOrdinal: 0,
				TokenValueID: "payload.token",
				Allocation: releasecontract.ReleaseAllocationRefV1{
					Kind:              releasecontract.ReleaseAllocationIntent,
					AllocationValueID: "aggregate",
				},
			}},
			DropFlags: []releasecontract.ReleaseDropFlagBindingV1{
				{
					ValuePath:    "payload",
					FlagID:       "leaf.initialized",
					Mode:         releasecontract.ReleaseDropFlagBitset,
					StateValueID: "drop.state",
				},
				{
					ValuePath:    "payload",
					FlagID:       "payload.initialized",
					Mode:         releasecontract.ReleaseDropFlagBitset,
					StateValueID: "drop.state",
					BitIndex:     1,
				},
			},
		},
		pool,
	)
	if err != nil {
		t.Fatalf("FinalizeReleaseBindingV1: %v", err)
	}
	guards := []string{"leaf.initialized.guard", "payload.initialized.guard"}
	prog := plir.Program{
		Schema:                plir.PLIRSchemaV3,
		MemoryCallABI:         plir.MemoryCallABIContractV3,
		ReleaseABI:            releasecontract.ReleaseABIV1,
		ReleaseDescriptorPool: pool,
		Funcs: []plir.Function{{
			Name:            "main",
			Summary:         authenticatedScalarSummaryForMemoryFactsTest(t, "main"),
			ReleaseBindings: []releasecontract.ReleaseBindingV1{binding},
			Values: []plir.Value{
				{
					ID:   "aggregate",
					Kind: plir.ValueAllocIntent,
					Type: "Aggregate",
					Alloc: &plir.AllocIntent{
						Builtin:             "test.aggregate.allocate",
						ElementType:         "u8",
						ElementSize:         1,
						LengthExpr:          "1",
						ZeroGuardStatus:     "guarded",
						NegativeGuardStatus: "guarded",
						OverflowGuardStatus: "guarded",
					},
				},
				{
					ID:   "payload.token",
					Kind: plir.ValueOwnerToken,
					Type: "u64",
					Lifetime: plir.Lifetime{
						Birth: "produce.aggregate:output:0",
						Owner: "aggregate",
					},
				},
				{
					ID:   "drop.state",
					Kind: plir.ValueDropState,
					Type: "u64",
					Lifetime: plir.Lifetime{
						Birth: binding.BirthID,
						Owner: binding.ValueID,
					},
				},
			},
			Ops: []plir.Operation{
				{
					ID:      "produce.aggregate",
					Kind:    plir.OpAllocIntent,
					Outputs: []string{"aggregate"},
					ReleaseUses: []plir.ReleaseUseV1{{
						Role:         plir.ReleaseUseProduce,
						BindingID:    binding.ID,
						DescriptorID: root.ID,
						GuardIDs:     guards,
					}},
				},
				{
					ID:     "drop.aggregate",
					Kind:   plir.OpRelease,
					Inputs: []string{"aggregate"},
					ReleaseUses: []plir.ReleaseUseV1{{
						Role:         plir.ReleaseUseDrop,
						BindingID:    binding.ID,
						DescriptorID: root.ID,
						GuardIDs:     guards,
					}},
				},
			},
		}},
	}
	graph, err := Build("program", &prog)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	for _, fact := range graph.Facts() {
		if fact.Claim != memoryfacts.ClaimReleaseBinding {
			continue
		}
		if got := strings.Join(fact.ReleaseGuardIDs, ","); got !=
			"leaf.initialized.guard,payload.initialized.guard" {
			t.Fatalf("binding guards = %q, want complete recursive guard set", got)
		}
		return
	}
	t.Fatal("missing release binding fact")
}

func assertReleaseFactForMemoryFactsTest(
	t *testing.T,
	facts []memoryfacts.Fact,
	binding releasecontract.ReleaseBindingV1,
	descriptor releasecontract.ReleaseDescriptorV1,
) {
	t.Helper()
	if len(facts) != 1 {
		t.Fatalf("release facts = %#v, want one", facts)
	}
	fact := facts[0]
	if fact.ReleaseBindingID != binding.ID ||
		fact.ReleaseDescriptorID != descriptor.ID ||
		fact.ReleaseAction != string(descriptor.Action.Kind) ||
		len(fact.ReleaseGuardIDs) != 1 || fact.ReleaseGuardIDs[0] != "guard.init" {
		t.Fatalf("release fact = %#v", fact)
	}
}

func releaseProgramForMemoryFactsTest(
	t *testing.T,
) (plir.Program, releasecontract.ReleaseBindingV1, releasecontract.ReleaseDescriptorV1) {
	t.Helper()
	descriptor, err := releasecontract.FinalizeReleaseDescriptorV1(
		releasecontract.ReleaseDescriptorV1{
			Schema:         releasecontract.ReleaseDescriptorSchemaV1,
			OwnershipClass: releasecontract.ReleaseSemanticOwned,
			Layout: releasecontract.ReleaseLayoutShapeV1{
				Kind:    releasecontract.ReleaseLayoutAllocation,
				ShapeID: "shape:sha256:" + strings.Repeat("1", 64),
			},
			Action: releasecontract.ReleaseActionV1{
				Kind: releasecontract.ReleaseActionAllocation,
			},
			Guards: []releasecontract.ReleaseGuardV1{{
				ID:        "guard.init",
				Kind:      releasecontract.ReleaseGuardDropFlagSet,
				ValuePath: "",
				FlagID:    "value.initialized",
			}},
			EarlyReleaseSafe: true,
		},
	)
	if err != nil {
		t.Fatalf("FinalizeReleaseDescriptorV1: %v", err)
	}
	pool, err := releasecontract.FinalizeReleaseDescriptorPoolV1(
		[]releasecontract.ReleaseDescriptorV1{descriptor},
	)
	if err != nil {
		t.Fatalf("FinalizeReleaseDescriptorPoolV1: %v", err)
	}
	binding, err := releasecontract.FinalizeReleaseBindingV1(
		releasecontract.ReleaseBindingV1{
			ID:           "binding:main:value:0",
			FunctionID:   "main",
			ValueID:      "allocation",
			BirthID:      "allocate:output:0",
			TypeName:     "OwnedBuffer",
			DescriptorID: descriptor.ID,
			Tokens: []releasecontract.ReleaseTokenBindingV1{{
				LeafPath:     "",
				TokenOrdinal: 0,
				TokenValueID: "token",
				Allocation: releasecontract.ReleaseAllocationRefV1{
					Kind:              releasecontract.ReleaseAllocationIntent,
					AllocationValueID: "allocation",
				},
			}},
			DropFlags: []releasecontract.ReleaseDropFlagBindingV1{{
				ValuePath:    "",
				FlagID:       "value.initialized",
				Mode:         releasecontract.ReleaseDropFlagBitset,
				StateValueID: "drop.state",
			}},
		},
		pool,
	)
	if err != nil {
		t.Fatalf("FinalizeReleaseBindingV1: %v", err)
	}
	prog := plir.Program{
		Schema:                plir.PLIRSchemaV3,
		MemoryCallABI:         plir.MemoryCallABIContractV3,
		ReleaseABI:            releasecontract.ReleaseABIV1,
		ReleaseDescriptorPool: pool,
		Funcs: []plir.Function{{
			Name:            "main",
			Summary:         authenticatedScalarSummaryForMemoryFactsTest(t, "main"),
			ReleaseBindings: []releasecontract.ReleaseBindingV1{binding},
			Values: []plir.Value{
				{
					ID:   "allocation",
					Kind: plir.ValueAllocIntent,
					Type: "OwnedBuffer",
					Alloc: &plir.AllocIntent{
						Builtin:             "core.make_u8",
						ElementType:         "u8",
						ElementSize:         1,
						LengthExpr:          "1",
						ZeroGuardStatus:     "guarded",
						NegativeGuardStatus: "guarded",
						OverflowGuardStatus: "guarded",
					},
				},
				{
					ID:   "token",
					Kind: plir.ValueOwnerToken,
					Type: "u64",
					Lifetime: plir.Lifetime{
						Birth: "allocate:output:0",
						Owner: "allocation",
					},
				},
				{
					ID:   "drop.state",
					Kind: plir.ValueDropState,
					Type: "u64",
					Lifetime: plir.Lifetime{
						Birth: binding.BirthID,
						Owner: binding.ValueID,
					},
				},
			},
			Ops: []plir.Operation{
				{
					ID:      "allocate",
					Kind:    plir.OpAllocIntent,
					Outputs: []string{"allocation"},
					ReleaseUses: []plir.ReleaseUseV1{{
						Role:         plir.ReleaseUseProduce,
						BindingID:    binding.ID,
						DescriptorID: descriptor.ID,
						GuardIDs:     []string{"guard.init"},
					}},
				},
				{
					ID:     "drop.value",
					Kind:   plir.OpRelease,
					Inputs: []string{"allocation"},
					ReleaseUses: []plir.ReleaseUseV1{{
						Role:         plir.ReleaseUseDrop,
						BindingID:    binding.ID,
						DescriptorID: descriptor.ID,
						GuardIDs:     []string{"guard.init"},
					}},
				},
			},
		}},
	}
	return prog, binding, descriptor
}

func authenticatedScalarSummaryForMemoryFactsTest(
	t *testing.T,
	name string,
) *plir.FunctionSummary {
	t.Helper()
	summary, err := plir.FunctionSummaryFromFuncSig(name, semantics.FuncSig{
		ReturnType:          "i32",
		ReturnRegionParam:   semantics.SummaryParamNone,
		ReturnResourceParam: semantics.SummaryParamNone,
	})
	if err != nil {
		t.Fatalf("FunctionSummaryFromFuncSig: %v", err)
	}
	return summary
}
