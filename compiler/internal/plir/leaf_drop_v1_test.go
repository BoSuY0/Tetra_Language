package plir

import (
	"encoding/json"
	"strings"
	"testing"

	"tetra_language/compiler/internal/releasecontract"
)

func TestPartialLeafDropSourceKeepsParentUntilCleanup(t *testing.T) {
	b, _ := rawAggregateFunctionBuilderV1(t, aggregateReleaseSourceV1, "dispose")
	bound, ok := b.releaseBindingForValue("value")
	if !ok {
		t.Fatalf("missing entry binding: %+v", b.releaseBindings)
	}
	if err := releasecontract.ValidateLeafDropV1(bound, "first",
		releaseDescriptorsInPool(b.releasePool)); err != nil {
		t.Fatalf("source leaf validation: %v; binding=%+v", err, bound)
	}
	var uses []ReleaseUseV1
	bindings := map[string]ReleaseBindingV1{}
	for _, binding := range b.releaseBindings {
		bindings[binding.ID] = binding
	}
	for _, op := range b.ops {
		for _, use := range op.ReleaseUses {
			if use.LeafPath == "" {
				continue
			}
			if err := verifyReleaseUse("dispose", op.ID, use, bindings,
				releaseDescriptorsInPool(b.releasePool), &op, ""); err != nil {
				t.Fatal(err)
			}
			uses = append(uses, use)
		}
	}
	if len(uses) != 2 || uses[0].LeafPath != "first" || uses[1].LeafPath != "second" ||
		uses[0].BindingID != uses[1].BindingID {
		t.Fatalf("source partial drops lost exact parent/leaf scopes: %+v", uses)
	}
	if _, live := b.releaseBindingForValue("value"); !live {
		t.Fatal("partial drop retired its parent's remaining cleanup authority")
	}
}

func TestPartialLeafDropLifecycleRejectsDuplicateEscapeAndMissingCleanup(t *testing.T) {
	b, _ := rawAggregateFunctionBuilderV1(t, aggregateReleaseSourceV1, "dispose")
	original := Function{Name: "dispose", ReleaseBindings: b.releaseBindings,
		Ops: b.ops, Blocks: b.blocks, CleanupPlan: b.cleanupPlan()}
	if err := verifyStraightLineReleaseLifecycle(original); err != nil {
		t.Fatal(err)
	}
	for _, change := range []string{"duplicate", "consume", "root-drop", "missing-cleanup", "role"} {
		t.Run(change, func(t *testing.T) {
			raw, err := json.Marshal(original)
			if err != nil {
				t.Fatal(err)
			}
			var fn Function
			if err := json.Unmarshal(raw, &fn); err != nil {
				t.Fatal(err)
			}
			first := -1
			for i, op := range fn.Ops {
				if len(op.ReleaseUses) > 0 && op.ReleaseUses[0].LeafPath != "" {
					first = i
					break
				}
			}
			if first < 0 {
				t.Fatal("missing partial drop")
			}
			switch change {
			case "duplicate":
				fn.Ops = append(fn.Ops, fn.Ops[first])
			case "consume", "root-drop":
				op := fn.Ops[first]
				op.ReleaseUses = append([]ReleaseUseV1(nil), op.ReleaseUses...)
				op.ReleaseUses[0].LeafPath = ""
				if change == "consume" {
					op.ReleaseUses[0].Role = ReleaseUseConsume
				}
				fn.Ops = append(fn.Ops, op)
			case "missing-cleanup":
				fn.CleanupPlan = nil
			case "role":
				fn.Ops[first].ReleaseUses[0].Role = ReleaseUseConsume
			}
			if err := verifyStraightLineReleaseLifecycle(fn); err == nil {
				t.Fatal("invalid partial lifecycle accepted")
			}
		})
	}
}

func TestPartialLeafDropNestedSourcePath(t *testing.T) {
	source := "struct Box:\n    bytes: []u8\n" + aggregateReleaseSourceV1
	source = strings.Replace(source, "first: []u8", "first: Box", 1)
	source = strings.Replace(source, "drop(value.first)", "drop(value.first.bytes)", 1)
	source = strings.Replace(source, "let pair = Pair(first: first, second: second)",
		"let inner = Box(bytes: first)\n    let pair = Pair(first: inner, second: second)", 1)
	b, _ := rawAggregateFunctionBuilderV1(t, source, "dispose")
	for _, op := range b.ops {
		for _, use := range op.ReleaseUses {
			if use.LeafPath == "first/bytes" {
				binding := b.releaseBindingByID[use.BindingID]
				if err := VerifyLeafDropOperationV1(binding, use.LeafPath, op); err != nil {
					t.Fatal(err)
				}
				return
			}
		}
	}
	t.Fatal("nested source field path lost its exact leaf scope")
}

func TestPartialLeafDropRejectsForeignSourceScope(t *testing.T) {
	b, _ := rawAggregateFunctionBuilderV1(t, aggregateReleaseSourceV1, "dispose")
	for _, op := range b.ops {
		for _, use := range op.ReleaseUses {
			if use.LeafPath == "" {
				continue
			}
			bindings := map[string]releasecontract.ReleaseBindingV1{}
			for _, binding := range b.releaseBindings {
				bindings[binding.ID] = binding
			}
			use.LeafPath = "second"
			if err := verifyReleaseUse("dispose", op.ID, use, bindings,
				releaseDescriptorsInPool(b.releasePool), &op, ""); err == nil {
				t.Fatal("partial drop scope was rebound to a sibling")
			}
			return
		}
	}
	t.Fatal("missing source partial drop")
}
