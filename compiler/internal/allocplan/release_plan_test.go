package allocplan

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/memoryfacts"
	"tetra_language/compiler/internal/memoryfacts/fromplir"
	"tetra_language/compiler/internal/plir"
	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/semantics"
)

func TestBuildProjectsEvidenceBackedReleasePlansWithExactTokenLinks(t *testing.T) {
	prog, binding := releaseProgramForAllocPlanTest(t)
	plan := buildReleasePlanForTest(t, prog)
	if plan.ReleaseABI != releasecontract.ReleaseABIV1 ||
		plan.ReleaseDescriptorPool.Digest != prog.ReleaseDescriptorPool.Digest {
		t.Fatalf("release plan contract = %#v", plan)
	}
	if len(plan.Functions) != 1 || len(plan.Functions[0].ReleaseBindings) != 1 {
		t.Fatalf("function release bindings = %#v", plan.Functions)
	}
	if !reflect.DeepEqual(plan.Functions[0].ReleaseBindings[0], binding) {
		t.Fatalf(
			"planned binding = %#v, want %#v",
			plan.Functions[0].ReleaseBindings[0],
			binding,
		)
	}
	if len(plan.Functions[0].Releases) != 2 {
		t.Fatalf("release actions = %#v, want produce + drop", plan.Functions[0].Releases)
	}
	release := findReleasePlanByRole(t, plan, plir.ReleaseUseDrop)
	if release.ActionID != "drop.value" || release.Role != plir.ReleaseUseDrop ||
		release.BindingID != binding.ID ||
		release.DescriptorID != binding.DescriptorID {
		t.Fatalf("release action identity = %#v", release)
	}
	if len(release.ActionFactIDs) != 1 || len(release.SourceReleaseFacts) < 4 {
		t.Fatalf("release action evidence = %#v", release)
	}
	if !reflect.DeepEqual(release.GuardIDs, []string{"right.guard"}) {
		t.Fatalf("release guards = %v", release.GuardIDs)
	}
	if len(release.Tokens) != 2 {
		t.Fatalf("release tokens = %#v, want two", release.Tokens)
	}
	allocation := findAllocation(t, plan, "main", "xs")
	actual := release.Tokens[0]
	if actual.TokenOrdinal != 0 || actual.Allocation == nil ||
		actual.Allocation.ValueID != allocation.ValueID ||
		actual.Allocation.PlanID != allocation.ID ||
		actual.Allocation.SiteID != allocation.SiteID ||
		actual.Allocation.PlanDigest != allocation.PlanDigest {
		t.Fatalf("allocation-backed release token = %#v", actual)
	}
	inherited := release.Tokens[1]
	if inherited.AllocationKind != releasecontract.ReleaseAllocationInherited ||
		inherited.Allocation != nil {
		t.Fatalf("inherited release token fabricated allocation: %#v", inherited)
	}
	if len(plan.Functions[0].Allocations) != 1 {
		t.Fatalf("release binding fabricated allocations: %#v", plan.Functions[0].Allocations)
	}
	if len(release.DropFlags) != 1 ||
		release.DropFlags[0].FlagID != "right.initialized" {
		t.Fatalf("release drop flags = %#v", release.DropFlags)
	}
	if err := VerifyPlanned(plan); err != nil {
		t.Fatalf("VerifyPlanned: %v", err)
	}
}

func TestBuildPropagatesAuthenticatedReleaseUnsupportedMarker(t *testing.T) {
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
	plan := buildReleasePlanForTest(t, prog)
	if len(plan.Functions) != 1 ||
		plan.Functions[0].ReleaseUnsupported == nil ||
		!reflect.DeepEqual(plan.Functions[0].ReleaseUnsupported, marker) {
		t.Fatalf("planned release unsupported marker = %#v", plan.Functions)
	}
	if err := VerifyReleasePlanForProgram(plan, prog); err != nil {
		t.Fatalf("VerifyReleasePlanForProgram: %v", err)
	}
	plan.Functions[0].ReleaseUnsupported.Digest += "forged"
	if err := VerifyPlanned(plan); err == nil || !strings.Contains(
		err.Error(),
		"invalid release lifecycle marker",
	) {
		t.Fatalf("VerifyPlanned error = %v, want marker digest rejection", err)
	}
}

func TestBuildPropagatesAuthenticatedAggregateReleaseUnsupportedMarker(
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
	plan := buildReleasePlanForTest(t, prog)
	if len(plan.Functions) != 1 ||
		plan.Functions[0].ReleaseUnsupported == nil ||
		!reflect.DeepEqual(plan.Functions[0].ReleaseUnsupported, marker) {
		t.Fatalf("planned aggregate release marker = %#v", plan.Functions)
	}
	if err := VerifyReleasePlanForProgram(plan, prog); err != nil {
		t.Fatalf("VerifyReleasePlanForProgram: %v", err)
	}
}

