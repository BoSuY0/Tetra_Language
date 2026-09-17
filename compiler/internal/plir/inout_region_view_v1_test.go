package plir

import (
	"encoding/json"
	"testing"
)

func TestInactiveRegionViewRequiresLiveIslandAuthority(t *testing.T) {
	const source = `
func exercise() -> Int uses alloc, islands, mem:
    unsafe:
        let owner: island = core.island_new(128)
        let view = core.island_make_u8(owner, 5)
        drop(owner)
        return 0
func main() -> Int:
    return 0
`
	b, _ := rawAggregateFunctionBuilderV1(t, source, "exercise")
	before := -1
	for index, op := range b.ops {
		if op.Kind == OpRelease {
			before = index
			break
		}
	}
	if before < 0 {
		t.Fatal("missing island drop")
	}
	if !inactiveRegionSliceAtV1(b.valueIDForName("view"), b.values, b.ops,
		before, before, b.ops[before].Block, b.releaseBindings, b.releasePool) {
		t.Fatal("live region view rejected")
	}
	if inactiveRegionSliceAtV1(b.valueIDForName("view"), b.values, b.ops,
		before, before+1, b.ops[before].Block, b.releaseBindings, b.releasePool) {
		t.Fatal("dropped island supplied live inout views")
	}
	type fixture struct {
		Values   map[string]Value
		Ops      []Operation
		Bindings []ReleaseBindingV1
	}
	data, err := json.Marshal(fixture{b.values, b.ops, b.releaseBindings})
	if err != nil {
		t.Fatal(err)
	}
	for _, change := range []string{"builtin", "root", "region", "birth", "type", "element",
		"allocation-kind", "owner-input", "allocation-source", "owner-birth", "owner-descriptor",
		"missing-produce", "wrong-produce", "owned-view", "owner-call", "owner-write", "cfg"} {
		t.Run(change, func(t *testing.T) {
			var input fixture
			if err := json.Unmarshal(data, &input); err != nil {
				t.Fatal(err)
			}
			value := input.Values["alloc_intent:view"]
			switch change {
			case "builtin":
				value.Alloc.Builtin = "core.make_u8"
			case "root":
				value.Provenance.Root = "other"
			case "region":
				value.Region = "island:other"
			case "birth":
				value.Lifetime.Birth = "entry"
			case "type":
				value.Type = "[]u16"
			case "element":
				value.Alloc.ElementType = "u16"
			}
			input.Values[value.ID] = value
			for i := range input.Ops {
				op := &input.Ops[i]
				if op.Kind == OpAllocIntent {
					switch change {
					case "allocation-kind":
						op.Kind = OpCall
					case "owner-input":
						op.Inputs[0] = "other"
					case "allocation-source":
						op.Source = "forged-source"
					}
				}
				if op.CallTarget == "core.island_new" {
					switch change {
					case "owner-birth":
						op.CallTarget = "other"
					case "missing-produce":
						op.ReleaseUses = nil
					case "wrong-produce":
						op.ReleaseUses[0].Role = ReleaseUseConsume
					}
				}
			}
			call := before
			switch change {
			case "owner-descriptor":
				input.Bindings[0].DescriptorID = "other"
			case "owned-view":
				input.Bindings = append(input.Bindings,
					ReleaseBindingV1{ID: "forged-view-owner", ValueID: "alloc_intent:view"})
			case "owner-call", "owner-write", "cfg":
				op := Operation{ID: "intervening", Block: input.Ops[before].Block,
					Kind: OpCall, Inputs: []string{"owner"}}
				if change == "owner-write" {
					op.Kind, op.Outputs = OpAssign, []string{"owner"}
				}
				if change == "cfg" {
					op.Kind = OpControlFlowBoundary
				}
				input.Ops = append(input.Ops[:before], append([]Operation{op}, input.Ops[before:]...)...)
				call++
			}
			if inactiveRegionSliceAtV1("local:view", input.Values, input.Ops, before, call,
				b.ops[before].Block, input.Bindings, b.releasePool) {
				t.Fatalf("accepted broken region provenance: %s", change)
			}
		})
	}
}
