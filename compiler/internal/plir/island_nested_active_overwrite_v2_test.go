package plir

import (
	"strings"
	"testing"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/module"
	"tetra_language/compiler/internal/semantics"
)

const nestedIslandActiveOverwriteSourceV2 = `enum Inner:
    case empty
    case held(island)
func main() -> Int
uses alloc, islands, mem:
    unsafe:
        var value: Inner? = Inner.held(core.island_new(64))
        value = Inner.held(core.island_new(128))
        if let inner = value:
            return 1
        return 0
`

func TestNestedIslandDirectActiveOverwritePlanV2(t *testing.T) {
	program := dataflowBlockLocalProgram(t, nestedIslandActiveOverwriteSourceV2, true)
	fn := findFunction(t, program, "main")
	if fn.ReleaseUnsupported != nil {
		t.Fatalf("direct active overwrite quarantined: %+v", fn.ReleaseUnsupported)
	}
	if err := VerifyProgram(program); err != nil {
		t.Fatal(err)
	}
	produces, drops, transfers, rootRebinds := 0, 0, 0, 0
	for _, op := range fn.Ops {
		if op.Note == nestedIslandActiveRootRebindNoteV2 {
			rootRebinds++
		}
		for _, use := range op.ReleaseUses {
			switch use.Role {
			case ReleaseUseProduce:
				produces++
			case ReleaseUseDrop:
				drops++
			case ReleaseUseTransfer:
				transfers++
			}
		}
	}
	if produces != 3 || drops != 1 || transfers != 1 || rootRebinds != 1 {
		t.Fatalf("active overwrite produce/drop/transfer/rebind = %d/%d/%d/%d",
			produces, drops, transfers, rootRebinds)
	}
}

func TestNestedIslandDirectActiveOverwriteRejectsPlanMutationsV2(t *testing.T) {
	tests := []struct {
		name string
		edit func(*Function, int, int, int, int)
	}{
		{"wrong-root", func(fn *Function, _, _, _, marker int) {
			fn.Ops[marker].Outputs[0] = "other"
		}},
		{"wrong-case", func(fn *Function, _, _, _, marker int) {
			fn.Ops[marker].Inputs[0] = "active_sum:enum:Inner.other:1"
		}},
		{"wrong-ordinal", func(fn *Function, _, _, _, marker int) {
			fn.Ops[marker].Inputs[0] = "active_sum:enum:Inner.held:0"
		}},
		{"wrong-source", func(fn *Function, _, _, _, marker int) {
			fn.Ops[marker].Source = "forged.tetra:99:1"
		}},
		{"wrong-producer", func(fn *Function, producer, _, _, _ int) {
			fn.Ops[producer].Note = "other producer"
		}},
		{"wrong-old-binding", func(fn *Function, _, drop, _, _ int) {
			fn.Ops[drop].ReleaseUses[0].BindingID = "binding:forged"
		}},
		{"wrong-transfer-binding", func(fn *Function, _, _, move, _ int) {
			fn.Ops[move].ReleaseUses[0].BindingID = "binding:forged"
		}},
		{"wrong-new-binding", func(fn *Function, _, _, move, _ int) {
			fn.Ops[move].ReleaseUses[1].BindingID = "binding:forged"
		}},
		{"wrong-target", func(fn *Function, _, _, move, _ int) {
			fn.Ops[move].Outputs[0] = "other.value.held.0"
		}},
		{"hidden-birth", func(fn *Function, _, _, _, marker int) {
			use := fn.Ops[marker-1].ReleaseUses[1]
			fn.Ops[marker].ReleaseUses = append(fn.Ops[marker].ReleaseUses, use)
		}},
		{"missing-marker", func(fn *Function, _, _, _, marker int) {
			id := fn.Ops[marker].ID
			fn.Ops = append(fn.Ops[:marker], fn.Ops[marker+1:]...)
			for block := range fn.Blocks {
				for index, candidate := range fn.Blocks[block].Ops {
					if candidate == id {
						fn.Blocks[block].Ops = append(
							fn.Blocks[block].Ops[:index], fn.Blocks[block].Ops[index+1:]...,
						)
					}
				}
			}
		}},
		{"reordered-marker", func(fn *Function, _, _, move, marker int) {
			for block := range fn.Blocks {
				for index, id := range fn.Blocks[block].Ops {
					if id == fn.Ops[marker].ID && index > 0 &&
						fn.Blocks[block].Ops[index-1] == fn.Ops[move].ID {
						fn.Blocks[block].Ops[index-1], fn.Blocks[block].Ops[index] =
							fn.Blocks[block].Ops[index], fn.Blocks[block].Ops[index-1]
					}
				}
			}
		}},
		{"duplicate-marker", func(fn *Function, _, _, _, marker int) {
			copy := fn.Ops[marker]
			copy.ID += ":duplicate"
			fn.Ops = append(fn.Ops, copy)
			for block := range fn.Blocks {
				for index, id := range fn.Blocks[block].Ops {
					if id == fn.Ops[marker].ID {
						fn.Blocks[block].Ops = append(
							fn.Blocks[block].Ops[:index+1],
							append([]string{copy.ID}, fn.Blocks[block].Ops[index+1:]...)...,
						)
						return
					}
				}
			}
		}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			program := dataflowBlockLocalProgram(t, nestedIslandActiveOverwriteSourceV2, true)
			function := -1
			for index := range program.Funcs {
				if program.Funcs[index].Name == "main" {
					function = index
				}
			}
			if function < 0 {
				t.Fatal("missing main")
			}
			fn := &program.Funcs[function]
			producer, drop, move, marker := -1, -1, -1, -1
			for index, op := range fn.Ops {
				if op.Note == "core.island_new" &&
					strings.Contains(strings.Join(op.Outputs, ""), "$overwrite") {
					producer = index
				}
				if op.Note == "owned overwrite drops previous value after RHS evaluation" {
					drop = index
				}
				if op.Kind == OpAssign && len(op.ReleaseUses) == 2 &&
					op.ReleaseUses[0].Role == ReleaseUseTransfer {
					move = index
				}
				if op.Note == nestedIslandActiveRootRebindNoteV2 {
					marker = index
				}
			}
			if producer < 0 || drop < 0 || move < 0 || marker < 0 {
				t.Fatalf("missing active producer/drop/move/marker: %d/%d/%d/%d",
					producer, drop, move, marker)
			}
			test.edit(fn, producer, drop, move, marker)
			if err := VerifyProgram(program); err == nil {
				t.Fatal("mutated active overwrite passed PLIR verification")
			}
		})
	}
}

