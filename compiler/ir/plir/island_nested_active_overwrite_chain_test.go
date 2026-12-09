package plir

import (
	"strings"
	"testing"
)

const nestedIslandActiveChainSourceV3 = `enum Inner:
    case empty
    case held(island)
func main() -> Int
uses alloc, islands, mem:
    unsafe:
        var value: Inner? = Inner.held(core.island_new(64))
        value = Inner.held(core.island_new(128))
        value = Inner.held(core.island_new(256))
        return 0
`

func TestNestedIslandActiveChainPlanV3(t *testing.T) {
	for _, test := range []struct {
		name, source string
		ordinal      string
	}{
		{"held-last", nestedIslandActiveChainSourceV3, ":1"},
		{"held-first", strings.Replace(nestedIslandActiveChainSourceV3,
			"    case empty\n    case held(island)",
			"    case held(island)\n    case empty", 1), ":0"},
	} {
		t.Run(test.name, func(t *testing.T) {
			program := dataflowBlockLocalProgram(t, test.source, true)
			fn := findFunction(t, program, "main")
			if fn.ReleaseUnsupported != nil {
				t.Fatalf("chain quarantined: %+v", fn.ReleaseUnsupported)
			}
			if err := VerifyProgram(program); err != nil {
				t.Fatal(err)
			}
			if err := verifyCanonicalReleaseLifecycleWithDescriptorsV1(
				fn, releaseDescriptorsInPool(program.ReleaseDescriptorPool),
			); err != nil {
				t.Fatalf("canonical chain lifecycle: %v", err)
			}
			markers, produces, drops, transfers := 0, 0, 0, 0
			previousTarget := ""
			for index, op := range fn.Ops {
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
				if op.Note != nestedIslandActiveRootRebindNoteV2 {
					continue
				}
				if index < 2 || len(fn.Ops[index-1].ReleaseUses) != 2 ||
					len(fn.Ops[index-2].ReleaseUses) != 1 ||
					!strings.HasSuffix(op.Inputs[0], test.ordinal) {
					t.Fatalf("site %d has no exact held transfer and old drop", index)
				}
				old := fn.Ops[index-2].ReleaseUses[0].BindingID
				next := fn.Ops[index-1].ReleaseUses[1].BindingID
				if old == "" || next == "" || old == next ||
					markers == 1 && old != previousTarget {
					t.Fatalf("site %d old=%q prior=%q next=%q", index, old, previousTarget, next)
				}
				previousTarget = next
				markers++
			}
			if markers != 2 || produces != 5 || drops != 2 || transfers != 2 {
				t.Fatalf("chain markers/produce/drop/transfer=%d/%d/%d/%d",
					markers, produces, drops, transfers)
			}
		})
	}
}

