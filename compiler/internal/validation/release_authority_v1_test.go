package validation

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/ir"
)

// releaseAuthorityFuncV1 is a function whose body carries two release events:
// one drop annotated with a canonical release plan, and the allocation release
// that follows it. The surrounding loads and stores are ordinary scalar work.
func releaseAuthorityFuncV1() ir.IRFunc {
	plan := ir.IRReleasePlanRefV1{
		PlanID:           "plan:main",
		PlanDigest:       "sha256:plan",
		ActionID:         "action:drop:1",
		ActionSource:     "main.tetra:3:5",
		Role:             "drop",
		BindingID:        "binding:main:op1:output:0",
		BindingDigest:    "sha256:binding",
		DescriptorID:     "descriptor:owned-slice",
		DescriptorAction: "drop",
	}
	return ir.IRFunc{
		Name:        "main",
		LocalSlots:  4,
		ReturnSlots: 1,
		OwnedParams: []ir.IROwnedParam{{
			Local:       0,
			ReleaseKind: ir.IRReleaseKindMemoryRuntimeV2,
		}},
		Instrs: []ir.IRInstr{
			{Kind: ir.IRLoadLocal, Local: 1},
			{Kind: ir.IRStoreLocal, Local: 2},
			{Kind: ir.IRLoadLocal, Local: 1},
			{
				Kind:          ir.IRDropOwned,
				Local:         1,
				ReleaseKind:   ir.IRReleaseKindMemoryRuntimeV2,
				ReleasePlan:   plan,
				HasOwnerToken: true,
			},
			{
				Kind:        ir.IRReleaseAllocation,
				Local:       1,
				ReleaseKind: ir.IRReleaseKindMemoryRuntimeV2,
				ReleasePlan: plan,
			},
			{Kind: ir.IRConstI32, Imm: 0},
			{Kind: ir.IRReturn},
		},
	}
}

// releaseAuthorityVerifiableFuncV1 is the same body without owned entry
// parameters, so the IR verifier accepts it and the translation gate can be
// exercised end to end.
func releaseAuthorityVerifiableFuncV1() ir.IRFunc {
	fn := releaseAuthorityFuncV1()
	fn.OwnedParams = nil
	return fn
}

func releaseAuthorityProgramV1(fn ir.IRFunc) *ir.IRProgram {
	return &ir.IRProgram{MainIndex: 0, MainName: fn.Name, Funcs: []ir.IRFunc{fn}}
}

func withInstrsV1(fn ir.IRFunc, instrs []ir.IRInstr) ir.IRFunc {
	fn.Instrs = instrs
	return fn
}

// A pass may rewrite scalar work around a release as freely as anywhere else.
func TestReleaseAuthorityAcceptsScalarRewriteAroundARelease(t *testing.T) {
	before := releaseAuthorityFuncV1()
	after := releaseAuthorityFuncV1()
	after.Instrs = append(
		[]ir.IRInstr{{Kind: ir.IRConstI32, Imm: 7}, {Kind: ir.IRStoreLocal, Local: 3}},
		after.Instrs...,
	)
	if err := validateReleaseAuthorityV1(before, after); err != nil {
		t.Fatalf("scalar rewrite around a release: %v", err)
	}
}

// Every way a translation can touch the lifecycle has to be rejected, and each
// case is checked on its own so no single one can be carried by another.
func TestReleaseAuthorityRejectsEveryLifecycleRewrite(t *testing.T) {
	base := releaseAuthorityFuncV1()
	cases := []struct {
		name string
		want string
		make func() ir.IRFunc
	}{
		{
			name: "a release is dropped",
			want: "event count changed",
			make: func() ir.IRFunc {
				fn := releaseAuthorityFuncV1()
				return withInstrsV1(fn, append(
					append([]ir.IRInstr(nil), fn.Instrs[:4]...),
					fn.Instrs[5:]...,
				))
			},
		},
		{
			name: "a release is duplicated",
			want: "event count changed",
			make: func() ir.IRFunc {
				fn := releaseAuthorityFuncV1()
				return withInstrsV1(fn, append(
					append([]ir.IRInstr(nil), fn.Instrs...),
					fn.Instrs[4],
				))
			},
		},
		{
			name: "two releases are reordered",
			want: "changed at event 0",
			make: func() ir.IRFunc {
				fn := releaseAuthorityFuncV1()
				instrs := append([]ir.IRInstr(nil), fn.Instrs...)
				instrs[3], instrs[4] = instrs[4], instrs[3]
				return withInstrsV1(fn, instrs)
			},
		},
		{
			name: "a drop is re-pointed at another plan",
			want: "changed at event 0",
			make: func() ir.IRFunc {
				fn := releaseAuthorityFuncV1()
				instrs := append([]ir.IRInstr(nil), fn.Instrs...)
				instrs[3].ReleasePlan.BindingID = "binding:main:op2:output:0"
				return withInstrsV1(fn, instrs)
			},
		},
		{
			name: "a drop loses its owner token",
			want: "changed at event 0",
			make: func() ir.IRFunc {
				fn := releaseAuthorityFuncV1()
				instrs := append([]ir.IRInstr(nil), fn.Instrs...)
				instrs[3].HasOwnerToken = false
				return withInstrsV1(fn, instrs)
			},
		},
		{
			name: "the entry release authority changes",
			want: "entry release authority changed",
			make: func() ir.IRFunc {
				fn := releaseAuthorityFuncV1()
				fn.OwnedParams = nil
				return fn
			},
		},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			err := validateReleaseAuthorityV1(base, testCase.make())
			if err == nil {
				t.Fatalf("rewrite accepted, want %q", testCase.want)
			}
			if !strings.Contains(err.Error(), testCase.want) {
				t.Fatalf("error = %v, want it to contain %q", err, testCase.want)
			}
		})
	}
}

