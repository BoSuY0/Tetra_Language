package memory_test

import (
	"crypto/sha256"
	"reflect"
	"strings"
	"testing"

	compiler "tetra_language/compiler"
	"tetra_language/compiler/internal/allocplan"
	"tetra_language/compiler/internal/cache"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/lower"
	"tetra_language/compiler/internal/memoryfacts"
	"tetra_language/compiler/internal/memorypipeline"
	"tetra_language/compiler/internal/plir"
	"tetra_language/compiler/internal/releasecontract"
)

func TestReleaseMetadataPublicLoweringUsesAuthenticatedSnapshotPlan(
	t *testing.T,
) {
	t.Parallel()
	checked := checkMemoryProgram(t, `
func dispose(value: consume island) -> Int:
    drop(value)
    return 0

func main() -> Int:
    return 0
`)
	state, err := memorypipeline.Build(checked, memorypipeline.Options{
		AllocPlan: allocplan.Options{},
	})
	if err != nil {
		t.Fatalf("Build memory pipeline: %v", err)
	}
	descriptor, binding, release := releaseMetadataAuthorityForTest(t, state)
	snapshot, err := state.Snapshot()
	if err != nil {
		t.Fatalf("Snapshot: %v", err)
	}
	evidence, err := snapshot.ResolveRelease(memoryfacts.ReleaseBindingKey{
		FunctionID: "dispose",
		BindingID:  binding.ID,
	})
	if err != nil {
		t.Fatalf("ResolveRelease: %v", err)
	}
	if evidence.BindingDigest != binding.Digest ||
		evidence.DescriptorID != descriptor.ID ||
		evidence.Action != string(descriptor.Action.Kind) ||
		len(evidence.SourceFactIDs) == 0 {
		t.Fatalf("snapshot release evidence = %#v", evidence)
	}
	for _, factID := range evidence.SourceFactIDs {
		fact, ok := snapshot.Fact(factID)
		if !ok || fact.ValidationState != memoryfacts.ValidationPass ||
			strings.TrimSpace(fact.ValidatorName) == "" {
			t.Fatalf("release source fact %q is not authenticated: %#v", factID, fact)
		}
	}

	program, err := compiler.Lower(checked)
	if err != nil {
		t.Fatalf("Lower: %v", err)
	}
	assertPublicReleasePlanForTest(
		t,
		findReleaseMetadataIRFunc(t, program.Funcs, "dispose"),
		release,
	)

	moduleFuncs, err := compiler.LowerModule(checked, "")
	if err != nil {
		t.Fatalf("LowerModule: %v", err)
	}
	assertPublicReleasePlanForTest(t, findReleaseMetadataIRFunc(t, moduleFuncs, "dispose"), release)

	modules, err := compiler.LowerModules(checked)
	if err != nil {
		t.Fatalf("LowerModules: %v", err)
	}
	assertPublicReleasePlanForTest(t, findReleaseMetadataIRFunc(t, modules[""], "dispose"), release)
}

func TestReleaseMetadataSnapshotRejectsProofFreeReleaseFacts(t *testing.T) {
	t.Parallel()
	graph := memoryfacts.NewGraph("proof-free-release")
	fact := memoryfacts.Fact{
		ID:                   "release:binding:proof-free",
		FunctionID:           "dispose",
		ValueID:              "param:value",
		SourceStage:          memoryfacts.StagePLIR,
		ProvenanceClass:      memoryfacts.ProvenanceSafeOwned,
		UnsafeClass:          memoryfacts.UnsafeSafe,
		AliasState:           memoryfacts.AliasUnique,
		Claim:                memoryfacts.ClaimReleaseBinding,
		ReleaseBindingID:     "binding:dispose:value",
		ReleaseBindingDigest: "release-binding:sha256:proof-free",
		ReleaseDescriptorID:  "release:sha256:proof-free",
		ReleaseValueID:       "param:value",
		ReleaseBirthID:       "entry:param:value",
		ReleaseAction:        "release_island",
	}
	if _, err := graph.AddFact(fact); err != nil {
		t.Fatalf("AddFact: %v", err)
	}
	snapshot, err := graph.Snapshot()
	if err != nil {
		t.Fatalf("Snapshot: %v", err)
	}
	_, err = snapshot.ResolveRelease(memoryfacts.ReleaseBindingKey{
		FunctionID: "dispose",
		BindingID:  fact.ReleaseBindingID,
	})
	if err == nil || !strings.Contains(err.Error(), "not validated") {
		t.Fatalf("ResolveRelease proof-free error = %v", err)
	}
}

