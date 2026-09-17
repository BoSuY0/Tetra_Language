package plir

import (
	"encoding/json"
	"strings"
	"testing"

	"tetra_language/compiler/internal/releasecontract"
)

const inoutBorrowedDestinationSourceV1 = `
struct Pair:
    left: []u8
    right: []u8
func move(src: consume Pair, out: inout Pair) -> Int:
    out = src
    return 0
func replace_view(view: []u8) -> Int uses alloc, mem:
    let src = Pair(left: make_u8(19), right: make_u8(37))
    var out = Pair(left: view, right: view)
    move(src, out)
    return out.left.len + out.right.len - 56
func main() -> Int uses alloc, mem:
    let view = make_u8(5)
    let result = replace_view(view)
    return result + view.len - 5
`

func TestInoutBorrowedDestinationHasInactiveIncomingCleanup(t *testing.T) {
	b, _ := rawAggregateFunctionBuilderV1(t, inoutBorrowedDestinationSourceV1, "replace_view")
	fn := Function{Name: "replace_view", ReleaseBindings: b.releaseBindings,
		Ops: b.ops, Blocks: b.blocks, CleanupPlan: b.cleanupPlan()}
	for _, value := range b.values {
		fn.Values = append(fn.Values, value)
	}
	if err := VerifyInactiveInoutInputsV1(fn, b.releasePool); err != nil {
		t.Fatal(err)
	}
	if err := verifyRawAggregateV1(b, fn); err != nil {
		t.Fatal(err)
	}
	inactive, consumes, produces := 0, 0, 0
	for _, op := range fn.Ops {
		if op.CallTarget != "move" {
			continue
		}
		inactive += len(op.InactiveInout)
		for _, use := range op.ReleaseUses {
			if use.Role == ReleaseUseConsume {
				consumes++
			}
			if use.Role == ReleaseUseProduce {
				produces++
			}
		}
	}
	if inactive != 1 || consumes != 1 || produces != 1 {
		t.Fatalf("inactive=%d consumes=%d produces=%d", inactive, consumes, produces)
	}
	for _, binding := range fn.ReleaseBindings {
		if binding.ValueID == "param:view" {
			t.Fatal("borrowed parameter acquired fabricated allocation authority")
		}
	}
}

func TestInoutMixedDestinationPreservesExactOwnedLeaf(t *testing.T) {
	source := strings.Replace(inoutBorrowedDestinationSourceV1, "left: view",
		"left: make_u8(7)", 1)
	b, _ := rawAggregateFunctionBuilderV1(t, source, "replace_view")
	original := Function{Name: "replace_view", ReleaseBindings: b.releaseBindings,
		Ops: b.ops, Blocks: b.blocks, CleanupPlan: b.cleanupPlan()}
	for _, value := range b.values {
		original.Values = append(original.Values, value)
	}
	if err := VerifyInactiveInoutInputsV1(original, b.releasePool); err != nil {
		t.Fatal(err)
	}
	if err := verifyRawAggregateV1(b, original); err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(original)
	if err != nil {
		t.Fatal(err)
	}
	for _, change := range []string{"token", "binding", "owned-path", "borrowed-path",
		"input", "call-input", "consume-role", "consume-descriptor", "missing-consume",
		"duplicate-consume", "descriptor", "state", "missing-owned", "earlier-consume"} {
		t.Run(change, func(t *testing.T) {
			var fn Function
			if err := json.Unmarshal(data, &fn); err != nil {
				t.Fatal(err)
			}
			originIndex, callIndex := -1, -1
			for i, op := range fn.Ops {
				if len(op.AggregateViews) != 0 {
					originIndex = i
				}
				if len(op.InactiveInout) != 0 {
					callIndex = i
				}
			}
			if originIndex < 0 || callIndex < 0 {
				t.Fatal("missing mixed inout proof")
			}
			origin, call := &fn.Ops[originIndex], &fn.Ops[callIndex]
			if len(origin.AggregateConstructor) != 1 || len(call.ReleaseUses) != 3 {
				t.Fatal("mixed call must consume source aggregate and old owned leaf, then produce out")
			}
			row := &origin.AggregateConstructor[0]
			bindingID := row.SourceBindingID
			switch change {
			case "token":
				row.SourceTokenValueID = "forged-token"
			case "binding":
				row.SourceBindingID = "forged-binding"
			case "owned-path":
				row.TargetLeafPath = "right"
			case "borrowed-path":
				origin.AggregateViews[0].LeafPath = "left"
			case "input":
				origin.Inputs[0] = "param:view"
			case "call-input":
				call.Inputs = call.Inputs[:2]
			case "missing-owned":
				origin.AggregateConstructor = nil
			case "earlier-consume":
				op := Operation{ID: "earlier-consume", Kind: OpCall, Block: call.Block,
					ReleaseUses: []ReleaseUseV1{{Role: ReleaseUseConsume, BindingID: bindingID}}}
				fn.Ops = append(fn.Ops[:callIndex], append([]Operation{op}, fn.Ops[callIndex:]...)...)
			}
			for i := range call.ReleaseUses {
				use := &call.ReleaseUses[i]
				if use.BindingID != bindingID {
					continue
				}
				switch change {
				case "consume-role":
					use.Role = ReleaseUseTransfer
				case "consume-descriptor":
					use.DescriptorID = "forged-descriptor"
				case "missing-consume":
					call.ReleaseUses = append(call.ReleaseUses[:i], call.ReleaseUses[i+1:]...)
				case "duplicate-consume":
					call.ReleaseUses = append(call.ReleaseUses, *use)
				}
				break
			}
			for i := range fn.ReleaseBindings {
				binding := &fn.ReleaseBindings[i]
				if binding.ID == bindingID {
					if change == "descriptor" {
						binding.DescriptorID = call.InactiveInout[0].DescriptorID
					}
					if change == "state" {
						binding.DropFlags = []releasecontract.ReleaseDropFlagBindingV1{
							{Mode: releasecontract.ReleaseDropFlagAlwaysClear},
						}
					}
				}
			}
			if err := VerifyInactiveInoutInputsV1(fn, b.releasePool); err == nil {
				t.Fatalf("accepted changed mixed inout %s", change)
			}
		})
	}
}

