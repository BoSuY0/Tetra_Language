package plir

import (
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/module"
	"tetra_language/compiler/internal/semantics"
)

const islandHeapDirectPLIRV13 = `enum Frame:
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

const islandHeapNamedPLIRV13 = `enum Frame:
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

const islandHeapBorrowedPLIRV13 = `enum Frame:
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

const islandEnumMutablePLIRV13 = `enum Frame:
    case held(island)
    case empty
func main() -> Int uses alloc, islands, mem:
    unsafe:
        var frame: Frame = Frame.held(core.island_new(64))
        frame = Frame.held(core.island_new(128))
        return 0
`

func islandExactAggregateProgramV13(
	t *testing.T,
	name string,
	source string,
	explicit bool,
) *Program {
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
		ExplicitMemoryRuntimeV2:     explicit,
	})
	if err != nil {
		t.Fatal(err)
	}
	program, err := FromCheckedProgram(checked)
	if err != nil {
		t.Fatal(err)
	}
	if err := VerifyProgram(program); err != nil {
		t.Fatal(err)
	}
	main := islandExactAggregateMainV13(t, program)
	if err := verifyCanonicalReleaseLifecycleWithDescriptorsV1(
		*main,
		releaseDescriptorsInPool(program.ReleaseDescriptorPool),
	); err != nil {
		t.Fatal(err)
	}
	return program
}

func islandExactAggregateMainV13(t *testing.T, program *Program) *Function {
	t.Helper()
	for index := range program.Funcs {
		if program.Funcs[index].Name == "main" {
			return &program.Funcs[index]
		}
	}
	t.Fatal("main function is absent")
	return nil
}

func TestIslandExactAggregateTransferPLIRV13(t *testing.T) {
	for _, row := range []struct {
		name   string
		source string
	}{
		{"island-heap-direct", islandHeapDirectPLIRV13},
		{"island-heap-named", islandHeapNamedPLIRV13},
		{"island-heap-borrowed", islandHeapBorrowedPLIRV13},
		{"island-enum-mutable", islandEnumMutablePLIRV13},
	} {
		for _, explicit := range []bool{false, true} {
			lane := "default"
			if explicit {
				lane = "explicit-v2"
			}
			t.Run(row.name+"/"+lane, func(t *testing.T) {
				program := islandExactAggregateProgramV13(
					t, row.name, row.source, explicit,
				)
				fn := islandExactAggregateMainV13(t, program)
				if len(fn.ReleaseBindings) == 0 || len(fn.CleanupPlan) == 0 {
					t.Fatal("admitted aggregate has no release lifecycle")
				}
			})
		}
	}
}

func TestIslandEnumMutableTransferPLIRMutationsV13(t *testing.T) {
	for _, mutation := range []string{
		"marker-input",
		"new-size",
		"move-binding",
		"marker-note",
	} {
		t.Run(mutation, func(t *testing.T) {
			program := islandExactAggregateProgramV13(
				t, mutation, islandEnumMutablePLIRV13, true,
			)
			fn := islandExactAggregateMainV13(t, program)
			changed := false
			for index := range fn.Ops {
				op := &fn.Ops[index]
				switch mutation {
				case "marker-input":
					if op.Note == nestedIslandActiveRootRebindNoteV2 {
						op.Inputs[0] = "active_sum:enum:Frame.held:7"
						changed = true
					}
				case "new-size":
					if op.Kind == OpCall && op.Note == "core.island_new" &&
						len(op.Inputs) == 1 && op.Inputs[0] == "128" {
						op.Inputs[0] = "0"
						changed = true
					}
				case "move-binding":
					if op.Kind == OpAssign && op.Note == "local assignment" &&
						len(op.ReleaseUses) == 2 {
						op.ReleaseUses[0].BindingID = op.ReleaseUses[1].BindingID
						changed = true
					}
				case "marker-note":
					if op.Note == nestedIslandActiveRootRebindNoteV2 {
						op.Note = "changed"
						changed = true
					}
				}
			}
			if !changed {
				t.Fatal("mutation target is absent")
			}
			if err := verifyCanonicalReleaseLifecycleWithDescriptorsV1(
				*fn,
				releaseDescriptorsInPool(program.ReleaseDescriptorPool),
			); err == nil {
				t.Fatal("changed mutable Island enum PLIR was accepted")
			}
		})
	}
}