func TestNestedIslandActiveChainPlanMutationsV3(t *testing.T) {
	program := dataflowBlockLocalProgram(t, nestedIslandActiveChainSourceV3, true)
	fn := findFunction(t, program, "main")
	descriptors := releaseDescriptorsInPool(program.ReleaseDescriptorPool)
	if err := verifyCanonicalReleaseLifecycleWithDescriptorsV1(fn, descriptors); err != nil {
		t.Fatal(err)
	}
	markers := []int{}
	for index, op := range fn.Ops {
		if op.Note == nestedIslandActiveRootRebindNoteV2 {
			markers = append(markers, index)
		}
	}
	if len(markers) != 2 {
		t.Fatalf("active sites=%d", len(markers))
	}
	first, second := markers[0], markers[1]
	firstOld := fn.Ops[first-2].ReleaseUses[0].BindingID
	firstStaged := fn.Ops[first-1].ReleaseUses[0].BindingID
	firstTarget := fn.Ops[first-1].ReleaseUses[1].BindingID
	secondStaged := fn.Ops[second-1].ReleaseUses[0].BindingID
	mutations := []struct {
		name   string
		change func(*Function)
	}{
		{"second-old-is-g0", func(v *Function) { v.Ops[second-2].ReleaseUses[0].BindingID = firstOld }},
		{
			"second-old-is-scratch",
			func(v *Function) { v.Ops[second-2].ReleaseUses[0].BindingID = firstStaged },
		},
		{
			"second-transfer-reuses-first-scratch",
			func(v *Function) { v.Ops[second-1].ReleaseUses[0].BindingID = firstStaged },
		},
		{
			"second-produce-reuses-g1",
			func(v *Function) { v.Ops[second-1].ReleaseUses[1].BindingID = firstTarget },
		},
		{
			"second-producer-reuses-first-scratch",
			func(v *Function) { v.Ops[second-5].ReleaseUses[0].BindingID = firstStaged },
		},
		{"second-marker-root", func(v *Function) { v.Ops[second].Outputs[0] = "other" }},
		{
			"second-marker-ordinal",
			func(v *Function) { v.Ops[second].Inputs[0] = "active_sum:enum:Inner.held:0" },
		},
		{"second-marker-source", func(v *Function) { v.Ops[second].Source = v.Ops[first].Source }},
		{"duplicate-producer-source", func(v *Function) {
			v.Ops[second-5].Source = v.Ops[first-5].Source
		}},
		{"duplicate-assignment-source", func(v *Function) {
			for _, index := range []int{second - 2, second - 1, second} {
				v.Ops[index].Source = v.Ops[first].Source
			}
		}},
		{"second-target-birth", func(v *Function) {
			for index := range v.ReleaseBindings {
				if v.ReleaseBindings[index].ID == firstTarget {
					v.ReleaseBindings[index].BirthID = v.Ops[first-5].ID + ":output:0"
				}
			}
		}},
		{"stale-g0-after-first", func(v *Function) {
			v.Ops[second-5].ReleaseUses = append(v.Ops[second-5].ReleaseUses,
				ReleaseUseV1{Role: ReleaseUseDrop, BindingID: firstOld})
		}},
		{"stale-g1-after-second", func(v *Function) {
			v.Ops[second+1].ReleaseUses = append(v.Ops[second+1].ReleaseUses,
				ReleaseUseV1{Role: ReleaseUseDrop, BindingID: firstTarget})
		}},
		{"duplicate-second-transfer", func(v *Function) {
			v.Ops[second-1].ReleaseUses = append(v.Ops[second-1].ReleaseUses,
				ReleaseUseV1{Role: ReleaseUseTransfer, BindingID: secondStaged})
		}},
		{"alias-between-generations", func(v *Function) {
			blockID := v.Ops[first].Block
			alias := Operation{ID: "op_chain_alias_v3", Block: blockID,
				Kind: OpAssign, Source: v.Ops[first].Source,
				Inputs: []string{"value"}, Outputs: []string{"saved"}}
			v.Ops = append(v.Ops, alias)
			for index := range v.Blocks {
				if v.Blocks[index].ID != blockID {
					continue
				}
				for position, id := range v.Blocks[index].Ops {
					if id != v.Ops[first].ID {
						continue
					}
					v.Blocks[index].Ops = append(v.Blocks[index].Ops[:position+1],
						append([]string{alias.ID}, v.Blocks[index].Ops[position+1:]...)...)
					return
				}
			}
		}},
		{"backedge-to-generation", func(v *Function) {
			for index := range v.Blocks {
				if v.Blocks[index].ID != v.Ops[second].Block {
					continue
				}
				v.Blocks[index].Succs = append(v.Blocks[index].Succs, v.Blocks[index].ID)
				v.Blocks[index].Preds = append(v.Blocks[index].Preds, v.Blocks[index].ID)
			}
		}},
	}
	for _, mutation := range mutations {
		t.Run(mutation.name, func(t *testing.T) {
			changed := fn
			changed.Ops = append([]Operation(nil), fn.Ops...)
			for index := range changed.Ops {
				changed.Ops[index].Inputs = append([]string(nil), fn.Ops[index].Inputs...)
				changed.Ops[index].Outputs = append([]string(nil), fn.Ops[index].Outputs...)
				changed.Ops[index].ReleaseUses = append([]ReleaseUseV1(nil), fn.Ops[index].ReleaseUses...)
			}
			changed.ReleaseBindings = append([]ReleaseBindingV1(nil), fn.ReleaseBindings...)
			changed.Blocks = append([]BasicBlock(nil), fn.Blocks...)
			for index := range changed.Blocks {
				changed.Blocks[index].Ops = append([]string(nil), fn.Blocks[index].Ops...)
				changed.Blocks[index].Preds = append([]string(nil), fn.Blocks[index].Preds...)
				changed.Blocks[index].Succs = append([]string(nil), fn.Blocks[index].Succs...)
			}
			mutation.change(&changed)
			if err := verifyCanonicalReleaseLifecycleWithDescriptorsV1(
				changed, descriptors,
			); err == nil {
				t.Fatal("forged generation chain passed canonical PLIR lifecycle")
			}
		})
	}
}