func TestNestedIslandDirectActiveOverwriteRejectsSavedOldAliasV2(t *testing.T) {
	const source = `enum Inner:
    case empty
    case held(island)
func main() -> Int
uses alloc, islands, mem:
    unsafe:
        var value: Inner? = Inner.held(core.island_new(64))
        let saved: Inner? = value
        value = Inner.held(core.island_new(128))
        if let stale = saved:
            return 1
        return 0
`
	file, err := frontend.ParseFile([]byte(source), "saved-old-active.tetra")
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
	_, err = FromCheckedProgram(checked)
	if err == nil || !strings.Contains(err.Error(), "live alias") {
		t.Fatalf("saved old alias active overwrite error = %v", err)
	}
}

func TestNestedIslandActiveOverwriteRejectsRetiredSuccessorCleanupV2(t *testing.T) {
	for _, changed := range []int{1, 2} {
		t.Run(string(rune('0'+changed)), func(t *testing.T) {
			program := dataflowBlockLocalProgram(t, nestedIslandActiveOverwriteSourceV2, true)
			var fn *Function
			for index := range program.Funcs {
				if program.Funcs[index].Name == "main" {
					fn = &program.Funcs[index]
				}
			}
			if fn == nil {
				t.Fatal("missing main")
			}
			oldID, newID := "", ""
			for _, op := range fn.Ops {
				if op.Note == "owned overwrite drops previous value after RHS evaluation" {
					oldID = op.ReleaseUses[0].BindingID
				}
				if op.Kind == OpAssign && len(op.ReleaseUses) == 2 &&
					op.ReleaseUses[0].Role == ReleaseUseTransfer {
					newID = op.ReleaseUses[1].BindingID
				}
			}
			if oldID == "" || newID == "" || oldID == newID {
				t.Fatal("missing distinct active generations")
			}
			n := 0
			for index := range fn.CleanupPlan {
				if fn.CleanupPlan[index].ReleaseBindingID != newID || n == changed {
					continue
				}
				fn.CleanupPlan[index].ReleaseBindingID = oldID
				n++
			}
			if n != changed {
				t.Fatalf("changed %d successor cleanups; want %d", n, changed)
			}
			digest, err := CleanupPlanDigest(fn.CleanupPlan)
			if err != nil {
				t.Fatal(err)
			}
			fn.CleanupDigest = digest
			if err := VerifyProgram(program); err == nil {
				t.Fatal("retired old binding accepted in successor cleanup")
			}
		})
	}
}

func TestNestedIslandActiveOverwritePreservesPreOverwriteExitV2(t *testing.T) {
	const source = `enum Inner:
    case empty
    case held(island)
func choose(flag: bool) -> Int
uses alloc, islands, mem:
    unsafe:
        var value: Inner? = Inner.held(core.island_new(64))
        if flag:
            return 0
        value = Inner.held(core.island_new(128))
        if let inner = value:
            return 1
        return 0
func main() -> Int
uses alloc, islands, mem:
    return choose(false)
`
	program := dataflowBlockLocalProgram(t, source, true)
	fn := findFunction(t, program, "choose")
	if fn.ReleaseUnsupported != nil {
		t.Fatalf("pre-overwrite early exit quarantined: %+v", fn.ReleaseUnsupported)
	}
	if err := VerifyProgram(program); err != nil {
		t.Fatal(err)
	}
}

