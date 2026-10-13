package lower

import (
	"crypto/sha256"
	"fmt"
	"reflect"
	"strings"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/plir"
	"tetra_language/compiler/internal/runtimeabi"
	"tetra_language/compiler/internal/semantics"
	"tetra_language/compiler/internal/semantics/model"
)

const sendTypedWholeConsumeV2 = "$send_typed_process_root_v2"

type modelSendTypedOwnedCallsV2 = model.SendTypedOwnedCallsV2

type sendTypedIRProofV2 struct {
	fact model.SendTypedOwnedV2
	role plir.ReleaseUseRole
	code []ir.IRInstr
}

func checkedSendTypedLoweringV2(fn semantics.CheckedFunc) model.SendTypedOwnedCallsV2 {
	if !fn.ExplicitMemoryRuntimeV2 {
		return nil
	}
	return fn.SendTypedOwnedV2
}

func wholeSendTypedConsumeV2(op plir.Operation, binding canonicalReleaseBinding) bool {
	w := op.SendTypedOwnedV2
	return w != nil && w.ExplicitV2 && op.Kind == plir.OpCall &&
		op.CallTarget == "core.send_typed" && w.Fact.Kind == "send_typed owned payload" &&
		w.Fact.TypeName == binding.binding.TypeName &&
		w.Fact.DescriptorID == binding.binding.DescriptorID &&
		w.Fact.PayloadOwner == binding.localName && binding.composite
}

func (f *canonicalReleaseFunction) matchesSendTypedIRProofV2(fn ir.IRFunc, index int,
	ref ir.IRReleasePlanRefV1, role plir.ReleaseUseRole,
) bool {
	proof, found := f.sendTypedIRProofsV2[ref.PlanID]
	plan, planned := f.expected[ref.PlanID]
	op := f.operations[ref.ActionID]
	if !found || !planned || proof.role != role || plan.Role != role ||
		ref != releasePlanIRRef(plan) || op.SendTypedOwnedV2 == nil ||
		!op.SendTypedOwnedV2.ExplicitV2 || !reflect.DeepEqual(op.SendTypedOwnedV2.Fact, proof.fact) ||
		len(proof.code) == 0 || index+1 < len(proof.code) {
		return false
	}
	return reflect.DeepEqual(fn.Instrs[index+1-len(proof.code):index+1], proof.code)
}

func (l *lowerer) rememberSendTypedIRProofV2(start int, ref ir.IRReleasePlanRefV1,
	role plir.ReleaseUseRole, fact model.SendTypedOwnedV2,
) {
	if l.canonicalRelease.sendTypedIRProofsV2 == nil {
		l.canonicalRelease.sendTypedIRProofsV2 = map[string]sendTypedIRProofV2{}
	}
	l.canonicalRelease.sendTypedIRProofsV2[ref.PlanID] = sendTypedIRProofV2{
		fact: fact, role: role, code: append([]ir.IRInstr(nil), l.instrs[start:]...),
	}
}

func (l *lowerer) sendTypedRootConfigurationV2(pos frontend.Position) {
	if l.memoryDomainLocal < 0 || l.allocatorAuthorityLocal < 0 {
		base := l.allocScratchSlots(2)
		l.memoryDomainLocal, l.allocatorAuthorityLocal = base, base+1
		l.emit(ir.IRInstr{Kind: ir.IRCall, Name: runtimeabi.MemoryRuntimeV2ProcessBindingSymbol,
			RetSlots: 2, Pos: pos})
		l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: base + 1, Pos: pos})
		l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: base, Pos: pos})
	}
	l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: l.memoryDomainLocal, Pos: pos})
	l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: l.allocatorAuthorityLocal, Pos: pos})
	for _, name := range []string{runtimeabi.MemoryRuntimeV2ProcessBindingSymbol,
		runtimeabi.MemoryRuntimeDropBeginV2Symbol, runtimeabi.MemoryRuntimeDropFinishV2Symbol} {
		l.emit(ir.IRInstr{Kind: ir.IRSymAddr, Name: name, Pos: pos})
	}
	l.emit(ir.IRInstr{Kind: ir.IRCall, Name: "__tetra_actor_owned_configure_v2",
		ArgSlots: 5, RetSlots: 1, Pos: pos})
	l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: l.ensureDiscardLocal(), Pos: pos})
}