func TestBuildReleasePlanDigestIsDeterministic(t *testing.T) {
	prog, _ := releaseProgramForAllocPlanTest(t)
	left := buildReleasePlanForTest(t, prog)
	right := buildReleasePlanForTest(t, prog)
	leftDigest := left.Functions[0].Releases[0].Digest
	rightDigest := right.Functions[0].Releases[0].Digest
	if leftDigest == "" || leftDigest != rightDigest {
		t.Fatalf("release plan digest = %q/%q", leftDigest, rightDigest)
	}
}

func TestVerifyReleasePlanForProgramAcceptsExactProgram(t *testing.T) {
	prog, _ := releaseProgramForAllocPlanTest(t)
	plan := buildReleasePlanForTest(t, prog)
	if err := plir.VerifyProgram(prog); err != nil {
		t.Fatalf("VerifyProgram: %v", err)
	}
	if err := VerifyReleasePlanForProgram(plan, prog); err != nil {
		t.Fatalf("VerifyReleasePlanForProgram: %v", err)
	}
}

func TestVerifyReleasePlanForProgramRejectsForeignSelfValidProgram(t *testing.T) {
	prog, _ := releaseProgramForAllocPlanTest(t)
	plan := buildReleasePlanForTest(t, prog)
	prog.Funcs[0].Ops[1].Source = "foreign.tetra:9:7"
	if err := plir.VerifyProgram(prog); err != nil {
		t.Fatalf("foreign VerifyProgram: %v", err)
	}
	err := VerifyReleasePlanForProgram(plan, prog)
	if err == nil || !strings.Contains(err.Error(), "action source") {
		t.Fatalf(
			"VerifyReleasePlanForProgram error = %v, want action source mismatch",
			err,
		)
	}
}

func TestVerifyReleasePlanForProgramRejectsDuplicateFunctionPlan(t *testing.T) {
	prog, _ := releaseProgramForAllocPlanTest(t)
	plan := buildReleasePlanForTest(t, prog)
	plan.Functions = append(plan.Functions, FunctionPlan{Name: plan.Functions[0].Name})
	err := VerifyReleasePlanForProgram(plan, prog)
	if err == nil || !strings.Contains(err.Error(), "duplicate function plan") {
		t.Fatalf(
			"VerifyReleasePlanForProgram error = %v, want duplicate function plan",
			err,
		)
	}
}