func TestReleaseMetadataPublicLoweringDoesNotInferConsumedPointerOwner(
	t *testing.T,
) {
	t.Parallel()
	checked := checkMemoryProgram(t, `
func sink(value: consume ptr) -> Int:
    return 0

func main() -> Int:
    return 0
`)
	program, err := compiler.Lower(checked)
	if err != nil {
		t.Fatalf("Lower: %v", err)
	}
	sink := findReleaseMetadataIRFunc(t, program.Funcs, "sink")
	if len(sink.OwnedParams) != 0 {
		t.Fatalf("consume ptr inferred owned parameters: %#v", sink.OwnedParams)
	}
	for _, instr := range sink.Instrs {
		if instr.Kind == ir.IRDropOwned || instr.Kind == ir.IRReleaseAllocation {
			t.Fatalf("consume ptr inferred cleanup: %#v", sink.Instrs)
		}
	}
}

func TestReleaseMetadataPublicOwnedSliceCleanupUsesExactPlanToken(
	t *testing.T,
) {
	t.Parallel()
	checked := checkMemoryProgram(t, `
func main() -> Int
uses alloc, mem:
    let bytes: []u8 = core.make_u8(16)
    drop(bytes)
    return 0
`)
	program, err := compiler.Lower(checked)
	if err != nil {
		t.Fatalf("Lower: %v", err)
	}
	main := findReleaseMetadataIRFunc(t, program.Funcs, "main")
	birthIndex := -1
	dropIndex := -1
	for index, instr := range main.Instrs {
		switch instr.Kind {
		case ir.IRMakeSliceU8:
			birthIndex = index
		case ir.IRDropOwned:
			dropIndex = index
		}
	}
	if birthIndex < 0 || dropIndex < 0 || dropIndex+1 >= len(main.Instrs) ||
		main.Instrs[dropIndex+1].Kind != ir.IRReleaseAllocation {
		t.Fatalf("owned slice lacks birth/drop/release chain: %#v", main.Instrs)
	}
	birth := main.Instrs[birthIndex]
	drop := main.Instrs[dropIndex]
	release := main.Instrs[dropIndex+1]
	for name, instr := range map[string]ir.IRInstr{
		"birth": birth,
		"drop":  drop,
		"free":  release,
	} {
		if instr.ReleasePlan.PlanID == "" ||
			instr.ReleasePlan.PlanDigest == "" ||
			instr.ReleasePlan.BindingID == "" ||
			instr.ReleasePlan.BindingDigest == "" ||
			instr.ReleasePlan.DescriptorID == "" ||
			!instr.HasOwnerToken {
			t.Fatalf("%s has unauthenticated release metadata: %#v", name, instr)
		}
	}
	if birth.OwnerTokenLocal != drop.OwnerTokenLocal ||
		drop.OwnerTokenLocal != release.OwnerTokenLocal ||
		drop.ReleasePlan != release.ReleasePlan ||
		birth.ReleasePlan.BindingID != drop.ReleasePlan.BindingID ||
		birth.ReleasePlan.DescriptorID != drop.ReleasePlan.DescriptorID {
		t.Fatalf(
			"owned slice release identity diverged: birth=%#v drop=%#v free=%#v",
			birth,
			drop,
			release,
		)
	}
}