func TestNestedIslandActiveOverwriteRejectsRetiredSuccessorUseAndBackedgeV2(t *testing.T) {
	program := dataflowBlockLocalProgram(t, nestedIslandActiveOverwriteSourceV2, true)
	fn := findFunction(t, program, "main")
	ops := map[string]Operation{}
	for _, op := range fn.Ops {
		ops[op.ID] = op
	}
	oldID := ""
	markerBlock := BasicBlock{}
	markerIndex := -1
	for _, op := range fn.Ops {
		if op.Note == "owned overwrite drops previous value after RHS evaluation" {
			oldID = op.ReleaseUses[0].BindingID
		}
		if op.Note == nestedIslandActiveRootRebindNoteV2 {
			for _, block := range fn.Blocks {
				if block.ID != op.Block {
					continue
				}
				markerBlock = block
				for index, id := range block.Ops {
					if id == op.ID {
						markerIndex = index
					}
				}
			}
		}
	}
	if oldID == "" || markerIndex < 0 ||
		!releaseDataflowNestedIslandRetiresOldV2(fn, oldID, markerBlock, markerIndex, ops) {
		t.Fatal("canonical retirement proof missing")
	}
	for _, block := range fn.Blocks {
		if block.ID == markerBlock.ID || len(block.Preds) == 0 ||
			block.Preds[0] != markerBlock.ID || len(block.Ops) == 0 {
			continue
		}
		stale := ops[block.Ops[0]]
		stale.ReleaseUses = append(stale.ReleaseUses, ReleaseUseV1{
			Role: ReleaseUseDrop, BindingID: oldID,
			DescriptorID: fn.ReleaseBindings[0].DescriptorID,
		})
		ops[stale.ID] = stale
		if releaseDataflowNestedIslandRetiresOldV2(fn, oldID, markerBlock, markerIndex, ops) {
			t.Fatal("accepted stale old use in successor")
		}
		delete(ops, stale.ID)
		for _, op := range fn.Ops {
			if op.ID == stale.ID {
				ops[op.ID] = op
			}
		}
		break
	}
	for index := range fn.Blocks {
		if fn.Blocks[index].ID == markerBlock.ID || len(fn.Blocks[index].Preds) == 0 ||
			fn.Blocks[index].Preds[0] != markerBlock.ID {
			continue
		}
		fn.Blocks[index].Succs = append(fn.Blocks[index].Succs, markerBlock.ID)
		if releaseDataflowNestedIslandRetiresOldV2(fn, oldID, markerBlock, markerIndex, ops) {
			t.Fatal("accepted loop-carried backedge into old generation")
		}
		return
	}
	t.Fatal("missing successor to mutate")
}

func TestNestedIslandActiveOverwriteRejectsPredecessorCleanupRejoinV2(t *testing.T) {
	const source = `enum Inner:
    case empty
    case held(island)
func choose(flag: bool) -> Int
uses alloc, islands, mem:
    unsafe:
        var value: Inner? = Inner.held(core.island_new(64))
        if flag:
            return 0
        value = Inner.held(core.island_new(128))
        if let inner = value:
            return 1
        return 0
func main() -> Int
uses alloc, islands, mem:
    return choose(false)
`
	program := dataflowBlockLocalProgram(t, source, true)
	fn := findFunction(t, program, "choose")
	ops := map[string]Operation{}
	for _, op := range fn.Ops {
		ops[op.ID] = op
	}
	var old ReleaseBindingV1
	var birth Operation
	var marker BasicBlock
	markerIndex := -1
	for _, op := range fn.Ops {
		if op.Note == "owned overwrite drops previous value after RHS evaluation" {
			for _, binding := range fn.ReleaseBindings {
				if binding.ID == op.ReleaseUses[0].BindingID {
					old = binding
				}
			}
		}
	}
	for _, op := range fn.Ops {
		if op.ID+":output:0" == old.BirthID {
			birth = op
		}
		if op.Note == nestedIslandActiveRootRebindNoteV2 {
			for _, block := range fn.Blocks {
				if block.ID != op.Block {
					continue
				}
				marker = block
				for index, id := range block.Ops {
					if id == op.ID {
						markerIndex = index
					}
				}
			}
		}
	}
	if old.ID == "" || birth.ID == "" || markerIndex < 0 ||
		!releaseDataflowNestedIslandOldPathV2(fn, old, birth, marker, markerIndex, ops) {
		t.Fatal("canonical early-return old path not proved")
	}
	for index := range fn.Blocks {
		if fn.Blocks[index].ID == marker.ID || len(fn.Blocks[index].Succs) != 0 ||
			len(fn.Blocks[index].Ops) != 1 ||
			ops[fn.Blocks[index].Ops[0]].Kind != OpReturn {
			continue
		}
		fn.Blocks[index].Succs = []string{marker.ID}
		fn.Blocks[index].Exit = false
		for candidate := range fn.Blocks {
			if fn.Blocks[candidate].ID == marker.ID {
				fn.Blocks[candidate].Preds = append(fn.Blocks[candidate].Preds, fn.Blocks[index].ID)
			}
		}
		if releaseDataflowNestedIslandOldPathV2(fn, old, birth, marker, markerIndex, ops) {
			t.Fatal("accepted released old owner on rejoining predecessor")
		}
		return
	}
	t.Fatal("missing early-return predecessor")
}
