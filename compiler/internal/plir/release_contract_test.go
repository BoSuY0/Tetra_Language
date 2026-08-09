package plir

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/semantics"
)

func TestVerifyProgramAcceptsReleaseDescriptorPoolAndBinding(t *testing.T) {
	prog := validReleaseProgramForTest(t)
	if err := VerifyProgram(&prog); err != nil {
		t.Fatalf("VerifyProgram: %v", err)
	}
}

func TestVerifyProgramRejectsUnknownReleaseDescriptorReferences(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*Program)
		want   string
	}{
		{
			name: "binding descriptor",
			mutate: func(prog *Program) {
				prog.Funcs[0].ReleaseBindings[0].DescriptorID =
					"release:sha256:" + strings.Repeat("9", 64)
			},
			want: "unknown descriptor",
		},
		{
			name: "summary descriptor",
			mutate: func(prog *Program) {
				prog.Funcs[0].Summary.ReturnReleaseDescriptor.DescriptorID =
					"release:sha256:" + strings.Repeat("8", 64)
			},
			want: "return release descriptor",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			prog := validReleaseProgramForTest(t)
			test.mutate(&prog)
			err := VerifyProgram(&prog)
			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("VerifyProgram error = %v, want containing %q", err, test.want)
			}
		})
	}
}

func TestVerifyProgramRejectsReleaseABIMismatch(t *testing.T) {
	prog := validReleaseProgramForTest(t)
	prog.ReleaseABI = "tetra.release-abi.v0"
	err := VerifyProgram(&prog)
	if err == nil || !strings.Contains(err.Error(), "release ABI") {
		t.Fatalf("VerifyProgram error = %v, want release ABI rejection", err)
	}
}

func TestVerifyProgramRequiresDescriptorScopedReleaseGuards(t *testing.T) {
	tests := []struct {
		name   string
		guards []string
	}{
		{name: "missing", guards: nil},
		{name: "foreign", guards: []string{"guard.foreign"}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			prog := guardedReleaseProgramForTest(t)
			prog.Funcs[0].Ops[0].ReleaseUses[0].GuardIDs = test.guards
			err := VerifyProgram(&prog)
			if err == nil || !strings.Contains(err.Error(), "guard") {
				t.Fatalf("VerifyProgram error = %v, want scoped guard rejection", err)
			}
		})
	}
}

func TestVerifyProgramRejectsPhantomBindingValueAndMismatchedRole(t *testing.T) {
	t.Run("phantom binding value", func(t *testing.T) {
		prog := validReleaseProgramForTest(t)
		binding := prog.Funcs[0].ReleaseBindings[0]
		binding.ValueID = "missing"
		binding, err := releasecontract.FinalizeReleaseBindingV1(
			binding,
			prog.ReleaseDescriptorPool,
		)
		if err != nil {
			t.Fatalf("FinalizeReleaseBindingV1: %v", err)
		}
		prog.Funcs[0].ReleaseBindings[0] = binding
		prog.Funcs[0].Ops[0].ReleaseUses[0].BindingID = binding.ID
		err = VerifyProgram(&prog)
		if err == nil || !strings.Contains(err.Error(), "missing value") {
			t.Fatalf("VerifyProgram error = %v, want missing value rejection", err)
		}
	})

	t.Run("produce on drop", func(t *testing.T) {
		prog := validReleaseProgramForTest(t)
		prog.Funcs[0].Ops[0].ReleaseUses[0].Role = ReleaseUseProduce
		err := VerifyProgram(&prog)
		if err == nil || !strings.Contains(err.Error(), "role") {
			t.Fatalf("VerifyProgram error = %v, want role rejection", err)
		}
	})
}

func TestVerifyProgramTreatsCleanupReleaseFieldsAsABIMetadata(t *testing.T) {
	prog := &Program{Schema: PLIRSchemaV3, MemoryCallABI: MemoryCallABIContractV3, Funcs: []Function{{
		Name: "main",
		CleanupPlan: []CleanupAction{{
			Kind:                "release_owned",
			Source:              "return@test:1",
			ReleaseBindingID:    "binding:main:value",
			ReleaseDescriptorID: "release:descriptor",
		}},
	}}}
	err := VerifyProgram(prog)
	if err == nil || !strings.Contains(err.Error(), "release ABI") {
		t.Fatalf("VerifyProgram error = %v, want release ABI rejection", err)
	}
}