// A slot renumbering is the optimizer's business, not this check's: semantic
// local equivalence answers for what the slots hold.
func TestReleaseAuthorityIgnoresSlotRenumbering(t *testing.T) {
	before := releaseAuthorityFuncV1()
	after := releaseAuthorityFuncV1()
	for index := range after.Instrs {
		if after.Instrs[index].Local != 0 {
			after.Instrs[index].Local += 1
		}
	}
	if err := validateReleaseAuthorityV1(before, after); err != nil {
		t.Fatalf("slot renumbering: %v", err)
	}
}

// The predicate must not claim authority over ordinary scalar work, or every
// rewrite would be a lifecycle change.
func TestHasReleaseAuthorityV1CoversLifecycleInstructionsOnly(t *testing.T) {
	plain := []ir.IRInstr{
		{Kind: ir.IRConstI32, Imm: 1},
		{Kind: ir.IRLoadLocal, Local: 1},
		{Kind: ir.IRStoreLocal, Local: 2},
		{Kind: ir.IRAddI32},
		{Kind: ir.IRReturn},
	}
	for _, instr := range plain {
		if instr.HasReleaseAuthorityV1() {
			t.Fatalf("%v claims release authority", instr.Kind)
		}
	}
	bearing := []ir.IRInstr{
		{Kind: ir.IRDropOwned},
		{Kind: ir.IRReleaseAllocation},
		{Kind: ir.IRCall, HasOwnerToken: true},
		{Kind: ir.IRCall, HasConsumeOwnerToken: true},
		{Kind: ir.IRCall, ReleaseKind: ir.IRReleaseKindMemoryRuntimeV2},
		{Kind: ir.IRCall, ReleaseLeafPath: "pair.first"},
		{Kind: ir.IRCall, ReleaseLeafDescriptor: "descriptor:owned-slice"},
		{Kind: ir.IRCall, ReleasePlan: ir.IRReleasePlanRefV1{PlanID: "p"}},
		{Kind: ir.IRCall, ReleaseProducePlan: ir.IRReleasePlanRefV1{PlanID: "p"}},
		{Kind: ir.IRCall, ReleaseTransferPlan: ir.IRReleasePlanRefV1{PlanID: "p"}},
		{Kind: ir.IRCall, ReleaseConsumePlan: ir.IRReleasePlanRefV1{PlanID: "p"}},
	}
	for _, instr := range bearing {
		if !instr.HasReleaseAuthorityV1() {
			t.Fatalf("%+v does not claim release authority", instr)
		}
	}
}

// The check has to be reachable from the translation gate the optimizer runs,
// not only callable on its own.
func TestValidateTranslationRejectsADroppedRelease(t *testing.T) {
	before := releaseAuthorityProgramV1(releaseAuthorityVerifiableFuncV1())
	if _, err := ValidateTranslation(before, before); err != nil {
		t.Skipf("release authority fixture is not verifiable IR: %v", err)
	}
	fn := releaseAuthorityVerifiableFuncV1()
	// Replace the allocation release with a store: the same stack effect, so
	// the IR still verifies and only the lifecycle is poorer.
	fn.Instrs[4] = ir.IRInstr{Kind: ir.IRStoreLocal, Local: 3}
	_, err := ValidateTranslation(before, releaseAuthorityProgramV1(fn))
	if err == nil || !strings.Contains(err.Error(), "release authority") {
		t.Fatalf("ValidateTranslation error = %v, want a release authority error", err)
	}
}