func TestBuildProjectsTransferAndCleanupReleaseActions(t *testing.T) {
	t.Run("transfer operation", func(t *testing.T) {
		prog, binding := releaseProgramForAllocPlanTest(t)
		moved := binding
		moved.ID = "binding:main:moved:0"
		moved.ValueID = "moved"
		moved.BirthID = "drop.value:output:0"
		moved.Tokens = append(
			[]releasecontract.ReleaseTokenBindingV1(nil),
			binding.Tokens...,
		)
		moved.DropFlags = append(
			[]releasecontract.ReleaseDropFlagBindingV1(nil),
			binding.DropFlags...,
		)
		for index := range moved.Tokens {
			moved.Tokens[index].TokenValueID = fmt.Sprintf(
				"moved.token.%d",
				index,
			)
		}
		for index := range moved.DropFlags {
			moved.DropFlags[index].StateValueID = "moved.drop.state"
		}
		var err error
		moved, err = releasecontract.FinalizeReleaseBindingV1(
			moved,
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
			plir.Value{ID: "moved", Kind: plir.ValueLocal, Type: "[]u8"},
		)
		for _, token := range moved.Tokens {
			prog.Funcs[0].Values = append(
				prog.Funcs[0].Values,
				plir.Value{
					ID:   token.TokenValueID,
					Kind: plir.ValueOwnerToken,
					Type: "u64",
					Lifetime: plir.Lifetime{
						Birth: moved.BirthID,
						Owner: moved.ValueID,
					},
				},
			)
		}
		prog.Funcs[0].Values = append(
			prog.Funcs[0].Values,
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
		operation := &prog.Funcs[0].Ops[1]
		operation.Kind = plir.OpAssign
		operation.Outputs = []string{"moved"}
		operation.ReleaseUses[0].Role = plir.ReleaseUseTransfer
		operation.ReleaseUses = append(operation.ReleaseUses, plir.ReleaseUseV1{
			Role:         plir.ReleaseUseProduce,
			BindingID:    moved.ID,
			DescriptorID: moved.DescriptorID,
			GuardIDs:     []string{"right.guard"},
		})
		prog.Funcs[0].Ops = append(prog.Funcs[0].Ops, plir.Operation{
			ID:     "drop.moved",
			Kind:   plir.OpRelease,
			Block:  "entry",
			Source: "test:3",
			Inputs: []string{"moved"},
			ReleaseUses: []plir.ReleaseUseV1{{
				Role:         plir.ReleaseUseDrop,
				BindingID:    moved.ID,
				DescriptorID: moved.DescriptorID,
				GuardIDs:     []string{"right.guard"},
			}},
		})
		prog.Funcs[0].Blocks[0].Ops = append(
			prog.Funcs[0].Blocks[0].Ops,
			"drop.moved",
		)
		plan := buildReleasePlanForTest(t, prog)
		release := findReleasePlanByRole(t, plan, plir.ReleaseUseTransfer)
		if release.Role != plir.ReleaseUseTransfer ||
			release.BindingID != binding.ID {
			t.Fatalf("transfer release plan = %#v", release)
		}
	})

	t.Run("cleanup action", func(t *testing.T) {
		prog, binding := releaseProgramForAllocPlanTest(t)
		prog.Funcs[0].Ops = prog.Funcs[0].Ops[:1]
		prog.Funcs[0].Blocks[0].Ops = []string{"alloc.value"}
		prog.Funcs[0].CleanupPlan = []plir.CleanupAction{{
			Kind:                "release_owned",
			OwnerPath:           "alloc_intent:xs",
			Source:              "return@test:3",
			Order:               0,
			ReleaseBindingID:    binding.ID,
			ReleaseDescriptorID: binding.DescriptorID,
			GuardIDs:            []string{"right.guard"},
		}}
		digest, err := plir.CleanupPlanDigest(prog.Funcs[0].CleanupPlan)
		if err != nil {
			t.Fatalf("CleanupPlanDigest: %v", err)
		}
		prog.Funcs[0].CleanupDigest = digest
		plan := buildReleasePlanForTest(t, prog)
		release := findReleasePlanByRole(t, plan, plir.ReleaseUseDrop)
		if release.ActionID != "cleanup:0" ||
			release.Role != plir.ReleaseUseDrop ||
			release.ActionSource != "return@test:3" {
			t.Fatalf("cleanup release plan = %#v", release)
		}
	})
}

func TestBuildRejectsMissingOrMismatchedReleaseEvidence(t *testing.T) {
	prog, _ := releaseProgramForAllocPlanTest(t)
	t.Run("missing descriptor evidence", func(t *testing.T) {
		snapshot := t05SnapshotWithEscape(
			t,
			prog,
			memoryfacts.EscapeNoEscape,
			memoryfacts.ProvenanceSafeOwned,
			memoryfacts.UnsafeSafe,
		)
		_, err := Build(Input{Program: prog, Snapshot: snapshot})
		if err == nil || !strings.Contains(err.Error(), "release descriptor evidence") {
			t.Fatalf("Build error = %v, want missing descriptor evidence", err)
		}
	})

	t.Run("missing binding evidence", func(t *testing.T) {
		snapshot := releaseDescriptorOnlySnapshotForAllocPlanTest(t, prog, true)
		_, err := Build(Input{Program: prog, Snapshot: snapshot})
		if err == nil || !strings.Contains(err.Error(), "no release facts") {
			t.Fatalf("Build error = %v, want missing binding evidence", err)
		}
	})

	t.Run("unvalidated descriptor evidence", func(t *testing.T) {
		snapshot := releaseDescriptorOnlySnapshotForAllocPlanTest(t, prog, false)
		_, err := Build(Input{Program: prog, Snapshot: snapshot})
		if err == nil || !strings.Contains(err.Error(), "mismatches descriptor") {
			t.Fatalf("Build error = %v, want unvalidated descriptor rejection", err)
		}
	})

	t.Run("action descriptor mismatch", func(t *testing.T) {
		mismatch, _ := releaseProgramForAllocPlanTest(t)
		mismatch.Funcs[0].Ops[1].ReleaseUses[0].DescriptorID =
			"release:sha256:" + strings.Repeat("9", 64)
		_, err := buildReleasePlanForTestResult(t, mismatch)
		if err == nil || !strings.Contains(err.Error(), "descriptor") {
			t.Fatalf("Build error = %v, want descriptor mismatch", err)
		}
	})
}

func TestValidateReleasePlanRejectsAllocationLinkForInheritedToken(t *testing.T) {
	release := sampleReleasePlanForTest()
	release.Tokens[0].AllocationKind = releasecontract.ReleaseAllocationInherited
	_, err := FinalizeReleasePlanV1(release)
	if err == nil || !strings.Contains(err.Error(), "must not fabricate") {
		t.Fatalf("FinalizeReleasePlanV1 error = %v", err)
	}
}

func TestVerifyPlannedRejectsReleaseContractMismatches(t *testing.T) {
	prog, _ := releaseProgramForAllocPlanTest(t)
	tests := []struct {
		name   string
		mutate func(*Plan)
		want   string
	}{
		{
			name: "unknown action descriptor",
			mutate: func(plan *Plan) {
				release := plan.Functions[0].Releases[0]
				release.DescriptorID =
					"release:sha256:" + strings.Repeat("9", 64)
				release, err := FinalizeReleasePlanV1(release)
				if err != nil {
					t.Fatalf("FinalizeReleasePlanV1: %v", err)
				}
				plan.Functions[0].Releases[0] = release
			},
			want: "unknown descriptor",
		},
		{
			name: "fabricated allocation link",
			mutate: func(plan *Plan) {
				release := plan.Functions[0].Releases[0]
				release.Tokens[0].Allocation.PlanID = "fabricated"
				release, err := FinalizeReleasePlanV1(release)
				if err != nil {
					t.Fatalf("FinalizeReleasePlanV1: %v", err)
				}
				plan.Functions[0].Releases[0] = release
			},
			want: "allocation link",
		},
		{
			name: "early release mismatch",
			mutate: func(plan *Plan) {
				release := plan.Functions[0].Releases[0]
				release.EarlyReleaseSafe = false
				release, err := FinalizeReleasePlanV1(release)
				if err != nil {
					t.Fatalf("FinalizeReleasePlanV1: %v", err)
				}
				plan.Functions[0].Releases[0] = release
			},
			want: "early-release",
		},
		{
			name: "missing descriptor guard",
			mutate: func(plan *Plan) {
				release := plan.Functions[0].Releases[0]
				release.GuardIDs = nil
				release, err := FinalizeReleasePlanV1(release)
				if err != nil {
					t.Fatalf("FinalizeReleasePlanV1: %v", err)
				}
				plan.Functions[0].Releases[0] = release
			},
			want: "guard",
		},
		{
			name: "action fact outside source evidence",
			mutate: func(plan *Plan) {
				release := plan.Functions[0].Releases[0]
				release.SourceReleaseFacts = []string{"unrelated"}
				release, err := FinalizeReleasePlanV1(release)
				if err != nil {
					t.Fatalf("FinalizeReleasePlanV1: %v", err)
				}
				plan.Functions[0].Releases[0] = release
			},
			want: "action fact",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			plan := buildReleasePlanForTest(t, prog)
			test.mutate(plan)
			err := VerifyPlanned(plan)
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("VerifyPlanned error = %v, want containing %q", err, test.want)
			}
		})
	}
}