func (l *lowerer) sendTypedFingerprintV2(fact model.SendTypedOwnedV2, pos frontend.Position) {
	digest := sha256.Sum256([]byte(fact.TypeName + "\x00" + fact.DescriptorID))
	l.emit(ir.IRInstr{Kind: ir.IRStrLit, Str: []byte(fmt.Sprintf("%x", digest)), Pos: pos})
	l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: l.ensureDiscardLocal(), Pos: pos}) // length
}

func (l *lowerer) lowerSendTypedOwnedV2(call *frontend.CallExpr) (int, bool, error) {
	fact, owned := l.sendTypedOwnedV2[call]
	if !owned {
		return 0, false, nil
	}
	if l.canonicalRelease == nil || l.target != "linux-x64" || fact.DescriptorID == "" {
		return 0, true, fmt.Errorf(
			"lower: typed mailbox owner requires explicit linux-x64 V2 release plans",
		)
	}
	info := l.types[fact.TypeName]
	if info == nil || info.Kind != semantics.TypeEnum || info.SlotCount < 2 || info.SlotCount > 9 {
		return 0, true, fmt.Errorf("lower: typed mailbox owner has an unsupported physical layout")
	}
	if call.Name == "core.recv_typed" {
		slots, err := l.lowerRecvTypedOwnedV2(call, fact, info)
		return slots, true, err
	}
	if call.Name != "core.send_typed" || len(call.Args) != 2 {
		return 0, true, fmt.Errorf("lower: invalid typed mailbox owner call")
	}
	actor := l.allocScratchSlots(2)
	slots, err := l.lowerExpr(call.Args[0])
	if err != nil || slots != 2 {
		return 0, true, fmt.Errorf("lower: typed mailbox target is not a two-slot actor: %v", err)
	}
	l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: actor + 1, Pos: call.At})
	l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: actor, Pos: call.At})
	if fact.Temporary {
		if err := l.lowerStmt(&frontend.LetStmt{At: call.Args[1].Pos(),
			Name: fact.PayloadOwner, Value: call.Args[1]}); err != nil {
			return 0, true, err
		}
	}
	owner, found := l.locals[fact.PayloadOwner]
	if !found || owner.TypeName != fact.TypeName || owner.SlotCount != info.SlotCount {
		return 0, true, fmt.Errorf("lower: typed mailbox payload lacks exact staged storage")
	}
	start := len(l.instrs)
	l.sendTypedRootConfigurationV2(call.At)
	for slot := 0; slot < 2; slot++ {
		l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: actor + slot, Pos: call.At})
	}
	l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: owner.Base, Pos: call.At})
	l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: typedActorMessageTagBase(fact.TypeName), Pos: call.At})
	l.emit(ir.IRInstr{Kind: ir.IRAddI32, Pos: call.At})
	l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: int32(info.SlotCount - 1), Pos: call.At})
	l.sendTypedFingerprintV2(fact, call.At)
	l.emit(ir.IRInstr{Kind: ir.IRCall, Name: "__tetra_actor_owned_send_begin_v2",
		ArgSlots: 5, RetSlots: 1, Pos: call.At})
	discard := l.ensureDiscardLocal()
	l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: discard, Pos: call.At})
	for slot := 0; slot < info.SlotCount-1; slot++ {
		l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: int32(slot), Pos: call.At})
		l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: owner.Base + 1 + slot, Pos: call.At})
		l.emit(ir.IRInstr{Kind: ir.IRCall, Name: "__tetra_actor_owned_send_slot_v2",
			ArgSlots: 2, RetSlots: 1, Pos: call.At})
		l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: discard, Pos: call.At})
	}
	f := l.canonicalRelease
	source := releaseSource(call.At)
	plans := f.consumeBySource[source]
	delete(f.consumeBySource, source)
	if len(plans) == 0 {
		return 0, true, fmt.Errorf("lower: typed mailbox send has no verified terminal owner claim")
	}
	var whole ir.IRReleasePlanRefV1
	for _, plan := range plans {
		binding := f.bindings[plan.BindingID]
		if binding.composite {
			if len(plans) != 1 || f.consumeLeafByPlan[plan.ID] != sendTypedWholeConsumeV2 {
				return 0, true, fmt.Errorf("lower: typed mailbox whole consume lacks exact root proof")
			}
			whole = releasePlanIRRef(plan)
			for _, leaf := range binding.leaves {
				if leaf.storage != canonicalReleaseStorageAllocation || leaf.tokenLocal < 0 {
					return 0, true, fmt.Errorf("lower: typed mailbox root has an unsupported owner leaf")
				}
				if err := l.sendTypedLeafV2(call.At, owner, leaf, ir.IRReleasePlanRefV1{}, start); err != nil {
					return 0, true, err
				}
			}
			continue
		}
		leaf, err := l.sendTypedScalarClaimV2(owner, binding)
		if err != nil {
			return 0, true, err
		}
		if err := l.sendTypedLeafV2(call.At, owner, leaf, releasePlanIRRef(plan), start); err != nil {
			return 0, true, err
		}
	}
	l.emit(ir.IRInstr{Kind: ir.IRCall, Name: "__tetra_actor_owned_send_commit_v2",
		RetSlots: 1, ReleaseConsumePlan: whole, Pos: call.At})
	if whole.PlanID != "" {
		l.rememberSendTypedIRProofV2(start, whole, plir.ReleaseUseConsume, fact)
	}
	return 1, true, nil
}

