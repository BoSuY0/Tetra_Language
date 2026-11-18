package plir

import (
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/module"
	"tetra_language/compiler/internal/semantics"
)

const islandCollectionTransportSourceV12 = `struct Box:
    value: island
func main() -> Int uses alloc, islands, mem:
    unsafe:
        let owner: island = core.island_new(64)
        var boxes: []Box = core.collection_new<Box>(1)
        boxes[0] = Box(value: owner)
        let box: Box = boxes[0]
        drop(box.value)
        return 0
`

func islandCollectionTransportProgramV12(t *testing.T) *Program {
	t.Helper()
	file, err := frontend.ParseFile(
		[]byte(islandCollectionTransportSourceV12),
		"island-collection-transport-v12.tetra",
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

func TestIslandCollectionTransportMutationsV12(t *testing.T) {
	for _, mutation := range []string{
		"unchanged", "missing_put", "missing_take", "wrong_mode", "wrong_descriptor",
	} {
		t.Run(mutation, func(t *testing.T) {
			program := islandCollectionTransportProgramV12(t)
			changed := mutation == "unchanged"
			for functionIndex := range program.Funcs {
				for operationIndex := range program.Funcs[functionIndex].Ops {
					op := &program.Funcs[functionIndex].Ops[operationIndex]
					fact := op.IslandCollectionTransportV12
					if fact == nil {
						continue
					}
					switch mutation {
					case "missing_put":
						if fact.Mode != islandCollectionPutV12 {
							continue
						}
						op.IslandCollectionTransportV12 = nil
					case "missing_take":
						if fact.Mode != islandCollectionTakeV12 {
							continue
						}
						op.IslandCollectionTransportV12 = nil
					case "wrong_mode":
						fact.Mode = "other"
					case "wrong_descriptor":
						fact.IslandDescriptorID = "release:wrong"
					default:
						continue
					}
					changed = true
					break
				}
				if changed && mutation != "unchanged" {
					break
				}
			}
			if !changed {
				t.Fatal("Island collection mutation did not run")
			}
			err := VerifyProgram(program)
			if (err == nil) != (mutation == "unchanged") {
				t.Fatalf("verifier = %v", err)
			}
		})
	}
}