func TestReleasePlanDigestIsDeterministicAndActionSensitive(t *testing.T) {
	release := sampleReleasePlanForTest()
	left, err := FinalizeReleasePlanV1(release)
	if err != nil {
		t.Fatalf("FinalizeReleasePlanV1(left): %v", err)
	}
	right := release
	right.GuardIDs = []string{"guard.b", "guard.a"}
	right, err = FinalizeReleasePlanV1(right)
	if err != nil {
		t.Fatalf("FinalizeReleasePlanV1(right): %v", err)
	}
	if left.Digest == "" || left.Digest != right.Digest {
		t.Fatalf("release digests = %q/%q, want stable non-empty digest", left.Digest, right.Digest)
	}

	changed := release
	changed.Role = plir.ReleaseUseTransfer
	changed, err = FinalizeReleasePlanV1(changed)
	if err != nil {
		t.Fatalf("FinalizeReleasePlanV1(changed): %v", err)
	}
	if changed.Digest == left.Digest {
		t.Fatalf("release digest ignored role change: %q", changed.Digest)
	}
}

func TestCopyPrivatePlanStateKeepsIndependentCollectionRecords(t *testing.T) {
	source := func() *Plan {
		return &Plan{
			collectionFieldCleanupsV1: []collectionFieldCleanupV1{{function: "field"}},
			flatOptionalCapturesV4: []flatOptionalCaptureV4{{
				locals: FlatOptionalCaptureLocalsV4{Bindings: []string{"owner"}, Tokens: []int{3}},
				steps:  []flatOptionalStepV4{{slot: 1}},
				terminalSlots: [2]flatOptionalSlotsV4{{
					cells:   map[int32]flatOptionalSlotValueV4{1: {kind: flatOptionalSlotPresentV4}},
					members: map[string]bool{"owner": true},
				}},
			}},
		}
	}
	original := source()
	var clone Plan
	clone.CopyPrivatePlanStateFrom(original)
	if !reflect.DeepEqual(&clone, original) {
		t.Fatal("typed copy changed the private records")
	}
	original.collectionFieldCleanupsV1[0].function = "changed"
	row := &original.flatOptionalCapturesV4[0]
	row.locals.Bindings[0], row.locals.Tokens[0], row.steps[0].slot = "changed", 0, 0
	delete(row.terminalSlots[0].cells, 1)
	delete(row.terminalSlots[0].members, "owner")
	if !reflect.DeepEqual(&clone, source()) {
		t.Fatal("mutation to the original reached the private copy")
	}
}

