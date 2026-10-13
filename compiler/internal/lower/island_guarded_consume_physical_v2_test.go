package lower

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/allocplan"
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/memorypipeline"
	"tetra_language/compiler/internal/module"
	"tetra_language/compiler/internal/semantics"
)

const guardedConsumePhysicalSourceV2 = `enum Inner:
    case empty
    case held(island, []u8)
func take(value: consume Inner?) -> Int:
    return 0
func absent() -> Int
uses alloc, islands, mem:
    unsafe:
        let value: Inner? = none
        return take(value)
func main() -> Int uses alloc, islands, mem:
    return absent()
`

func guardedConsumePhysicalLowerSourceV2(t *testing.T, source string) (
	*semantics.CheckedProgram, *memorypipeline.State, *ProgramResult, string,
) {
	t.Helper()
	file, err := frontend.ParseFile([]byte(source), "guarded-physical.tetra")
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
	state, err := memorypipeline.Build(checked, memorypipeline.Options{Target: "linux-x64"})
	if err != nil {
		t.Fatal(err)
	}
	result, err := LowerPlannedProgram(checked, state.Plan, Options{
		Target: "linux-x64", CanonicalReleaseLowering: true,
		PhysicalOwnerTokenABI: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	return checked, state, result, file.Module
}

func guardedConsumePhysicalLowerV2(t *testing.T) (
	*semantics.CheckedProgram, *memorypipeline.State, *ProgramResult, string,
) {
	return guardedConsumePhysicalLowerSourceV2(t, guardedConsumePhysicalSourceV2)
}

func TestGuardedConsumePhysicalV2CanonicalCapture(t *testing.T) {
	_, state, result, moduleName := guardedConsumePhysicalLowerV2(t)
	if len(state.Plan.GuardedConsumeSourcesV2) != 1 ||
		len(state.Plan.GuardedConsumePhysicalV2) != 0 ||
		len(result.Evidence.GuardedConsumePhysicalV2) != 1 {
		t.Fatalf("source/evidence/planned physical rows = %d/%d/%d, want 1/1/0",
			len(state.Plan.GuardedConsumeSourcesV2),
			len(result.Evidence.GuardedConsumePhysicalV2),
			len(state.Plan.GuardedConsumePhysicalV2))
	}
	row := result.Evidence.GuardedConsumePhysicalV2[0]
	if row.SourceDigest != state.Plan.GuardedConsumeSourcesV2[0].Digest ||
		row.Caller != "absent" || row.Transport.SourceRootName != "value" ||
		row.Transport.SourceRootLocal < 0 || len(row.RootScalarKinds) != row.Transport.RootSlots ||
		len(row.TokenSourceScalarKinds) != len(row.Transport.Tokens) {
		t.Fatalf("canonical physical row is incomplete: %+v", row)
	}
	if err := state.ApplyLowering(result.Program, result.Evidence); err != nil {
		t.Fatal(err)
	}
	if err := allocplan.VerifyGuardedConsumePhysicalIRV2(state.Plan, result.Program); err != nil {
		t.Fatal(err)
	}
	if len(state.Plan.GuardedConsumePhysicalV2) != 1 {
		t.Fatal("lowered plan lost physical row")
	}
	if len(result.Evidence.GuardedConsumePhysicalV2[0].Transport.Tokens) != 0 {
		result.Evidence.GuardedConsumePhysicalV2[0].Transport.Tokens[0].Slot++
		if state.Plan.GuardedConsumePhysicalV2[0].Transport.Tokens[0].Slot ==
			result.Evidence.GuardedConsumePhysicalV2[0].Transport.Tokens[0].Slot {
			t.Fatal("lowered plan aliases evidence token slice")
		}
	}
	copyPlan := allocplan.ClonePlan(state.Plan)
	newKind := ir.IRScalarI32V1
	if copyPlan.GuardedConsumePhysicalV2[0].RootScalarKinds[0] == newKind {
		newKind = ir.IRScalarI64V1
	}
	copyPlan.GuardedConsumePhysicalV2[0].RootScalarKinds[0] = newKind
	if state.Plan.GuardedConsumePhysicalV2[0].RootScalarKinds[0] ==
		copyPlan.GuardedConsumePhysicalV2[0].RootScalarKinds[0] {
		t.Fatal("cloned plan aliases physical scalar layout")
	}
	if _, err := result.ModuleLoweringDigest(moduleName); err != nil {
		t.Fatal(err)
	}
}

func TestGuardedConsumePhysicalV2IncrementalRebuildsAllocationFreeCaller(t *testing.T) {
	checked, state, previous, _ := guardedConsumePhysicalLowerV2(t)
	corrupted := false
	for index := range previous.Program.Funcs {
		if previous.Program.Funcs[index].Name == "absent" {
			previous.Program.Funcs[index].LocalSlots = -1
			corrupted = true
		}
	}
	if !corrupted {
		t.Fatal("missing allocation-free guarded caller")
	}
	result, err := LowerPlannedProgramIncrementalFunctions(
		checked, state.Plan, Options{Target: "linux-x64",
			CanonicalReleaseLowering: true, PhysicalOwnerTokenABI: true},
		previous, map[string]bool{}, map[string]bool{},
	)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Evidence.GuardedConsumePhysicalV2) != 1 {
		t.Fatal("incremental guarded caller lacked fresh physical evidence")
	}
	for _, fn := range result.Program.Funcs {
		if fn.Name == "absent" && fn.LocalSlots <= 0 {
			t.Fatal("incremental lowering reused corrupted guarded caller")
		}
	}
	if err := state.ApplyLowering(result.Program, result.Evidence); err != nil {
		t.Fatal(err)
	}
}

func TestGuardedConsumePhysicalV2RetainsHiddenAndTokenLaneKinds(t *testing.T) {
	for _, tc := range []struct {
		name, source string
		token        bool
	}{
		{"none", guardedConsumePhysicalSourceV2, false},
		{"held", strings.Replace(guardedConsumePhysicalSourceV2,
			"let value: Inner? = none",
			"let value: Inner? = Inner.held(core.island_new(64), core.make_u8(3))", 1), true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, state, result, _ := guardedConsumePhysicalLowerSourceV2(t, tc.source)
			if err := state.ApplyLowering(result.Program, result.Evidence); err != nil {
				t.Fatal(err)
			}
			row := state.Plan.GuardedConsumePhysicalV2[0]
			mutate := func(name string, slot int) {
				t.Run(name, func(t *testing.T) {
					for fnIndex := range result.Program.Funcs {
						fn := &result.Program.Funcs[fnIndex]
						if fn.Name != row.Caller {
							continue
						}
						if slot < 0 || slot >= len(fn.LocalScalarKinds) {
							t.Fatal("missing retained lane")
						}
						original := fn.LocalScalarKinds[slot]
						changed := ir.IRScalarI32V1
						if changed == original {
							changed = ir.IRScalarI64V1
						}
						fn.LocalScalarKinds[slot] = changed
						if err := allocplan.VerifyGuardedConsumePhysicalIRV2(
							state.Plan, result.Program,
						); err == nil {
							t.Fatal("changed authority lane kind survived physical row")
						}
						fn.LocalScalarKinds[slot] = original
						return
					}
					t.Fatal("missing guarded caller")
				})
			}
			if !row.RequiresMemDomain {
				t.Fatal("mixed guarded caller lacks hidden Memory pair")
			}
			mutate("domain-kind", row.MemoryDomainLocal)
			mutate("authority-kind", row.AllocatorAuthorityLocal)
			if tc.token {
				found := false
				for _, token := range row.Transport.Tokens {
					if token.Zero {
						continue
					}
					mutate("owner-token-kind", token.SourceLocal)
					found = true
				}
				if !found {
					t.Fatal("held arm lacks a live owner token source")
				}
			}
		})
	}
}

func TestGuardedConsumePhysicalV2NoRowDigestCompatibility(t *testing.T) {
	result := &ProgramResult{
		Program:     &ir.IRProgram{Funcs: []ir.IRFunc{{Name: "ordinary"}}},
		moduleIndex: map[string][]int{"ordinary.module": {0}},
	}
	before, err := result.ModuleLoweringDigest("ordinary.module")
	if err != nil {
		t.Fatal(err)
	}
	result.Evidence.GuardedConsumePhysicalV2 = []allocplan.GuardedConsumePhysicalV2{}
	after, err := result.ModuleLoweringDigest("ordinary.module")
	if err != nil {
		t.Fatal(err)
	}
	if before != after {
		t.Fatal("empty physical rows changed old module digest bytes")
	}
}