func TestInoutBorrowedAliasRejectsBrokenProvenanceChain(t *testing.T) {
	source := strings.Replace(inoutBorrowedDestinationSourceV1,
		"    var out = Pair(left: view, right: view)",
		"    let first = view\n    let alias = first\n"+
			"    var out = Pair(left: alias, right: alias)", 1)
	b, _ := rawAggregateFunctionBuilderV1(t, source, "replace_view")
	original := Function{Name: "replace_view", ReleaseBindings: b.releaseBindings,
		Ops: b.ops, Blocks: b.blocks, CleanupPlan: b.cleanupPlan()}
	for _, value := range b.values {
		original.Values = append(original.Values, value)
	}
	if err := VerifyInactiveInoutInputsV1(original, b.releasePool); err != nil {
		t.Fatal(err)
	}
	if err := verifyRawAggregateV1(b, original); err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(original)
	if err != nil {
		t.Fatal(err)
	}
	for _, change := range []string{"mutable", "borrow", "provenance", "allocation", "type",
		"missing-source", "cycle", "assignment-kind", "assignment-block", "duplicate-write",
		"root-move", "fake-parameter", "allocation-binding", "assignment-release"} {
		t.Run(change, func(t *testing.T) {
			var fn Function
			if err := json.Unmarshal(data, &fn); err != nil {
				t.Fatal(err)
			}
			assignment := -1
			for index, op := range fn.Ops {
				if op.Kind == OpAssign && releaseOperationValuesContain("local:alias", op.Outputs) {
					assignment = index
				}
			}
			if assignment < 0 {
				t.Fatal("missing alias assignment")
			}
			for i := range fn.Values {
				value := &fn.Values[i]
				if value.ID == "param:view" && change == "root-move" {
					value.Borrow = BorrowMove
				}
				if value.ID != "local:alias" {
					continue
				}
				switch change {
				case "mutable":
					value.Mutable = true
				case "borrow":
					value.Borrow = BorrowMut
				case "provenance":
					value.Provenance.Kind = ProvenanceUnknown
				case "allocation":
					value.Alloc = &AllocIntent{Builtin: "make_u8"}
				case "type":
					value.Type = "[]i32"
				case "fake-parameter":
					value.Kind, value.Borrow = ValueParam, BorrowImm
					value.Provenance.Kind = ProvenanceParam
				}
			}
			op := &fn.Ops[assignment]
			switch change {
			case "missing-source":
				op.Inputs[0] = "missing"
			case "cycle":
				op.Inputs[0] = "alias"
			case "assignment-kind":
				op.Kind = OpCall
			case "assignment-block":
				op.Block = "other-block"
			case "assignment-release":
				op.ReleaseUses = []ReleaseUseV1{{Role: ReleaseUseTransfer, BindingID: "fake"}}
			case "allocation-binding":
				fn.ReleaseBindings = append(fn.ReleaseBindings,
					ReleaseBindingV1{ID: "fake-owned-alias", ValueID: "local:alias"})
			case "duplicate-write":
				duplicate := *op
				duplicate.ID += "-duplicate"
				fn.Ops = append(fn.Ops[:assignment], append([]Operation{duplicate},
					fn.Ops[assignment:]...)...)
			}
			if err := VerifyInactiveInoutInputsV1(fn, b.releasePool); err == nil {
				t.Fatalf("accepted broken borrowed alias chain: %s", change)
			}
		})
	}
}

