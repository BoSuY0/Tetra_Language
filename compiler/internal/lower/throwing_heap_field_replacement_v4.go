package lower

import (
	"fmt"
	"strings"

	"tetra_language/compiler/internal/callabi"
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/plir"
	"tetra_language/compiler/internal/semantics"
)

func (f *canonicalReleaseFunction) throwingHeapFieldAssignmentSourceV4(
	owner string, pos frontend.Position,
) (*frontend.AssignStmt, semantics.FuncSig, bool) {
	var absent semantics.FuncSig
	if f == nil || f.sourceCheckedProgramV1 == nil {
		return nil, absent, false
	}
	var checked semantics.CheckedFunc
	for _, source := range f.sourceCheckedProgramV1.Funcs {
		if source.Name == f.name {
			checked = source
		}
	}
	if !checked.ExplicitMemoryRuntimeV2 || checked.Decl == nil || checked.Async {
		return nil, absent, false
	}
	for _, stmt := range checked.Decl.Body {
		assign, direct := stmt.(*frontend.AssignStmt)
		if !direct || releaseSource(assign.At) != releaseSource(pos) ||
			assign.Op != 0 || assign.CompoundValue != nil {
			continue
		}
		field, direct := assign.Target.(*frontend.FieldAccessExpr)
		if !direct {
			return nil, absent, false
		}
		root, direct := field.Base.(*frontend.IdentExpr)
		if !direct || owner != root.Name+"."+field.Field {
			return nil, absent, false
		}
		for _, param := range checked.Decl.Params {
			if param.Name == root.Name {
				return nil, absent, false
			}
		}
		local, found := checked.Locals[root.Name]
		info := f.types[local.TypeName]
		if !found || !local.Mutable || info == nil || info.Kind != semantics.TypeStruct {
			return nil, absent, false
		}
		declared, found := info.FieldMap[field.Field]
		tried, direct := assign.Value.(*frontend.TryExpr)
		if !found || !direct || tried == nil {
			return nil, absent, false
		}
		call, direct := tried.X.(*frontend.CallExpr)
		if !direct || !semantics.OwnedSliceBranchArmArgsPlainV2(call) {
			return nil, absent, false
		}
		sig, found := f.sourceCheckedProgramV1.FuncSigs[call.Name]
		if !found || sig.ReturnType != declared.TypeName || sig.ThrowsType != checked.ThrowsType ||
			!semantics.ThrowingHeapSliceProducerV4(sig, f.types) {
			return nil, absent, false
		}
		return assign, sig, true
	}
	return nil, absent, false
}

// Field overwrite uses the existing one-leaf transaction instructions only
// after proving its checked direct try and all three exact generation claims.
// The old token stays in the target until the successor's call has succeeded.
func (f *canonicalReleaseFunction) takeThrowingHeapFieldAssignmentV4(
	owner string, pos frontend.Position,
) (canonicalAssignmentRelease, error) {
	_, _, proved := f.throwingHeapFieldAssignmentSourceV4(owner, pos)
	if !proved {
		return canonicalAssignmentRelease{}, nil
	}
	source := releaseSource(pos)
	drops, transfers, produces := f.dropBySource[source], f.transferBySource[source],
		f.produceBySource[source]
	if len(drops) != 1 || len(transfers) != 1 || len(produces) != 1 {
		return canonicalAssignmentRelease{}, canonicalReleaseUnsupported(f.name,
			"throwing heap field replacement lacks one exact generation transaction")
	}
	old, scratch, next := f.bindings[drops[0].BindingID], f.bindings[transfers[0].BindingID],
		f.bindings[produces[0].BindingID]
	oldToken, oldOK := f.tokenLocals[old.tokenValueID]
	scratchToken, scratchOK := f.tokenLocals[scratch.tokenValueID]
	nextToken, nextOK := f.tokenLocals[next.tokenValueID]
	_, stagedName, _ := strings.Cut(scratch.binding.ValueID, ":")
	if old.storage != canonicalReleaseStorageAllocation ||
		scratch.storage != canonicalReleaseStorageAllocation ||
		next.storage != canonicalReleaseStorageAllocation || old.localName != owner ||
		scratch.localName != owner || next.localName != owner || old.local != next.local ||
		old.slots != 2 || scratch.slots != 2 || next.slots != 2 ||
		old.binding.DescriptorID != scratch.binding.DescriptorID ||
		old.binding.DescriptorID != next.binding.DescriptorID ||
		!canonicalCallResultRootMatchesV1(stagedName, owner) || stagedName == owner ||
		!oldOK || !scratchOK || !nextOK || scratchToken == oldToken || nextToken != oldToken {
		return canonicalAssignmentRelease{}, canonicalReleaseUnsupported(f.name,
			"throwing heap field replacement generation storage mismatch")
	}
	f.dropBySource[source], f.transferBySource[source], f.produceBySource[source] = nil, nil, nil
	return canonicalAssignmentRelease{
		dropRef: releasePlanIRRef(drops[0]), transferRef: releasePlanIRRef(transfers[0]),
		produceRef: releasePlanIRRef(produces[0]), dropTokenLocal: oldToken,
		transferTokenLocal: scratchToken, produceTokenLocal: nextToken, bindingLocal: next.local,
	}, nil
}