func (l *lowerer) sendTypedScalarClaimV2(owner semantics.LocalInfo,
	binding canonicalReleaseBinding,
) (canonicalReleaseLeaf, error) {
	leaves, supported := semantics.OwnedReleaseGuardedLeavesV2(owner.TypeName, l.types)
	if !supported || binding.storage != canonicalReleaseStorageAllocation {
		return canonicalReleaseLeaf{}, fmt.Errorf(
			"lower: typed mailbox scalar claim has no allocation descriptor",
		)
	}
	for _, leaf := range leaves {
		path := ""
		for name, local := range l.locals {
			if local.Base == owner.Base && local.TypeName == owner.TypeName {
				path = name + "." + leaf.Path
				break
			}
		}
		if path != binding.localName && l.canonicalRelease.aliases[path] != binding.localName {
			continue
		}
		if len(leaf.Guards) != 1 || leaf.Guards[0].Path != "" {
			break
		}
		token, tokenKnown := l.canonicalRelease.tokenLocals[binding.tokenValueID]
		if !tokenKnown || token < 0 {
			return canonicalReleaseLeaf{}, fmt.Errorf(
				"lower: typed mailbox scalar claim lacks an exact token local",
			)
		}
		return canonicalReleaseLeaf{path: leaf.Path, descriptorID: binding.binding.DescriptorID,
			local: owner.Base + leaf.Offset, slots: 2, tokenLocal: token,
			storage: canonicalReleaseStorageAllocation,
			guards: []canonicalReleaseLeafGuard{{kind: leaf.Guards[0].Kind,
				valueLocal: owner.Base, expectedOrdinal: leaf.Guards[0].ExpectedOrdinal}}}, nil
	}
	return canonicalReleaseLeaf{}, fmt.Errorf(
		"lower: typed mailbox scalar token has no exact payload leaf",
	)
}

func (l *lowerer) sendTypedLeafV2(pos frontend.Position, owner semantics.LocalInfo,
	leaf canonicalReleaseLeaf, ref ir.IRReleasePlanRefV1, proofStart int,
) error {
	if leaf.local <= owner.Base || leaf.local+1 >= owner.Base+owner.SlotCount || leaf.tokenLocal < 0 {
		return fmt.Errorf("lower: typed mailbox owner leaf exceeds its exact payload layout")
	}
	skip := l.newLabel()
	if err := l.emitCanonicalReleaseLeafGuards(leaf, skip, pos); err != nil {
		return err
	}
	l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: int32(leaf.local - owner.Base - 1), Pos: pos})
	l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: leaf.local, Pos: pos})
	l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: leaf.tokenLocal, Pos: pos})
	l.emit(ir.IRInstr{Kind: ir.IRCall, Name: "__tetra_actor_owned_send_leaf_v2",
		ArgSlots: 3, RetSlots: 1, ReleaseConsumePlan: ref,
		HasConsumeOwnerToken: ref.PlanID != "", ConsumeOwnerTokenLocal: leaf.tokenLocal, Pos: pos})
	if ref.PlanID != "" {
		op := l.canonicalRelease.operations[ref.ActionID]
		if op.SendTypedOwnedV2 == nil || !op.SendTypedOwnedV2.ExplicitV2 {
			return fmt.Errorf("lower: typed mailbox leaf lost its checked transport proof")
		}
		l.rememberSendTypedIRProofV2(proofStart, ref, plir.ReleaseUseConsume, op.SendTypedOwnedV2.Fact)
	}
	l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: l.ensureDiscardLocal(), Pos: pos})
	l.emit(ir.IRInstr{Kind: ir.IRLabel, Label: skip, Pos: pos})
	return nil
}

