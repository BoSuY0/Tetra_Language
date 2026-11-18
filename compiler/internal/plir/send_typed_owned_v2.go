package plir

import (
	"fmt"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/semantics/model"
)

type SendTypedOwnedOperationV2 struct {
	ExplicitV2 bool                   `json:"explicit_v2"`
	Fact       model.SendTypedOwnedV2 `json:"fact"`
}

// A mailbox handoff is a direct consume call, not an unmodelled actor-send
// event. The predecessor consume and CFG verifiers still check every claim.
func (b *builder) walkSendTypedOwnedV2(expr frontend.Expr, target string) bool {
	call, direct := expr.(*frontend.CallExpr)
	if !direct || !b.fn.ExplicitMemoryRuntimeV2 {
		return false
	}
	fact, checked := b.fn.SendTypedOwnedV2[call]
	if !checked {
		return false
	}
	if b.frameIsReleaseQuarantinedV1() || fact.DescriptorID == "" {
		b.setReleaseError("plir: typed mailbox owner lacks a materialized checked descriptor")
		return true
	}
	switch call.Name {
	case "core.send_typed":
		if len(call.Args) != 2 || fact.Kind != "send_typed owned payload" || fact.PayloadOwner == "" {
			b.setReleaseError("plir: invalid checked typed-send owner")
			return true
		}
		b.walkExpr(call.Args[0], "")
		arg := call.Args[1]
		if fact.Temporary {
			b.walkExpr(arg, fact.PayloadOwner)
			arg = &frontend.IdentExpr{At: arg.Pos(), Name: fact.PayloadOwner}
		}
		op := Operation{
			Kind: OpCall, Source: sourceString(call.At),
			Inputs:       callInputs([]frontend.Expr{call.Args[0], arg}),
			CallDispatch: CallDispatchDirect, CallTarget: "core.send_typed",
			Note:             "core.send_typed explicit-v2 process-root terminal consume",
			SendTypedOwnedV2: &SendTypedOwnedOperationV2{ExplicitV2: true, Fact: fact},
		}
		if target != "" {
			op.Outputs = []string{b.ensureCallResultValue(target, "core.send_typed", call.At)}
		}
		index := len(b.ops)
		b.addOperation(op)
		if b.consumeOwnedSumArgumentLeavesV3(index, arg, fact.TypeName, fact.DescriptorID) {
			b.appendSendTypedConsumedProofViewsV2(index)
			return true
		}
		use, live := b.terminalReleaseUseForValue(fact.PayloadOwner,
			ReleaseUseConsume, fact.DescriptorID)
		if !live {
			b.setReleaseError("plir: typed-send owner %s has no live exact binding", fact.PayloadOwner)
			return true
		}
		b.carryConsumedAggregateFieldV1(index, fact.PayloadOwner, fact.PayloadOwner, "", use)
		b.ops[index].ReleaseUses = append(b.ops[index].ReleaseUses, use)
		b.appendSendTypedConsumedProofViewsV2(index)
	case "core.recv_typed":
		if len(call.Args) != 0 || fact.Kind != "recv_typed owned birth" ||
			target == "" || target != fact.PayloadOwner {
			b.setReleaseError("plir: owned typed receive requires named result storage")
			return true
		}
		output := b.ensureCallResultValue(target, fact.TypeName, call.At)
		index := len(b.ops)
		b.addOperation(Operation{
			Kind: OpCall, Source: sourceString(call.At), Outputs: []string{output},
			CallDispatch: CallDispatchDirect, CallTarget: "core.recv_typed",
			Note:             "core.recv_typed explicit-v2 process-root owned birth",
			SendTypedOwnedV2: &SendTypedOwnedOperationV2{ExplicitV2: true, Fact: fact},
		})
		birth := b.ops[index].ID + ":output:0"
		binding, err := releasecontract.FinalizeReleaseBindingV1(releasecontract.ReleaseBindingV1{
			ID: "binding:" + b.fn.Name + ":" + birth, FunctionID: b.fn.Name,
			ValueID: output, BirthID: birth, TypeName: fact.TypeName,
			DescriptorID: fact.DescriptorID,
			Tokens: releaseInheritedTokenBindings(
				b.releasePool, fact.DescriptorID, "owner-token:"+birth,
			),
			DropFlags: releaseAlwaysSetDropFlags(b.releasePool, fact.DescriptorID),
		}, b.releasePool)
		if err != nil {
			b.setReleaseError("plir: typed receive release birth: %v", err)
			return true
		}
		if err := b.addCallResultReleaseValues(binding, target, b.ops[index]); err != nil {
			b.setReleaseError("%v", err)
			return true
		}
		if err := b.registerReleaseBinding(binding, target); err != nil {
			b.setReleaseError("%v", err)
			return true
		}
		b.appendReleaseBirth(target, binding.ID)
		b.ops[index].ReleaseUses = append(b.ops[index].ReleaseUses, ReleaseUseV1{
			Role: ReleaseUseProduce, BindingID: binding.ID, DescriptorID: binding.DescriptorID,
			GuardIDs: releaseDescriptorGuardIDs(b.releasePool, binding.DescriptorID),
		})
	default:
		b.setReleaseError("plir: checked typed mailbox fact names an unrelated call")
	}
	return true
}