func TestClonePlanDeepCopiesCanonicalReleaseContract(t *testing.T) {
	descriptor := sampleReleaseDescriptorForTest(t)
	pool, err := releasecontract.FinalizeReleaseDescriptorPoolV1(
		[]releasecontract.ReleaseDescriptorV1{descriptor},
	)
	if err != nil {
		t.Fatalf("FinalizeReleaseDescriptorPoolV1: %v", err)
	}
	release, err := FinalizeReleasePlanV1(sampleReleasePlanForTest())
	if err != nil {
		t.Fatalf("FinalizeReleasePlanV1: %v", err)
	}
	original := &Plan{
		ReleaseABI:            releasecontract.ReleaseABIV1,
		ReleaseDescriptorPool: pool,
		Functions: []FunctionPlan{{
			Name:     "main",
			Releases: []ReleasePlanV1{release},
		}},
	}

	cloned := ClonePlan(original)
	if !reflect.DeepEqual(cloned, original) {
		t.Fatalf("ClonePlan mismatch:\n got %#v\nwant %#v", cloned, original)
	}
	cloned.ReleaseDescriptorPool.Descriptors[0].Guards[0].ID = "changed"
	cloned.Functions[0].Releases[0].GuardIDs[0] = "changed"
	cloned.Functions[0].Releases[0].Tokens[0].Allocation.ValueID = "changed"
	if original.ReleaseDescriptorPool.Descriptors[0].Guards[0].ID == "changed" ||
		original.Functions[0].Releases[0].GuardIDs[0] == "changed" ||
		original.Functions[0].Releases[0].Tokens[0].Allocation.ValueID == "changed" {
		t.Fatal("ClonePlan retained aliases into release metadata")
	}
}

func TestClonePlanDeepCopiesGuardedConsumeFactsV5(t *testing.T) {
	for _, test := range []struct {
		name string
		plan *Plan
	}{
		{name: "nil_plan"},
		{name: "nil_rows", plan: &Plan{}},
		{name: "empty_rows", plan: &Plan{
			GuardedConsumeSourcesV2:  []GuardedConsumeSourceV2{},
			GuardedConsumePhysicalV2: []GuardedConsumePhysicalV2{},
		}},
		{name: "empty_proof_leaves", plan: &Plan{
			GuardedConsumeSourcesV2: []GuardedConsumeSourceV2{{
				ParamProof: &plir.IslandConsumedParamProofV2{
					Leaves: []plir.IslandConsumedParamLeafProofV2{},
				},
			}},
		}},
		{name: "empty_proof_guards", plan: &Plan{
			GuardedConsumeSourcesV2: []GuardedConsumeSourceV2{{
				ParamProof: &plir.IslandConsumedParamProofV2{
					Leaves: []plir.IslandConsumedParamLeafProofV2{{
						Guards: []semantics.OwnedReleaseGuardV2{},
					}},
				},
			}},
		}},
		{name: "nested_rows", plan: &Plan{
			GuardedConsumeSourcesV2: []GuardedConsumeSourceV2{{
				SourceRootName: "owner",
				NamedNestedIslandV12: &GuardedConsumeNamedNestedIslandV12{
					ValueID: "local:leaf",
				},
				ParamProof: &plir.IslandConsumedParamProofV2{
					RootName: "owner",
					Leaves: []plir.IslandConsumedParamLeafProofV2{{
						Path: "value",
						Guards: []semantics.OwnedReleaseGuardV2{{
							Path: "present",
						}},
					}},
				},
			}},
			GuardedConsumePhysicalV2: []GuardedConsumePhysicalV2{{
				Transport: ir.IRGuardedConsumeTransportV2{
					Tokens: []ir.IRGuardedConsumeTokenV2{{BindingID: "binding:owner"}},
				},
				RootScalarKinds:        []ir.IRScalarKindV1{ir.IRScalarI64V1},
				TokenSourceScalarKinds: []ir.IRScalarKindV1{ir.IRScalarI64V1},
			}},
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			cloned := ClonePlan(test.plan)
			if !reflect.DeepEqual(cloned, test.plan) {
				t.Fatalf("ClonePlan mismatch: got %#v, want %#v", cloned, test.plan)
			}
			if test.name != "nested_rows" {
				return
			}
			cloned.GuardedConsumeSourcesV2[0].SourceRootName = "changed"
			proof := cloned.GuardedConsumeSourcesV2[0].ParamProof
			proof.RootName = "changed"
			proof.Leaves[0].Path = "changed"
			proof.Leaves[0].Guards[0].Path = "changed"
			cloned.GuardedConsumeSourcesV2[0].NamedNestedIslandV12.ValueID = "changed"
			physical := &cloned.GuardedConsumePhysicalV2[0]
			physical.Transport.Tokens[0].BindingID = "changed"
			physical.RootScalarKinds[0] = ir.IRScalarI32V1
			physical.TokenSourceScalarKinds[0] = ir.IRScalarI32V1
			original := test.plan.GuardedConsumeSourcesV2[0]
			originalPhysical := test.plan.GuardedConsumePhysicalV2[0]
			if original.SourceRootName != "owner" ||
				original.ParamProof.RootName != "owner" ||
				original.ParamProof.Leaves[0].Path != "value" ||
				original.ParamProof.Leaves[0].Guards[0].Path != "present" ||
				original.NamedNestedIslandV12.ValueID != "local:leaf" ||
				originalPhysical.Transport.Tokens[0].BindingID != "binding:owner" ||
				originalPhysical.RootScalarKinds[0] != ir.IRScalarI64V1 ||
				originalPhysical.TokenSourceScalarKinds[0] != ir.IRScalarI64V1 {
				t.Fatal("ClonePlan retained aliases into guarded consume facts")
			}
		})
	}
}

