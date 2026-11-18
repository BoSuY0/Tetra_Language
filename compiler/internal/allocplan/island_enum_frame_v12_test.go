package allocplan

import (
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/module"
	"tetra_language/compiler/internal/plir"
	"tetra_language/compiler/internal/semantics"
)

const namedNestedIslandPlanSourceV12 = `enum Inner:
    case held(island)
    case empty
enum Frame:
    case value(Inner)
    case empty
func sink(value: consume Frame) -> Int:
    return 0
func main() -> Int uses alloc, islands, mem:
    unsafe:
        let inner: Inner = Inner.held(core.island_new(64))
        let frame: Frame = Frame.value(inner)
        return sink(frame)
`

func TestNamedNestedIslandSourceRowsV12(t *testing.T) {
	for _, explicit := range []bool{false, true} {
		name := "auto"
		if explicit {
			name = "explicit"
		}
		t.Run(name, func(t *testing.T) {
			program := namedNestedIslandPlanProgramV12(t, explicit)
			rows, err := guardedConsumeSourceRowsV2(program)
			if err != nil {
				t.Fatal(err)
			}
			if len(rows) != 1 || rows[0].NamedNestedIslandV12 == nil ||
				rows[0].ParamProof == nil || rows[0].SourceRootName != "frame" ||
				rows[0].ExplicitMemoryRuntimeV2 != explicit ||
				rows[0].NamedNestedIslandV12.ValueID != "local:inner.held.0" {
				t.Fatalf("named nested source row changed: %+v", rows)
			}
			plan := &Plan{GuardedConsumeSourcesV2: rows}
			if err := verifyGuardedConsumeSourcesForPLIRV2(plan, program); err != nil {
				t.Fatal(err)
			}
			cloned := ClonePlan(plan)
			cloned.GuardedConsumeSourcesV2[0].NamedNestedIslandV12.ValueID = "local:changed"
			if rows[0].NamedNestedIslandV12.ValueID != "local:inner.held.0" {
				t.Fatal("cloned named nested source aliases the original")
			}
			forged := rows[0]
			fact := *forged.NamedNestedIslandV12
			fact.BindingID = "binding:changed"
			forged.NamedNestedIslandV12 = &fact
			forged, err = finalizeGuardedConsumeSourceV2(forged)
			if err != nil {
				t.Fatal(err)
			}
			if err := verifyGuardedConsumeSourcesForPLIRV2(
				&Plan{GuardedConsumeSourcesV2: []GuardedConsumeSourceV2{forged}},
				program,
			); err == nil {
				t.Fatal("changed named nested caller binding was accepted")
			}
		})
	}
}

func namedNestedIslandPlanProgramV12(t *testing.T, explicit bool) *plir.Program {
	t.Helper()
	file, err := frontend.ParseFile(
		[]byte(namedNestedIslandPlanSourceV12), "named-nested-island.tetra",
	)
	if err != nil {
		t.Fatal(err)
	}
	checked, err := semantics.CheckWorldOpt(&module.World{
		EntryModule: file.Module,
		Files:       []*frontend.FileAST{file},
		ByModule:    map[string]*frontend.FileAST{file.Module: file},
	}, semantics.CheckOptions{
		RequireMain: true, CanonicalAggregateReleaseV1: true,
		ExplicitMemoryRuntimeV2: explicit,
	})
	if err != nil {
		t.Fatal(err)
	}
	program, err := plir.FromCheckedProgram(checked)
	if err != nil {
		t.Fatal(err)
	}
	return program
}
