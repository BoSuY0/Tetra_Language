package plir

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/module"
	"tetra_language/compiler/internal/semantics"
)

func optionalGenerationProgramV4(t *testing.T, end string) *Program {
	t.Helper()
	source := `func fill() -> []u8 uses alloc, mem:
    return core.make_u8(8)
func main() -> Int uses alloc, mem:
    var o: []u8? = fill()
    for i in 0..<` + end + `:
        o = none
    return 0
`
	file, err := frontend.ParseFile([]byte(source), "optional-generation.tetra")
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
	program, err := FromCheckedProgram(checked)
	if err != nil {
		t.Fatal(err)
	}
	return program
}

func TestOptionalGuardedGenerationV4(t *testing.T) {
	for _, end := range []string{"0", "1", "3"} {
		t.Run(end, func(t *testing.T) {
			program := optionalGenerationProgramV4(t, end)
			if err := VerifyProgram(program); err != nil {
				t.Fatal(err)
			}
			markers := 0
			for _, fn := range program.Funcs {
				for _, op := range fn.Ops {
					if OptionalRootInitialPayloadV4(op) {
						markers++
					}
				}
			}
			if markers != 1 {
				t.Fatalf("guarded entry generations = %d, want 1", markers)
			}
		})
	}
}

func TestOptionalGuardedGenerationRefusesMutationV4(t *testing.T) {
	for _, mutation := range []string{
		"default_marker", "different_source", "missing_transfer", "missing_old_terminal",
		"second_terminal",
	} {
		t.Run(mutation, func(t *testing.T) {
			program := optionalGenerationProgramV4(t, "1")
			changed := false
			for f := range program.Funcs {
				fn := &program.Funcs[f]
				if fn.Name != "main" {
					continue
				}
				for i := range fn.Ops {
					op := &fn.Ops[i]
					if OptionalRootInitialPayloadV4(*op) {
						switch mutation {
						case "default_marker":
							fn.ExplicitMemoryRuntimeV2 = false
						case "different_source":
							op.Inputs[0] = "unproved"
						case "missing_transfer":
							op.ReleaseUses = op.ReleaseUses[1:]
						default:
							continue
						}
						changed = true
					}
					if op.Kind == OpRelease {
						if mutation == "missing_old_terminal" {
							op.ReleaseUses = nil
							changed = true
						} else if mutation == "second_terminal" {
							op.ReleaseUses = append(op.ReleaseUses, op.ReleaseUses[0])
							changed = true
						}
					}
				}
			}
			if !changed {
				t.Fatal("mutation did not run")
			}
			if err := VerifyProgram(program); err == nil {
				t.Fatal("unproved optional generation was accepted")
			} else if mutation == "default_marker" &&
				!strings.Contains(err.Error(), "explicit v2") {
				t.Fatal(err)
			}
		})
	}
}