func sampleReleasePlanForTest() ReleasePlanV1 {
	return ReleasePlanV1{
		Schema:        ReleasePlanSchemaV1,
		ID:            "release:main:op.drop:binding:0",
		FunctionID:    "main",
		ActionID:      "op.drop",
		Role:          plir.ReleaseUseDrop,
		BindingID:     "binding:0",
		BindingDigest: "release-binding:sha256:" + strings.Repeat("1", 64),
		DescriptorID:  "release:sha256:" + strings.Repeat("2", 64),
		DescriptorAction: releasecontract.ReleaseActionV1{
			Kind: releasecontract.ReleaseActionAllocation,
		},
		EarlyReleaseSafe:   true,
		GuardIDs:           []string{"guard.a", "guard.b"},
		ActionFactIDs:      []string{"fact:release-use:0"},
		SourceReleaseFacts: []string{"fact:release:0"},
		Tokens: []ReleaseTokenPlanV1{{
			LeafPath:       "",
			TokenOrdinal:   0,
			TokenValueID:   "token:0",
			AllocationKind: releasecontract.ReleaseAllocationIntent,
			Allocation: &ReleaseAllocationLinkV1{
				ValueID:    "alloc_intent:xs",
				PlanID:     "alloc:xs",
				SiteID:     "allocsite:main:xs:test",
				PlanDigest: "alloc-plan:sha256:" + strings.Repeat("3", 64),
			},
		}},
		DropFlags: []releasecontract.ReleaseDropFlagBindingV1{},
	}
}

func sampleReleaseDescriptorForTest(t *testing.T) releasecontract.ReleaseDescriptorV1 {
	t.Helper()
	descriptor, err := releasecontract.FinalizeReleaseDescriptorV1(
		releasecontract.ReleaseDescriptorV1{
			Schema:         releasecontract.ReleaseDescriptorSchemaV1,
			OwnershipClass: releasecontract.ReleaseSemanticOwned,
			Layout: releasecontract.ReleaseLayoutShapeV1{
				Kind:    releasecontract.ReleaseLayoutAllocation,
				ShapeID: "shape:sha256:" + strings.Repeat("4", 64),
			},
			Action: releasecontract.ReleaseActionV1{
				Kind: releasecontract.ReleaseActionAllocation,
			},
			Guards: []releasecontract.ReleaseGuardV1{{
				ID:        "guard.root",
				Kind:      releasecontract.ReleaseGuardDropFlagSet,
				ValuePath: "",
				FlagID:    "root.initialized",
			}},
			EarlyReleaseSafe: true,
		},
	)
	if err != nil {
		t.Fatalf("FinalizeReleaseDescriptorV1: %v", err)
	}
	return descriptor
}