func TestInoutBorrowedDestinationRejectsForgedInactiveProof(t *testing.T) {
	b, _ := rawAggregateFunctionBuilderV1(t, inoutBorrowedDestinationSourceV1, "replace_view")
	original := Function{Name: "replace_view", ReleaseBindings: b.releaseBindings,
		Ops: b.ops, Blocks: b.blocks, CleanupPlan: b.cleanupPlan()}
	for _, value := range b.values {
		original.Values = append(original.Values, value)
	}
	data, err := json.Marshal(original)
	if err != nil {
		t.Fatal(err)
	}
	for _, change := range []string{
		"kind", "borrow", "provenance", "allocation", "missing-field", "duplicate-index",
		"leaf", "source-input", "origin", "call-kind", "argument", "descriptor", "write",
		"birth", "duplicate-operation",
	} {
		t.Run(change, func(t *testing.T) {
			var fn Function
			if err := json.Unmarshal(data, &fn); err != nil {
				t.Fatal(err)
			}
			callIndex, originIndex := -1, -1
			for index, op := range fn.Ops {
				if len(op.InactiveInout) != 0 {
					callIndex = index
				}
				if len(op.AggregateViews) != 0 {
					originIndex = index
				}
			}
			if callIndex < 0 || originIndex < 0 {
				t.Fatal("missing inactive proof fixture")
			}
			origin, call := &fn.Ops[originIndex], &fn.Ops[callIndex]
			for index := range fn.Values {
				value := &fn.Values[index]
				if value.ID != "param:view" {
					continue
				}
				switch change {
				case "kind":
					value.Kind = ValueLocal
				case "borrow":
					value.Borrow = BorrowMove
				case "provenance":
					value.Provenance.Kind = ProvenanceUnknown
				case "allocation":
					value.Alloc = &AllocIntent{Builtin: "make_u8"}
				}
			}
			switch change {
			case "missing-field":
				origin.AggregateViews = origin.AggregateViews[:1]
			case "duplicate-index":
				origin.AggregateViews[1].InputIndex = origin.AggregateViews[0].InputIndex
			case "leaf":
				origin.AggregateViews[0].LeafPath = "forged"
			case "source-input":
				origin.Inputs[0] = "src"
			case "origin":
				call.InactiveInout[0].ConstructorID = call.ID
			case "call-kind":
				call.Kind = OpAssign
			case "argument":
				call.InactiveInout[0].ParamIndex = 0
			case "descriptor":
				call.InactiveInout[0].DescriptorID = "missing"
			case "write":
				write := Operation{ID: "forged-write", Kind: OpAssign, Block: origin.Block,
					Inputs: []string{"src.left"}, Outputs: []string{"out.left"}}
				fn.Ops = append(fn.Ops[:callIndex], append([]Operation{write}, fn.Ops[callIndex:]...)...)
			case "birth":
				for index := range fn.ReleaseBindings {
					if fn.ReleaseBindings[index].ValueID == "local:out" {
						fn.ReleaseBindings[index].BirthID = origin.ID + ":output:0"
					}
				}
			case "duplicate-operation":
				origin.ID = call.ID
			}
			if err := VerifyInactiveInoutInputsV1(fn, b.releasePool); err == nil {
				t.Fatalf("accepted %s mutation", change)
			}
		})
	}
}
