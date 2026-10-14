package semantics

import (
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/module"
)

const islandViewCarrierSourceV10 = `struct Pair:
    hot: []u8
    cold: []u8
func pair(first: island, second: island) -> Pair
uses alloc, islands, mem:
    let hot: []u8 = core.island_make_u8(first, 2)
    let cold: []u8 = core.island_make_u8(second, 2)
    return Pair(hot: hot, cold: cold)
func main() -> Int:
    return 0
`

func TestIslandViewAggregateReturnV10Mutations(t *testing.T) {
	for _, mutation := range []string{
		"valid", "default", "noncanonical", "async", "throwing", "consume", "inout",
		"owned-return", "non-island-parameter", "mutable-local", "owned-local",
		"wrong-field-source", "duplicate-field", "wrong-region", "missing-region",
		"extra-region", "heap-birth", "extra-release",
	} {
		t.Run(mutation, func(t *testing.T) {
			file, err := frontend.ParseFile([]byte(islandViewCarrierSourceV10), "carrier.tetra")
			if err != nil {
				t.Fatal(err)
			}
			world := &module.World{EntryModule: file.Module, Files: []*frontend.FileAST{file},
				ByModule: map[string]*frontend.FileAST{file.Module: file}}
			checked, err := CheckWorldOpt(world, CheckOptions{
				RequireMain: true, CanonicalAggregateReleaseV1: true, ExplicitMemoryRuntimeV2: true,
			})
			if err != nil {
				t.Fatal(err)
			}
			fn, sig := checked.Funcs[0].Decl, checked.FuncSigs["pair"]
			state := &regionState{explicitMemoryRuntimeV2: true, canonicalAggregateReleaseV1: true,
				returnRegionSummary:   map[string]int{"hot": 0, "cold": 1},
				ownedAllocationSlices: map[string]bool{}}
			hot := fn.Body[0].(*frontend.LetStmt)
			call := hot.Value.(*frontend.CallExpr)
			literal := fn.Body[2].(*frontend.ReturnStmt).Value.(*frontend.StructLitExpr)
			switch mutation {
			case "default":
				state.explicitMemoryRuntimeV2 = false
			case "noncanonical":
				state.canonicalAggregateReleaseV1 = false
			case "async":
				fn.Async = true
			case "throwing":
				fn.HasThrows = true
			case "consume":
				sig.ParamOwnership[0] = "consume"
			case "inout":
				sig.ParamOwnership[0] = "inout"
			case "owned-return":
				sig.ReturnOwnership = "owned"
			case "non-island-parameter":
				sig.ParamTypes[0] = "[]u8"
			case "mutable-local":
				hot.Mutable = true
			case "owned-local":
				state.ownedAllocationSlices["hot"] = true
			case "wrong-field-source":
				literal.Fields[0].Value = &frontend.IdentExpr{Name: "cold"}
			case "duplicate-field":
				literal.Fields[1].Name = literal.Fields[0].Name
			case "wrong-region":
				state.returnRegionSummary["hot"] = 1
			case "missing-region":
				delete(state.returnRegionSummary, "hot")
			case "extra-region":
				state.returnRegionSummary["other"] = 0
			case "heap-birth":
				call.Name = "core.make_u8"
				call.Args = call.Args[1:]
			case "extra-release":
				fn.Body = append([]frontend.Stmt{&frontend.DropStmt{
					Value: &frontend.IdentExpr{Name: "first"}}}, fn.Body...)
			}
			owners, proved := islandViewAggregateReturnOwnersV10(fn, sig, checked.Types, state)
			if proved != (mutation == "valid") {
				t.Fatalf("view carrier proof=%t for mutation %s", proved, mutation)
			}
			if proved && (owners["hot"][0].ParamIndex != 0 || owners["cold"][0].ParamIndex != 1) {
				t.Fatal("view carrier merged its two Island owners")
			}
		})
	}
}