func releaseProgramForAllocPlanTest(
	t *testing.T,
) (*plir.Program, releasecontract.ReleaseBindingV1) {
	t.Helper()
	right := releaseAllocationDescriptorForAllocPlanTest(t, "1")
	left := releaseAllocationDescriptorForAllocPlanTest(t, "2")
	root, err := releasecontract.FinalizeReleaseDescriptorV1(
		releasecontract.ReleaseDescriptorV1{
			Schema:         releasecontract.ReleaseDescriptorSchemaV1,
			OwnershipClass: releasecontract.ReleaseSemanticOwned,
			Layout: releasecontract.ReleaseLayoutShapeV1{
				Kind:    releasecontract.ReleaseLayoutStruct,
				ShapeID: "shape:sha256:" + strings.Repeat("3", 64),
				Arity:   2,
			},
			Action: releasecontract.ReleaseActionV1{
				Kind: releasecontract.ReleaseActionChildren,
			},
			Children: []releasecontract.ReleaseChildV1{
				{
					Path:         "right",
					DescriptorID: right.ID,
					Guards: []releasecontract.ReleaseGuardV1{{
						ID:        "right.guard",
						Kind:      releasecontract.ReleaseGuardDropFlagSet,
						ValuePath: "right",
						FlagID:    "right.initialized",
					}},
				},
				{Path: "left", DescriptorID: left.ID},
			},
			EarlyReleaseSafe: true,
		},
	)
	if err != nil {
		t.Fatalf("FinalizeReleaseDescriptorV1(root): %v", err)
	}
	pool, err := releasecontract.FinalizeReleaseDescriptorPoolV1(
		[]releasecontract.ReleaseDescriptorV1{root, left, right},
	)
	if err != nil {
		t.Fatalf("FinalizeReleaseDescriptorPoolV1: %v", err)
	}
	binding, err := releasecontract.FinalizeReleaseBindingV1(
		releasecontract.ReleaseBindingV1{
			ID:           "binding:main:value:0",
			FunctionID:   "main",
			ValueID:      "alloc_intent:xs",
			BirthID:      "alloc.value:output:0",
			TypeName:     "[]u8",
			DescriptorID: root.ID,
			Tokens: []releasecontract.ReleaseTokenBindingV1{
				{
					LeafPath:     "right",
					TokenOrdinal: 0,
					TokenValueID: "token.right",
					Allocation: releasecontract.ReleaseAllocationRefV1{
						Kind:              releasecontract.ReleaseAllocationIntent,
						AllocationValueID: "alloc_intent:xs",
					},
				},
				{
					LeafPath:     "left",
					TokenOrdinal: 1,
					TokenValueID: "token.left",
					Allocation: releasecontract.ReleaseAllocationRefV1{
						Kind: releasecontract.ReleaseAllocationInherited,
					},
				},
			},
			DropFlags: []releasecontract.ReleaseDropFlagBindingV1{{
				ValuePath:    "right",
				FlagID:       "right.initialized",
				Mode:         releasecontract.ReleaseDropFlagBitset,
				StateValueID: "drop.state",
				BitIndex:     7,
			}},
		},
		pool,
	)
	if err != nil {
		t.Fatalf("FinalizeReleaseBindingV1: %v", err)
	}
	prog := t05SyntheticProgram("main", plir.EscapeNoEscape)
	prog.Schema = plir.PLIRSchemaV3
	prog.MemoryCallABI = plir.MemoryCallABIContractV3
	prog.ReleaseABI = releasecontract.ReleaseABIV1
	prog.ReleaseDescriptorPool = pool
	prog.Funcs[0].ReleaseBindings = []releasecontract.ReleaseBindingV1{binding}
	prog.Funcs[0].Summary = authenticatedScalarSummaryForAllocPlanTest(t, "main")
	prog.Funcs[0].Values = append(prog.Funcs[0].Values,
		plir.Value{
			ID:   "token.right",
			Kind: plir.ValueOwnerToken,
			Type: "u64",
			Lifetime: plir.Lifetime{
				Birth: binding.BirthID,
				Owner: binding.ValueID,
			},
		},
		plir.Value{
			ID:   "token.left",
			Kind: plir.ValueOwnerToken,
			Type: "u64",
			Lifetime: plir.Lifetime{
				Birth: binding.BirthID,
				Owner: binding.ValueID,
			},
		},
		plir.Value{
			ID:   "drop.state",
			Kind: plir.ValueDropState,
			Type: "u64",
			Lifetime: plir.Lifetime{
				Birth: binding.BirthID,
				Owner: binding.ValueID,
			},
		},
	)
	prog.Funcs[0].Ops = []plir.Operation{
		{
			ID:      "alloc.value",
			Kind:    plir.OpAllocIntent,
			Block:   "entry",
			Outputs: []string{"alloc_intent:xs"},
			ReleaseUses: []plir.ReleaseUseV1{{
				Role:         plir.ReleaseUseProduce,
				BindingID:    binding.ID,
				DescriptorID: root.ID,
				GuardIDs:     []string{"right.guard"},
			}},
		},
		{
			ID:     "drop.value",
			Kind:   plir.OpRelease,
			Block:  "entry",
			Source: "test:2",
			Inputs: []string{"alloc_intent:xs"},
			ReleaseUses: []plir.ReleaseUseV1{{
				Role:         plir.ReleaseUseDrop,
				BindingID:    binding.ID,
				DescriptorID: root.ID,
				GuardIDs:     []string{"right.guard"},
			}},
		},
	}
	prog.Funcs[0].Blocks[0].Ops = []string{"alloc.value", "drop.value"}
	return prog, binding
}