func TestReleaseMetadataCompilerArtifactsBindPlanAndLoweringDigests(
	t *testing.T,
) {
	t.Parallel()
	checked := checkMemoryProgram(t, `
func dispose(value: consume island) -> Int:
    drop(value)
    return 0

func main() -> Int:
    return 0
`)
	state, err := memorypipeline.Build(checked, memorypipeline.Options{
		AllocPlan: allocplan.Options{},
	})
	if err != nil {
		t.Fatalf("Build memory pipeline: %v", err)
	}
	planDigest, err := state.ModulePlanDigest("")
	if err != nil {
		t.Fatalf("ModulePlanDigest: %v", err)
	}
	lowered, err := lower.LowerPlannedProgram(
		checked,
		state.Plan,
		lower.Options{CanonicalReleaseLowering: true},
	)
	if err != nil {
		t.Fatalf("LowerPlannedProgram: %v", err)
	}
	loweringDigest, err := lowered.ModuleLoweringDigest("")
	if err != nil {
		t.Fatalf("ModuleLoweringDigest: %v", err)
	}
	if !strings.HasPrefix(planDigest, "memory-plan:sha256:") ||
		!strings.HasPrefix(loweringDigest, "lowering:sha256:") {
		t.Fatalf("release artifact digests = %q/%q", planDigest, loweringDigest)
	}

	profile, err := tobj.NewObjectRequirementProfileV1(
		"linux-x64",
		tobj.ObjectRequirementUsesMemoryV1,
	)
	if err != nil {
		t.Fatalf("NewObjectRequirementProfileV1: %v", err)
	}
	object := &tobj.Object{
		Target:               "linux-x64",
		Module:               "release.metadata",
		CompilerVersion:      "v1-021-test",
		PublicAPIHash:        "sha256:release-metadata-test",
		MemoryPlanSchema:     tobj.MemoryPlanSchemaV2,
		MemoryPlanDigest:     planDigest,
		MemoryLoweringSchema: tobj.MemoryLoweringSchemaV2,
		MemoryLoweringDigest: loweringDigest,
		RequirementProfile:   &profile,
		SrcHash:              sha256.Sum256([]byte("release metadata source")),
		WorldSigHash:         sha256.Sum256([]byte("release metadata world")),
	}
	raw, err := tobj.MarshalObject(object)
	if err != nil {
		t.Fatalf("MarshalObject: %v", err)
	}
	decoded, err := tobj.ParseObject(raw)
	if err != nil {
		t.Fatalf("ParseObject: %v", err)
	}
	if decoded.MemoryPlanDigest != planDigest ||
		decoded.MemoryLoweringDigest != loweringDigest {
		t.Fatalf(
			"TOBJ release digests = %q/%q",
			decoded.MemoryPlanDigest,
			decoded.MemoryLoweringDigest,
		)
	}

	cacheRoot := t.TempDir()
	if err := cache.StoreCachedObject(
		cacheRoot,
		object.Target,
		"release-metadata",
		object,
	); err != nil {
		t.Fatalf("StoreCachedObject: %v", err)
	}
	load := func(expectedPlan, expectedLowering string) bool {
		t.Helper()
		_, hit, err := cache.LoadCachedObject(
			cacheRoot,
			object.Target,
			"release-metadata",
			object.Module,
			object.SrcHash,
			object.WorldSigHash,
			expectedPlan,
			expectedLowering,
			profile,
		)
		if err != nil {
			t.Fatalf("LoadCachedObject: %v", err)
		}
		return hit
	}
	if !load(planDigest, loweringDigest) {
		t.Fatal("exact release metadata did not hit the object cache")
	}
	if load(planDigest+":stale", loweringDigest) ||
		load(planDigest, loweringDigest+":stale") {
		t.Fatal("cache accepted stale release plan or lowering identity")
	}
}

func TestReleaseMetadataPublicLoweringRejectsUnsupportedLifecycleWithoutFallback(
	t *testing.T,
) {
	t.Parallel()
	checked := checkMemoryProgram(t, `
func dispose(value: consume island, flag: Int) -> Int:
    if flag == 0:
        drop(value)
        return 0
    else:
        drop(value)
        return 1

func main() -> Int:
    return 0
`)
	_, err := compiler.Lower(checked)
	if err == nil || !strings.Contains(
		err.Error(),
		plir.ReleaseLifecycleUnsupportedControlFlowReasonV1,
	) {
		t.Fatalf("public Lower error = %v, want authenticated CFG rejection", err)
	}
}

