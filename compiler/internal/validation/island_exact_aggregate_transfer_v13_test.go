package validation_test

import (
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/lower"
	"tetra_language/compiler/internal/memorypipeline"
	"tetra_language/compiler/internal/module"
	"tetra_language/compiler/internal/semantics"
	"tetra_language/compiler/internal/validation"
)

const islandHeapDirectValidationV13 = `enum Frame:
    case bytes([]u8)
    case empty
struct IslandFrame:
    owner: island
    frame: Frame
func main() -> Int uses alloc, islands, mem:
    unsafe:
        let value: IslandFrame = IslandFrame(owner: core.island_new(64),
            frame: Frame.bytes(core.make_u8(8)))
        return 0
`

const islandHeapNamedValidationV13 = `enum Frame:
    case bytes([]u8)
    case empty
struct IslandFrame:
    owner: island
    frame: Frame
func main() -> Int uses alloc, islands, mem:
    unsafe:
        let owner: island = core.island_new(64)
        let bytes: []u8 = core.make_u8(8)
        let frame: Frame = Frame.bytes(bytes)
        let value: IslandFrame = IslandFrame(owner: owner, frame: frame)
        return 0
`

const islandHeapBorrowedValidationV13 = `enum Frame:
    case bytes([]u8)
    case empty
struct IslandFrame:
    owner: island
    frame: Frame
func main() -> Int uses alloc, islands, mem:
    unsafe:
        let owner: island = core.island_new(64)
        let bytes: []u8 = core.island_make_u8(owner, 8)
        let frame: Frame = Frame.bytes(bytes)
        let value: IslandFrame = IslandFrame(owner: owner, frame: frame)
        return 0
`

const islandEnumMutableValidationV13 = `enum Frame:
    case held(island)
    case empty
func main() -> Int uses alloc, islands, mem:
    unsafe:
        var frame: Frame = Frame.held(core.island_new(64))
        frame = Frame.held(core.island_new(128))
        return 0
`

func islandExactAggregateValidationV13(
	t *testing.T,
	name string,
	source string,
) (*memorypipeline.State, *lower.ProgramResult) {
	t.Helper()
	file, err := frontend.ParseFile([]byte(source), name+".tetra")
	if err != nil {
		t.Fatal(err)
	}
	checked, err := semantics.CheckWorldOpt(&module.World{
		EntryModule: file.Module,
		Files:       []*frontend.FileAST{file},
		ByModule:    map[string]*frontend.FileAST{file.Module: file},
	}, semantics.CheckOptions{
		RequireMain:                 true,
		CanonicalAggregateReleaseV1: true,
		ExplicitMemoryRuntimeV2:     true,
	})
	if err != nil {
		t.Fatal(err)
	}
	state, err := memorypipeline.Build(
		checked,
		memorypipeline.Options{Target: "linux-x64"},
	)
	if err != nil {
		t.Fatal(err)
	}
	result, err := lower.LowerPlannedProgram(
		checked,
		state.Plan,
		lower.Options{
			Target:                   "linux-x64",
			CanonicalReleaseLowering: true,
			PhysicalOwnerTokenABI:    true,
		},
	)
	if err != nil {
		t.Fatal(err)
	}
	if err := state.ApplyLowering(result.Program, result.Evidence); err != nil {
		t.Fatal(err)
	}
	if err := validation.ValidateAllocationLowering(
		state.Plan,
		result.Program,
	); err != nil {
		t.Fatal(err)
	}
	return state, result
}

func TestIslandExactAggregateTransferValidationV13(t *testing.T) {
	for _, row := range []struct {
		name   string
		source string
	}{
		{"island-heap-direct", islandHeapDirectValidationV13},
		{"island-heap-named", islandHeapNamedValidationV13},
		{"island-heap-borrowed", islandHeapBorrowedValidationV13},
		{"island-enum-mutable", islandEnumMutableValidationV13},
	} {
		t.Run(row.name, func(t *testing.T) {
			islandExactAggregateValidationV13(t, row.name, row.source)
		})
	}
}

func TestIslandEnumMutableTransferValidationMutationV13(t *testing.T) {
	state, result := islandExactAggregateValidationV13(
		t,
		"island-enum-mutable-mutation",
		islandEnumMutableValidationV13,
	)
	bad := *result.Program
	bad.Funcs = append([]ir.IRFunc(nil), result.Program.Funcs...)
	changed := false
	for index := range bad.Funcs {
		if bad.Funcs[index].Name != "main" {
			continue
		}
		bad.Funcs[index].Instrs = append(
			[]ir.IRInstr(nil),
			bad.Funcs[index].Instrs...,
		)
		for instrIndex := range bad.Funcs[index].Instrs {
			instr := &bad.Funcs[index].Instrs[instrIndex]
			if instr.Kind == ir.IRIslandFree && instr.ReleasePlan.ActionID != "" {
				instr.Kind = ir.IRConstI32
				changed = true
				break
			}
		}
	}
	if !changed {
		t.Fatal("mutable enum Island release is absent")
	}
	if err := validation.ValidateAllocationLowering(state.Plan, &bad); err == nil {
		t.Fatal("changed mutable Island enum validation was accepted")
	}
}