func authenticatedScalarSummaryForAllocPlanTest(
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

func findReleasePlanByRole(
	t *testing.T,
	plan *Plan,
	role plir.ReleaseUseRole,
) ReleasePlanV1 {
	t.Helper()
	for _, function := range plan.Functions {
		for _, release := range function.Releases {
			if release.Role == role {
				return release
			}
		}
	}
	t.Fatalf("missing release plan role %q: %#v", role, plan.Functions)
	return ReleasePlanV1{}
}

func releaseAllocationDescriptorForAllocPlanTest(
	t *testing.T,
	digit string,
) releasecontract.ReleaseDescriptorV1 {
	t.Helper()
	descriptor, err := releasecontract.FinalizeReleaseDescriptorV1(
		releasecontract.ReleaseDescriptorV1{
			Schema:         releasecontract.ReleaseDescriptorSchemaV1,
			OwnershipClass: releasecontract.ReleaseSemanticOwned,
			Layout: releasecontract.ReleaseLayoutShapeV1{
				Kind:    releasecontract.ReleaseLayoutAllocation,
				ShapeID: "shape:sha256:" + strings.Repeat(digit, 64),
			},
			Action: releasecontract.ReleaseActionV1{
				Kind: releasecontract.ReleaseActionAllocation,
			},
			EarlyReleaseSafe: true,
		},
	)
	if err != nil {
		t.Fatalf("FinalizeReleaseDescriptorV1: %v", err)
	}
	return descriptor
}

func buildReleasePlanForTest(t *testing.T, prog *plir.Program) *Plan {
	t.Helper()
	plan, err := buildReleasePlanForTestResult(t, prog)
	if err != nil {
		t.Fatalf("build release plan: %v", err)
	}
	return plan
}

func buildReleasePlanForTestResult(t *testing.T, prog *plir.Program) (*Plan, error) {
	t.Helper()
	graph, err := fromplir.Build("program:release-test", prog)
	if err != nil {
		return nil, err
	}
	if err := graph.AdvanceTo(memoryfacts.StagePLIR); err != nil {
		return nil, err
	}
	snapshot, err := graph.Snapshot()
	if err != nil {
		return nil, err
	}
	return Build(Input{Program: prog, Snapshot: snapshot})
}

func releaseDescriptorOnlySnapshotForAllocPlanTest(
	t *testing.T,
	prog *plir.Program,
	validateDescriptors bool,
) memoryfacts.Snapshot {
	t.Helper()
	graph := memoryfacts.NewGraph("program:release-descriptor-only")
	if err := graph.AdvanceTo(memoryfacts.StagePLIR); err != nil {
		t.Fatalf("AdvanceTo: %v", err)
	}
	if _, err := graph.AddFact(memoryfacts.Fact{
		ID:               "fact:allocation",
		FunctionID:       "main",
		ValueID:          "alloc_intent:xs",
		SiteID:           "test:1",
		SourceSpan:       "test:1",
		TypeName:         "[]u8",
		ProvenanceClass:  memoryfacts.ProvenanceSafeOwned,
		UnsafeClass:      memoryfacts.UnsafeSafe,
		EscapeState:      memoryfacts.EscapeNoEscape,
		AliasState:       memoryfacts.AliasUnique,
		AllocationSiteID: "core.make_u8",
		SourceStage:      memoryfacts.StagePLIR,
		Claim:            memoryfacts.ClaimOwned,
	}); err != nil {
		t.Fatalf("AddFact(allocation): %v", err)
	}
	for _, descriptor := range prog.ReleaseDescriptorPool.Descriptors {
		id, err := graph.AddFact(memoryfacts.Fact{
			ID:                  memoryfacts.FactID("fact:descriptor:" + descriptor.ID),
			ContractSchema:      prog.ReleaseABI,
			ContractDigest:      prog.ReleaseDescriptorPool.Digest,
			TypeName:            string(descriptor.Layout.Kind),
			ProvenanceClass:     memoryfacts.ProvenanceSafeOwned,
			UnsafeClass:         memoryfacts.UnsafeSafe,
			AliasState:          memoryfacts.AliasUnique,
			ReleaseDescriptorID: descriptor.ID,
			ReleaseAction:       string(descriptor.Action.Kind),
			ReleaseGuardIDs:     descriptorGuardIDsForAllocPlanTest(descriptor),
			EarlyReleaseSafe:    descriptor.EarlyReleaseSafe,
			SourceStage:         memoryfacts.StagePLIR,
			Claim:               memoryfacts.ClaimReleaseDescriptor,
		})
		if err != nil {
			t.Fatalf("AddFact(descriptor): %v", err)
		}
		if validateDescriptors {
			if err := graph.MarkValidated(id, "release_descriptor_test_v1"); err != nil {
				t.Fatalf("MarkValidated(descriptor): %v", err)
			}
		}
	}
	snapshot, err := graph.Snapshot()
	if err != nil {
		t.Fatalf("Snapshot: %v", err)
	}
	return snapshot
}

func descriptorGuardIDsForAllocPlanTest(
	descriptor releasecontract.ReleaseDescriptorV1,
) []string {
	var out []string
	for _, guard := range descriptor.Guards {
		out = append(out, guard.ID)
	}
	for _, child := range descriptor.Children {
		for _, guard := range child.Guards {
			out = append(out, guard.ID)
		}
	}
	return out
}