// No branch can enter the transaction between old release and publication:
// that exact instruction range has no label. Status-sensitive slot tracking
// separately proves success publication and failure propagation with no write.
func (f *canonicalReleaseFunction) verifyThrowingHeapFieldCommitsV4(fn ir.IRFunc) error {
	for index, instr := range fn.Instrs {
		if instr.Kind != ir.IRStoreLocal || instr.ReleaseProducePlan.PlanID == "" {
			continue
		}
		plan, found := f.expected[instr.ReleaseProducePlan.PlanID]
		binding := f.bindings[plan.BindingID]
		assign, sig, proved := f.throwingHeapFieldAssignmentSourceV4(binding.localName, instr.Pos)
		if !found || !proved {
			continue
		}
		fail := func() error {
			return fmt.Errorf("lower: %s throwing heap field commit lacks exact scratch ordering", f.name)
		}
		if index < 6 || index+2 >= len(fn.Instrs) ||
			instr.ReleaseProducePlan != releasePlanIRRef(plan) {
			return fail()
		}
		load := fn.Instrs[index-1]
		transfer, transferFound := f.expected[load.ReleaseTransferPlan.PlanID]
		oldRelease, oldDrop := fn.Instrs[index-2], fn.Instrs[index-3]
		old, oldFound := f.expected[oldDrop.ReleasePlan.PlanID]
		if !transferFound || transfer.Role != plir.ReleaseUseTransfer || !oldFound ||
			old.Role != plir.ReleaseUseDrop || oldDrop.Kind != ir.IRDropOwned ||
			oldRelease.Kind != ir.IRReleaseAllocation ||
			oldDrop.ReleasePlan != releasePlanIRRef(old) || oldRelease.ReleasePlan != oldDrop.ReleasePlan ||
			load.Kind != ir.IRLoadLocal || load.ReleaseTransferPlan != releasePlanIRRef(transfer) ||
			load.Local == instr.Local ||
			fn.Instrs[index-6].Kind != ir.IRLoadLocal || fn.Instrs[index-6].Local != binding.local ||
			fn.Instrs[index-5].Kind != ir.IRLoadLocal || fn.Instrs[index-5].Local != binding.local+1 ||
			fn.Instrs[index-4].Kind != ir.IRStoreLocal ||
			fn.Instrs[index+1].Kind != ir.IRStoreLocal || fn.Instrs[index+1].Local != binding.local+1 ||
			fn.Instrs[index+2].Kind != ir.IRStoreLocal || fn.Instrs[index+2].Local != binding.local {
			return fail()
		}
		call := assign.Value.(*frontend.TryExpr).X.(*frontend.CallExpr)
		callIndex := -1
		for candidate, item := range fn.Instrs[:index-6] {
			if item.Kind == ir.IRCall && releaseSource(item.Pos) == releaseSource(call.At) {
				if callIndex >= 0 {
					return fail()
				}
				callIndex = candidate
			}
		}
		if callIndex < 0 {
			return fail()
		}
		abi, err := deriveLinuxX64OwnerTokenLoweringABI(fn.Instrs[callIndex].Name, sig, f.types,
			f.sourceCheckedProgramV1.ReleaseDescriptors, "linux-x64", true)
		if err != nil || abi == nil || !abi.contract.Throws || abi.contract.ResultValueSlots != 2 ||
			abi.contract.ErrorValueSlots != 1 || abi.contract.InoutValueSlots != 0 ||
			abi.contract.ResultSlotCount != 5 || abi.contract.StatusSlot != 4 ||
			len(abi.contract.ResultSlots) != 5 ||
			fn.Instrs[callIndex].RetSlots != 5 ||
			fn.Instrs[callIndex].ArgSlots != physicalParamSlots(sig.ParamSlots, abi) ||
			fn.Instrs[callIndex].CallABIDigest != abi.contract.Digest ||
			fn.Instrs[callIndex].LogicalCallABIDigest != abi.contract.LogicalDigest {
			return fail()
		}
		tokenSlot := abi.contract.ResultSlots[2]
		if tokenSlot.Slot != 2 || tokenSlot.Kind != callabi.LinuxX64SlotResultTokenV2 ||
			tokenSlot.Token == nil || tokenSlot.Token.Site != callabi.OwnerTokenLaneSiteResultV1 ||
			tokenSlot.Token.Kind != callabi.OwnerTokenLaneAuthorityV1 || tokenSlot.Token.LeafPath != "" {
			return fail()
		}
		for slot := 0; slot < 2; slot++ {
			if !canonicalThrowingIslandResultStoredV2(fn, callIndex,
				canonicalReleaseBinding{local: binding.local + slot, slots: 1},
				ir.IRIslandResultPlanV2{Slot: slot, StatusSlot: abi.contract.StatusSlot}) {
				return fail()
			}
		}
		if !canonicalThrowingIslandResultStoredV2(fn, callIndex,
			canonicalReleaseBinding{local: instr.Local, slots: 1},
			ir.IRIslandResultPlanV2{Slot: 2, StatusSlot: abi.contract.StatusSlot}) {
			return fail()
		}
	}
	return nil
}