// The existing cleanup planner retires exact consumed aliases. Preserve a
// proof-only view of each terminal claim on this call so it retires the same
// canonical owner path, including constructor fields and received roots.
// These views do not create payload storage or a second release authority.
func (b *builder) appendSendTypedConsumedProofViewsV2(index int) {
	for _, use := range b.ops[index].ReleaseUses {
		if use.Role != ReleaseUseConsume {
			continue
		}
		binding := b.releaseBindingByID[use.BindingID]
		name := "send_typed_owned_claim@" + b.ops[index].ID + "@" + use.BindingID
		b.addValue(Value{ID: valueID(ValueView, name), Kind: ValueView,
			Type: binding.TypeName, Region: "fn:" + b.fn.Name,
			Lifetime: Lifetime{Owner: binding.ValueID}, Borrow: BorrowImm,
			Escape:     EscapeNoEscape,
			Provenance: Provenance{Kind: ProvenanceStack, Root: binding.ValueID},
		})
		b.ops[index].Inputs = append(b.ops[index].Inputs, name)
	}
}

func verifySendTypedOwnedOperationsV2(prog *Program) error {
	descriptors := releaseDescriptorsInPool(prog.ReleaseDescriptorPool)
	for _, fn := range prog.Funcs {
		valueTypes := make(map[string]string, len(fn.Values))
		for _, value := range fn.Values {
			valueTypes[value.ID] = value.Type
		}
		for position := range fn.Ops {
			witness := fn.Ops[position].SendTypedOwnedV2
			if witness == nil {
				continue
			}
			op := fn.Ops[position]
			fact := witness.Fact
			descriptor, known := descriptors[fact.DescriptorID]
			valid := witness.ExplicitV2 && known && fact.TypeName != "" &&
				descriptor.Layout.Kind == releasecontract.ReleaseLayoutEnum &&
				op.Kind == OpCall && op.CallDispatch == CallDispatchDirect && fn.ReleaseUnsupported == nil
			switch fact.Kind {
			case "send_typed owned payload":
				valid = valid && op.CallTarget == "core.send_typed" && fact.PayloadOwner != "" &&
					releaseOperationValuesContain("local:"+fact.PayloadOwner, op.Inputs) &&
					valueTypes["local:"+fact.PayloadOwner] == fact.TypeName
				for _, use := range op.ReleaseUses {
					valid = valid && use.Role == ReleaseUseConsume
				}
			case "recv_typed owned birth":
				valid = valid && op.CallTarget == "core.recv_typed" && len(op.Inputs) == 0 &&
					len(op.Outputs) == 1 && len(op.ReleaseUses) == 1 &&
					op.ReleaseUses[0].Role == ReleaseUseProduce &&
					op.ReleaseUses[0].DescriptorID == fact.DescriptorID &&
					valueTypes[op.Outputs[0]] == fact.TypeName
			default:
				valid = false
			}
			if !valid || len(op.ReleaseUses) == 0 {
				return fmt.Errorf(
					"plir verifier: %s invalid explicit-v2 process-root typed mailbox proof", fn.Name,
				)
			}
		}
	}
	return nil
}
