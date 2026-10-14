package allocplan_test

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/allocplan"
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/memorypipeline"
	"tetra_language/compiler/internal/module"
	"tetra_language/compiler/internal/semantics"
)

func TestIslandBorrowedParamSourceV10Construction(t *testing.T) {
	for _, mutation := range []string{
		"valid", "offset", "path", "slot", "contract", "forged", "clone",
	} {
		t.Run(mutation, func(t *testing.T) {
			source := `struct Box:
    marker: Int
    value: island
func view(box: borrow Box) -> borrow []u8
uses alloc, islands, mem:
    unsafe:
        return core.island_make_u8(box.value, 2)
func main() -> Int:
    return 0
`
			file, err := frontend.ParseFile([]byte(source), "source.tetra")
			if err != nil {
				t.Fatal(err)
			}
			world := &module.World{EntryModule: file.Module, Files: []*frontend.FileAST{file},
				ByModule: map[string]*frontend.FileAST{file.Module: file}}
			checked, err := semantics.CheckWorldOpt(world, semantics.CheckOptions{
				RequireMain: true, CanonicalAggregateReleaseV1: true, ExplicitMemoryRuntimeV2: true,
			})
			if err != nil {
				t.Fatal(err)
			}
			state, err := memorypipeline.Build(checked, memorypipeline.Options{})
			if err != nil {
				t.Fatal(err)
			}
			if err := allocplan.BindIslandBorrowedParamSourcesV10(state.Plan, checked); err != nil {
				t.Fatal(err)
			}
			if len(state.Plan.IslandBorrowedParamsV10) != 1 {
				t.Fatal("source construction issued no unique authority")
			}
			plan := allocplan.ClonePlan(state.Plan)
			row := &plan.IslandBorrowedParamsV10[0]
			switch mutation {
			case "offset":
				row.Source.FieldOffset++
			case "path":
				row.Source.FieldPath = "marker"
			case "slot":
				row.ParamSlot--
			case "contract":
				row.ContractDigest += "wrong"
			case "forged":
				*row = allocplan.IslandBorrowedParamSourceV10{Function: "view"}
			}
			err = allocplan.VerifyIslandBorrowedParamSourcesV10(plan)
			if mutation == "valid" || mutation == "clone" {
				if err != nil {
					t.Fatal(err)
				}
			} else if err == nil || !strings.Contains(err.Error(), "unauthenticated source row") {
				t.Fatalf("source mutation=%v, want exact private-authority refusal", err)
			}
			if err := allocplan.VerifyIslandBorrowedParamSourcesV10(state.Plan); err != nil {
				t.Fatal("mutating a cloned row changed the original plan")
			}
		})
	}
}
