package plir

import (
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/module"
	"tetra_language/compiler/internal/semantics"
)

const islandAggregateAliasSourceV12 = `struct Arena:
    owner: island
func step(i: Int) -> Int uses alloc, islands, mem:
    unsafe:
        let owner: island = core.island_new(64)
        let arena: Arena = Arena(owner: owner)
        var view: []u8 = core.island_make_u8(arena.owner, 4)
        view[0] = 7
        var result: Int = 0
        if i == 0:
            result = view[0] - 7
        drop(arena.owner)
        return result
func main() -> Int uses alloc, islands, mem:
    return step(0)
`

func islandAggregateAliasProgramV12(t *testing.T) *Program {
	t.Helper()
	file, err := frontend.ParseFile(
		[]byte(islandAggregateAliasSourceV12),
		"island-aggregate-alias-v12.tetra",
	)
	if err != nil {
		t.Fatal(err)
	}
	checked, err := semantics.CheckWorldOpt(&module.World{
		EntryModule: file.Module,
		Files:       []*frontend.FileAST{file},
		ByModule:    map[string]*frontend.FileAST{file.Module: file},
	}, semantics.CheckOptions{
		RequireMain: true, CanonicalAggregateReleaseV1: true, ExplicitMemoryRuntimeV2: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	program, err := FromCheckedProgram(checked)
	if err != nil {
		t.Fatal(err)
	}
	return program
}

func TestIslandAggregateAliasAllocationV12(t *testing.T) {
	for _, mutation := range []string{
		"unchanged", "wrong_owner", "wrong_builtin", "default_lane",
	} {
		t.Run(mutation, func(t *testing.T) {
			program := islandAggregateAliasProgramV12(t)
			changed := mutation == "unchanged"
			for functionIndex := range program.Funcs {
				fn := &program.Funcs[functionIndex]
				if fn.Name != "step" {
					continue
				}
				switch mutation {
				case "wrong_owner":
					for valueIndex := range fn.Values {
						value := &fn.Values[valueIndex]
						if value.ID != "view:arena.owner" {
							continue
						}
						value.Lifetime.Owner = "local:other"
						changed = true
						break
					}
				case "wrong_builtin":
					for valueIndex := range fn.Values {
						value := &fn.Values[valueIndex]
						if value.Alloc == nil || value.Alloc.Builtin != "core.island_make_u8" {
							continue
						}
						value.Alloc.Builtin = "core.make_u8"
						changed = true
						break
					}
				case "default_lane":
					fn.ExplicitMemoryRuntimeV2 = false
					changed = true
				}
			}
			if !changed {
				t.Fatal("Island aggregate alias mutation did not run")
			}
			err := VerifyProgram(program)
			if (err == nil) != (mutation == "unchanged") {
				t.Fatalf("verifier = %v", err)
			}
		})
	}
}