func releaseMetadataAuthorityForTest(
	t *testing.T,
	state *memorypipeline.State,
) (
	releasecontract.ReleaseDescriptorV1,
	releasecontract.ReleaseBindingV1,
	allocplan.ReleasePlanV1,
) {
	t.Helper()
	if state == nil || state.PLIR == nil || state.Plan == nil {
		t.Fatalf("incomplete memory state: %#v", state)
	}
	if state.PLIR.ReleaseABI != releasecontract.ReleaseABIV1 ||
		state.Plan.ReleaseABI != releasecontract.ReleaseABIV1 ||
		state.PLIR.ReleaseDescriptorPool.Digest == "" ||
		state.PLIR.ReleaseDescriptorPool.Digest != state.Plan.ReleaseDescriptorPool.Digest {
		t.Fatalf(
			"release ABI/pool identity did not propagate: plir=%#v plan=%#v",
			state.PLIR,
			state.Plan,
		)
	}
	if len(state.PLIR.ReleaseDescriptorPool.Descriptors) != 1 {
		t.Fatalf("release descriptors = %#v", state.PLIR.ReleaseDescriptorPool.Descriptors)
	}
	descriptor := state.PLIR.ReleaseDescriptorPool.Descriptors[0]
	if err := releasecontract.ValidateReleaseDescriptorV1(descriptor); err != nil {
		t.Fatalf("ValidateReleaseDescriptorV1: %v", err)
	}
	var binding releasecontract.ReleaseBindingV1
	for _, function := range state.PLIR.Funcs {
		if function.Name == "dispose" && len(function.ReleaseBindings) == 1 {
			binding = function.ReleaseBindings[0]
			break
		}
	}
	if binding.ID == "" || binding.Digest == "" ||
		binding.DescriptorID != descriptor.ID {
		t.Fatalf("PLIR release binding = %#v; descriptor = %#v", binding, descriptor)
	}
	if err := releasecontract.ValidateReleaseBindingV1(
		binding,
		state.PLIR.ReleaseDescriptorPool,
	); err != nil {
		t.Fatalf("ValidateReleaseBindingV1: %v", err)
	}
	var release allocplan.ReleasePlanV1
	for _, function := range state.Plan.Functions {
		if function.Name != "dispose" {
			continue
		}
		if len(function.ReleaseBindings) != 1 ||
			!reflect.DeepEqual(function.ReleaseBindings[0], binding) {
			t.Fatalf(
				"allocation-plan release binding = %#v, want %#v",
				function.ReleaseBindings,
				binding,
			)
		}
		for _, candidate := range function.Releases {
			if candidate.Role == plir.ReleaseUseDrop {
				release = candidate
				break
			}
		}
	}
	if release.ID == "" || release.Digest == "" ||
		release.BindingID != binding.ID ||
		release.BindingDigest != binding.Digest ||
		release.DescriptorID != descriptor.ID {
		t.Fatalf("allocation release plan = %#v", release)
	}
	if err := allocplan.ValidateReleasePlanV1(release); err != nil {
		t.Fatalf("ValidateReleasePlanV1: %v", err)
	}
	return descriptor, binding, release
}

func assertPublicReleasePlanForTest(
	t *testing.T,
	function ir.IRFunc,
	release allocplan.ReleasePlanV1,
) {
	t.Helper()
	want := ir.IRReleasePlanRefV1{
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
	dropIndex := -1
	for index, instr := range function.Instrs {
		if instr.Kind == ir.IRDropOwned {
			dropIndex = index
			break
		}
	}
	if dropIndex < 0 || dropIndex+1 >= len(function.Instrs) ||
		function.Instrs[dropIndex+1].Kind != ir.IRIslandFree {
		t.Fatalf("%s lacks exact drop/island_free pair: %#v", function.Name, function.Instrs)
	}
	if function.Instrs[dropIndex].ReleasePlan != want ||
		function.Instrs[dropIndex+1].ReleasePlan != want {
		t.Fatalf(
			"%s public release refs = %#v/%#v, want %#v",
			function.Name,
			function.Instrs[dropIndex].ReleasePlan,
			function.Instrs[dropIndex+1].ReleasePlan,
			want,
		)
	}
}

func findReleaseMetadataIRFunc(
	t *testing.T,
	functions []ir.IRFunc,
	name string,
) ir.IRFunc {
	t.Helper()
	for _, function := range functions {
		if function.Name == name {
			return function
		}
	}
	t.Fatalf("missing lowered function %q in %#v", name, functions)
	return ir.IRFunc{}
}
