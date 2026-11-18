package plir

import (
	"fmt"
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/module"
	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/semantics"
)

func globalOwnedImageStringSourceV12(mode string) string {
	replace := `func replace() -> Int uses alloc, mem:
    storage = fresh()
    return storage.len - 11
`
	mainBody := "    return replace()\n"
	if mode == "direct" {
		replace = ""
		mainBody = "    storage = fresh()\n    return storage.len - 11\n"
	}
	forward := ""
	if mode == "forward" {
		forward = `func forward() -> Int uses alloc, mem:
    return replace()
`
		mainBody = "    return forward()\n"
	}
	return fmt.Sprintf(`var storage: String = "image"
func fresh() -> String uses alloc, mem:
    return "replacement".copy()
%s%sfunc main() -> Int uses alloc, mem:
%s`, replace, forward, mainBody)
}

func checkedGlobalOwnedImageStringV12(t *testing.T, mode string) *semantics.CheckedProgram {
	t.Helper()
	return checkedGlobalOwnedImageStringSourceV12(t, globalOwnedImageStringSourceV12(mode))
}

func checkedGlobalOwnedImageStringSourceV12(
	t *testing.T, source string,
) *semantics.CheckedProgram {
	t.Helper()
	file, err := frontend.ParseFile(
		[]byte(source), "global-image-string-v12.tetra",
	)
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
	return checked
}

func globalOwnedImageStringLiteralReplacementSourceV12() string {
	return `var title: String = "hi"
func main() -> Int:
    title = "world"
    return title.len - 5
`
}

func globalOwnedImageStringLiteralReplacementProgramV12(t *testing.T) *Program {
	t.Helper()
	program, err := FromCheckedProgram(checkedGlobalOwnedImageStringSourceV12(
		t, globalOwnedImageStringLiteralReplacementSourceV12(),
	))
	if err != nil {
		t.Fatal(err)
	}
	return program
}

func TestGlobalOwnedImageStringV12PLIR(t *testing.T) {
	for _, mode := range []string{"direct", "callee", "forward"} {
		t.Run(mode, func(t *testing.T) {
			program, err := FromCheckedProgram(checkedGlobalOwnedImageStringV12(t, mode))
			if err != nil {
				t.Fatal(err)
			}
			if err := VerifyProgram(program); err != nil {
				t.Fatal(err)
			}
			found := 0
			for _, fn := range program.Funcs {
				for _, op := range fn.Ops {
					root, image := GlobalOwnedImageStringOperationV12(op)
					if !image {
						continue
					}
					found++
					if len(op.ReleaseUses) != 1 || op.ReleaseUses[0].Role != ReleaseUseProduce {
						t.Fatal("image root does not have one canonical produce")
					}
					var binding ReleaseBindingV1
					for _, candidate := range fn.ReleaseBindings {
						if candidate.ID == op.ReleaseUses[0].BindingID {
							binding = candidate
						}
					}
					if binding.ValueID != valueID(ValueLocal, root) || len(binding.Tokens) != 1 ||
						binding.Tokens[0].Allocation.Kind != releasecontract.ReleaseAllocationInherited ||
						binding.Tokens[0].Allocation.AllocationValueID != "" {
						t.Fatalf("image root binding = %#v", binding)
					}
				}
			}
			if found != 1 {
				t.Fatalf("image root markers = %d, want 1", found)
			}
		})
	}
}

func TestGlobalOwnedImageStringV12PLIRMutations(t *testing.T) {
	for _, mutation := range []string{"explicit", "input", "output", "produce"} {
		t.Run(mutation, func(t *testing.T) {
			program, err := FromCheckedProgram(checkedGlobalOwnedImageStringV12(t, "forward"))
			if err != nil {
				t.Fatal(err)
			}
			changed := false
			for fnIndex := range program.Funcs {
				fn := &program.Funcs[fnIndex]
				for opIndex := range fn.Ops {
					op := &fn.Ops[opIndex]
					if _, image := GlobalOwnedImageStringOperationV12(*op); !image {
						continue
					}
					changed = true
					switch mutation {
					case "explicit":
						fn.ExplicitMemoryRuntimeV2 = false
					case "input":
						op.Inputs[0] = "heap String"
					case "output":
						op.Outputs[0] = "ordinary"
					case "produce":
						op.ReleaseUses = nil
					}
				}
			}
			if !changed {
				t.Fatal("test did not find the image root marker")
			}
			if err := VerifyProgram(program); err == nil {
				t.Fatal("mutated image root acquired release authority")
			}
		})
	}
}

func TestGlobalOwnedImageStringLiteralReplacementV12PLIR(t *testing.T) {
	program := globalOwnedImageStringLiteralReplacementProgramV12(t)
	if err := VerifyProgram(program); err != nil {
		t.Fatal(err)
	}
	markers, replacements := 0, 0
	for _, fn := range program.Funcs {
		for _, op := range fn.Ops {
			if _, marked := GlobalOwnedImageStringOperationV12(op); marked {
				markers++
			}
			if GlobalOwnedImageStringReplacementV12(op) {
				replacements++
				if len(op.ReleaseUses) != 1 || op.ReleaseUses[0].Role != ReleaseUseProduce {
					t.Fatal("image replacement does not produce one inactive successor")
				}
			}
		}
	}
	if markers != 2 || replacements != 1 {
		t.Fatalf("image markers/replacements = %d/%d, want 2/1", markers, replacements)
	}
}

func TestGlobalOwnedImageStringLiteralReplacementV12PLIRMutations(t *testing.T) {
	for _, mutation := range []string{"input", "output", "produce", "drop"} {
		t.Run(mutation, func(t *testing.T) {
			program := globalOwnedImageStringLiteralReplacementProgramV12(t)
			changed := false
			for fnIndex := range program.Funcs {
				fn := &program.Funcs[fnIndex]
				opIndices := map[string]int{}
				for index := range fn.Ops {
					opIndices[fn.Ops[index].ID] = index
				}
				for _, block := range fn.Blocks {
					for blockIndex, id := range block.Ops {
						opIndex := opIndices[id]
						op := &fn.Ops[opIndex]
						if !GlobalOwnedImageStringReplacementV12(*op) {
							continue
						}
						changed = true
						switch mutation {
						case "input":
							op.Inputs[0] = "heap String"
						case "output":
							op.Outputs[0] = "ordinary"
						case "produce":
							op.ReleaseUses = nil
						case "drop":
							if blockIndex == 0 {
								t.Fatal("replacement has no predecessor")
							}
							prior := &fn.Ops[opIndices[block.Ops[blockIndex-1]]]
							prior.ReleaseUses = nil
						}
					}
				}
			}
			if !changed {
				t.Fatal("test did not find the image replacement marker")
			}
			if err := VerifyProgram(program); err == nil {
				t.Fatal("mutated image replacement acquired release authority")
			}
		})
	}
}