func validReleaseProgramForTest(t *testing.T) Program {
	t.Helper()
	descriptor, err := releasecontract.FinalizeReleaseDescriptorV1(
		releasecontract.ReleaseDescriptorV1{
			Schema:         releasecontract.ReleaseDescriptorSchemaV1,
			OwnershipClass: releasecontract.ReleaseSemanticOwned,
			Layout: releasecontract.ReleaseLayoutShapeV1{
				Kind:    releasecontract.ReleaseLayoutIsland,
				ShapeID: "shape:sha256:" + strings.Repeat("1", 64),
			},
			Action: releasecontract.ReleaseActionV1{
				Kind: releasecontract.ReleaseActionIsland,
			},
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
			ID:           "binding:main:island:0",
			FunctionID:   "main",
			ValueID:      "island",
			BirthID:      "entry:param:island",
			TypeName:     "island",
			DescriptorID: descriptor.ID,
		},
		pool,
	)
	if err != nil {
		t.Fatalf("FinalizeReleaseBindingV1: %v", err)
	}
	summary := releaseSummaryForDescriptorTest(t, descriptor.ID)
	return Program{
		Schema:                PLIRSchemaV3,
		MemoryCallABI:         MemoryCallABIContractV3,
		ReleaseABI:            releasecontract.ReleaseABIV1,
		ReleaseDescriptorPool: pool,
		Funcs: []Function{{
			Name:            "main",
			ReleaseBindings: []releasecontract.ReleaseBindingV1{binding},
			Values: []Value{{
				ID:   "island",
				Kind: ValueParam,
				Type: "island",
			}},
			Ops: []Operation{{
				ID:     "drop.island",
				Kind:   OpRelease,
				Inputs: []string{"island"},
				ReleaseUses: []ReleaseUseV1{{
					Role:         ReleaseUseDrop,
					BindingID:    binding.ID,
					DescriptorID: descriptor.ID,
				}},
			}},
			Summary: summary,
		}},
	}
}

func releaseSummaryForDescriptorTest(
	t *testing.T,
	descriptorID string,
) *FunctionSummary {
	t.Helper()
	ref := releasecontract.ReleaseDescriptorRefV1{
		Kind:         releasecontract.DescriptorRefConcrete,
		DescriptorID: descriptorID,
	}
	summary, err := FunctionSummaryFromFuncSig("main", semantics.FuncSig{
		ParamNames:              []string{"island"},
		ParamTypes:              []string{"island"},
		ParamOwnership:          []string{"consume"},
		ParamReleaseDescriptors: []*releasecontract.ReleaseDescriptorRefV1{&ref},
		ParamSlots:              1,
		ReturnType:              "island",
		ReturnSlots:             1,
		ReturnRegionParam:       semantics.SummaryParamNone,
		ReturnResourceParam:     semantics.SummaryParamNone,
		ReturnReleaseDescriptor: &ref,
	})
	if err != nil {
		t.Fatalf("FunctionSummaryFromFuncSig: %v", err)
	}
	return summary
}

func guardedReleaseProgramForTest(t *testing.T) Program {
	t.Helper()
	prog := validReleaseProgramForTest(t)
	descriptor := prog.ReleaseDescriptorPool.Descriptors[0]
	descriptor.Guards = []releasecontract.ReleaseGuardV1{{
		ID:        "guard.required",
		Kind:      releasecontract.ReleaseGuardOptionalPresent,
		ValuePath: "value",
	}}
	var err error
	descriptor, err = releasecontract.FinalizeReleaseDescriptorV1(descriptor)
	if err != nil {
		t.Fatalf("FinalizeReleaseDescriptorV1: %v", err)
	}
	pool, err := releasecontract.FinalizeReleaseDescriptorPoolV1(
		[]releasecontract.ReleaseDescriptorV1{descriptor},
	)
	if err != nil {
		t.Fatalf("FinalizeReleaseDescriptorPoolV1: %v", err)
	}
	binding := prog.Funcs[0].ReleaseBindings[0]
	binding.DescriptorID = descriptor.ID
	binding, err = releasecontract.FinalizeReleaseBindingV1(binding, pool)
	if err != nil {
		t.Fatalf("FinalizeReleaseBindingV1: %v", err)
	}
	prog.ReleaseDescriptorPool = pool
	prog.Funcs[0].ReleaseBindings[0] = binding
	prog.Funcs[0].Summary = releaseSummaryForDescriptorTest(t, descriptor.ID)
	prog.Funcs[0].Ops[0].ReleaseUses[0] = ReleaseUseV1{
		Role:         ReleaseUseDrop,
		BindingID:    binding.ID,
		DescriptorID: descriptor.ID,
		GuardIDs:     []string{"guard.required"},
	}
	return prog
}
