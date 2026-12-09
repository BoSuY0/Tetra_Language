package plir

import (
	"strings"
	"testing"
)

const nestedIslandActiveGenerationSourceV4 = `enum Inner:
    case empty
    case held(island)
func main() -> Int
uses alloc, islands, mem:
    unsafe:
        var value: Inner? = Inner.held(core.island_new(64))
        value = Inner.held(core.island_new(128))
        value = Inner.held(core.island_new(256))
        value = Inner.held(core.island_new(512))
        return 0
`

func nestedIslandActiveGenerationSourceForTestV4(sites int, heldFirst bool) string {
	source := nestedIslandActiveGenerationSourceV4
	if sites == 5 {
		source = strings.Replace(source, "        return 0\n",
			"        value = Inner.held(core.island_new(1024))\n"+
				"        value = Inner.held(core.island_new(2048))\n        return 0\n", 1)
	}
	if heldFirst {
		source = strings.Replace(source,
			"    case empty\n    case held(island)",
			"    case held(island)\n    case empty", 1)
	}
	return source
}

func TestNestedIslandActiveGenerationPlanV4(t *testing.T) {
	for _, test := range []struct {
		name      string
		sites     int
		heldFirst bool
	}{
		{"three-held-last", 3, false},
		{"three-held-first", 3, true},
		{"five-held-last", 5, false},
		{"five-held-first", 5, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			program := dataflowBlockLocalProgram(t,
				nestedIslandActiveGenerationSourceForTestV4(test.sites, test.heldFirst), true)
			fn := findFunction(t, program, "main")
			if fn.ReleaseUnsupported != nil {
				t.Fatalf("finite chain quarantined: %+v", fn.ReleaseUnsupported)
			}
			if err := VerifyProgram(program); err != nil {
				t.Fatal(err)
			}
			if err := verifyCanonicalReleaseLifecycleWithDescriptorsV1(
				fn, releaseDescriptorsInPool(program.ReleaseDescriptorPool)); err != nil {
				t.Fatal(err)
			}
			ordinal := ":1"
			if test.heldFirst {
				ordinal = ":0"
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
					len(op.Inputs) != 1 || !strings.HasSuffix(op.Inputs[0], ordinal) {
					t.Fatalf("site %d lacks exact held transfer and old drop", index)
				}
				old := fn.Ops[index-2].ReleaseUses[0].BindingID
				next := fn.Ops[index-1].ReleaseUses[1].BindingID
				if old == "" || next == "" || old == next ||
					markers != 0 && old != previousTarget {
					t.Fatalf("site %d old=%q prior=%q next=%q", index, old, previousTarget, next)
				}
				previousTarget = next
				markers++
			}
			if markers != test.sites || produces != 1+2*test.sites ||
				drops != test.sites || transfers != test.sites {
				t.Fatalf("markers/produce/drop/transfer=%d/%d/%d/%d, want sites=%d",
					markers, produces, drops, transfers, test.sites)
			}
		})
	}
}

func TestNestedIslandActiveGenerationMutationsV4(t *testing.T) {
	program := dataflowBlockLocalProgram(t,
		nestedIslandActiveGenerationSourceForTestV4(5, false), true)
	fn := findFunction(t, program, "main")
	descriptors := releaseDescriptorsInPool(program.ReleaseDescriptorPool)
	if err := verifyCanonicalReleaseLifecycleWithDescriptorsV1(fn, descriptors); err != nil {
		t.Fatal(err)
	}
	var markers []int
	for index, op := range fn.Ops {
		if op.Note == nestedIslandActiveRootRebindNoteV2 {
			markers = append(markers, index)
		}
	}
	if len(markers) != 5 {
		t.Fatalf("checked sites=%d, want 5", len(markers))
	}
	first, middle, last := markers[0], markers[2], markers[4]
	firstOld := fn.Ops[first-2].ReleaseUses[0].BindingID
	firstTarget := fn.Ops[first-1].ReleaseUses[1].BindingID
	middleTarget := fn.Ops[middle-1].ReleaseUses[1].BindingID
	lastTarget := fn.Ops[last-1].ReleaseUses[1].BindingID
	mutations := []struct {
		name   string
		change func(*Function)
	}{
		{"first-producer-binding", func(v *Function) {
			v.Ops[first-5].ReleaseUses[0].BindingID = firstOld
		}},
		{"middle-old-generation", func(v *Function) {
			v.Ops[middle-2].ReleaseUses[0].BindingID = firstOld
		}},
		{"last-old-generation", func(v *Function) {
			v.Ops[last-2].ReleaseUses[0].BindingID = firstTarget
		}},
		{"middle-target-birth", func(v *Function) {
			for index := range v.ReleaseBindings {
				if v.ReleaseBindings[index].ID == middleTarget {
					v.ReleaseBindings[index].BirthID = v.Ops[first-1].ID + ":output:0"
				}
			}
		}},
		{"last-target-reuses-middle", func(v *Function) {
			v.Ops[last-1].ReleaseUses[1].BindingID = middleTarget
		}},
		{"last-producer-reuses-first-source", func(v *Function) {
			v.Ops[last-5].Source = v.Ops[first-5].Source
		}},
		{"middle-assignment-reuses-first-source", func(v *Function) {
			for _, index := range []int{middle - 2, middle - 1, middle} {
				v.Ops[index].Source = v.Ops[first].Source
			}
		}},
		{"last-marker-ordinal", func(v *Function) {
			v.Ops[last].Inputs[0] = "active_sum:enum:Inner.held:0"
		}},
		{"last-marker-renamed", func(v *Function) {
			v.Ops[last].Note = "ordinary assignment"
		}},
		{"stale-first-after-middle", func(v *Function) {
			v.Ops[middle+1].ReleaseUses = append(v.Ops[middle+1].ReleaseUses,
				ReleaseUseV1{Role: ReleaseUseDrop, BindingID: firstOld})
		}},
		{"missing-final-cleanup", func(v *Function) {
			for index, action := range v.CleanupPlan {
				if action.ReleaseBindingID == lastTarget {
					v.CleanupPlan = append(v.CleanupPlan[:index], v.CleanupPlan[index+1:]...)
					return
				}
			}
		}},
		{"backedge-after-last", func(v *Function) {
			for index := range v.Blocks {
				if v.Blocks[index].ID != v.Ops[last].Block {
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
			changed.CleanupPlan = append([]CleanupAction(nil), fn.CleanupPlan...)
			changed.Blocks = append([]BasicBlock(nil), fn.Blocks...)
			for index := range changed.Blocks {
				changed.Blocks[index].Ops = append([]string(nil), fn.Blocks[index].Ops...)
				changed.Blocks[index].Preds = append([]string(nil), fn.Blocks[index].Preds...)
				changed.Blocks[index].Succs = append([]string(nil), fn.Blocks[index].Succs...)
			}
			mutation.change(&changed)
			if err := verifyCanonicalReleaseLifecycleWithDescriptorsV1(
				changed, descriptors); err == nil {
				t.Fatal("forged finite generation chain passed canonical lifecycle")
			}
		})
	}
}