func (l *lowerer) lowerRecvTypedOwnedV2(call *frontend.CallExpr, fact model.SendTypedOwnedV2,
	info *semantics.TypeInfo,
) (int, error) {
	f := l.canonicalRelease
	ref, err := f.takeProduce(call.At)
	if err != nil {
		return 0, err
	}
	binding, _, found := f.bindingForRef(ref)
	if !found || !binding.composite || binding.binding.DescriptorID != fact.DescriptorID {
		return 0, fmt.Errorf("lower: owned typed receive has no exact composite birth")
	}
	start := len(l.instrs)
	l.sendTypedRootConfigurationV2(call.At)
	l.sendTypedFingerprintV2(fact, call.At)
	l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: typedActorMessageTagBase(fact.TypeName), Pos: call.At})
	l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: int32(len(info.EnumCases)), Pos: call.At})
	l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: int32(info.SlotCount - 1), Pos: call.At})
	l.emit(ir.IRInstr{Kind: ir.IRCall, Name: "__tetra_actor_owned_recv_begin_v2",
		ArgSlots: 4, RetSlots: 1, Pos: call.At})
	l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: typedActorMessageTagBase(fact.TypeName), Pos: call.At})
	l.emit(ir.IRInstr{Kind: ir.IRSubI32, Pos: call.At})
	l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: binding.local, Pos: call.At})
	for slot := 0; slot < info.SlotCount-1; slot++ {
		l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: int32(slot), Pos: call.At})
		l.emit(ir.IRInstr{Kind: ir.IRCall, Name: "__tetra_actor_recv_slot",
			ArgSlots: 1, RetSlots: 1, Pos: call.At})
		l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: binding.local + 1 + slot, Pos: call.At})
	}
	for _, leaf := range binding.leaves {
		if leaf.storage != canonicalReleaseStorageAllocation || leaf.tokenLocal < 0 ||
			!strings.Contains(leaf.path, ".") {
			return 0, fmt.Errorf("lower: owned typed receive has an unsupported token leaf")
		}
		l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: 0, Pos: call.At})
		l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: leaf.tokenLocal, Pos: call.At})
		skip := l.newLabel()
		if err := l.emitCanonicalReleaseLeafGuards(leaf, skip, call.At); err != nil {
			return 0, err
		}
		l.emit(ir.IRInstr{Kind: ir.IRConstI32, Imm: int32(leaf.local - binding.local - 1), Pos: call.At})
		l.emit(ir.IRInstr{Kind: ir.IRCall, Name: "__tetra_actor_owned_recv_token_v2",
			ArgSlots: 1, RetSlots: 1, Pos: call.At})
		l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: leaf.tokenLocal, Pos: call.At})
		l.emit(ir.IRInstr{Kind: ir.IRLabel, Label: skip, Pos: call.At})
	}
	l.emit(ir.IRInstr{Kind: ir.IRCall, Name: "__tetra_actor_owned_recv_claim_v2",
		RetSlots: 1, ReleaseProducePlan: ref, Pos: call.At})
	l.rememberSendTypedIRProofV2(start, ref, plir.ReleaseUseProduce, fact)
	l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: l.ensureDiscardLocal(), Pos: call.At})
	for slot := 0; slot < info.SlotCount; slot++ {
		l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: binding.local + slot, Pos: call.At})
	}
	return info.SlotCount, nil
}
