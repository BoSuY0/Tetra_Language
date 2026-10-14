package plir

import (
	"fmt"
	"reflect"
	"strings"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/semantics"
)

// Direct frame constructors keep one canonical String binding per live leaf.
// A guarded call result instead has a composite claim and cannot use this move.
func (b *builder) attachOwnedStringGuardedFrameMoveV10(
	index int, source, target string,
) bool {
	name := b.typeNameForValuePath(source)
	info := b.types[name]
	if !b.fn.ExplicitMemoryRuntimeV2 || b.frameIsReleaseQuarantinedV1() || info == nil ||
		info.Kind != semantics.TypeStruct || name != b.typeNameForValuePath(target) ||
		!semantics.OwnedStringGuardedSuccessorTypeV10(name, b.types) ||
		index < 0 || index >= len(b.ops) {
		return false
	}
	if _, plain := semantics.OwnedReleaseLeavesV2(name, b.types); plain {
		return false
	}
	if _, composite := b.releaseBindingForValue(source); composite {
		b.setReleaseError("plir: guarded String move needs separate frame leaf bindings")
		return true
	}
	leaves, _ := semantics.OwnedReleaseGuardedLeavesV2(name, b.types)
	descriptor, _ := semantics.OwnedAllocationDescriptorIDV1("str")
	for _, leaf := range leaves {
		path := source + "." + leaf.Path
		binding, live := b.releaseBindingForValue(path)
		if !live {
			continue // The checked source holds an empty case or image view here.
		}
		if !ownedStringExactTokenV8(binding, descriptor) ||
			!releaseOperationValueMatches(binding.ValueID, path) {
			b.setReleaseError("plir: guarded String move has no exact leaf token at %s", path)
			return true
		}
	}
	sourceAt := b.ops[index].Source
	for _, leaf := range leaves {
		path := source + "." + leaf.Path
		if _, live := b.releaseBindingForValue(path); !live {
			continue
		}
		move := b.recordLocalAssignmentPath(target+"."+leaf.Path, path, frontend.Position{})
		b.ops[move].Source = sourceAt
		b.attachLocalMoveReleaseLifecycle(move, path, target+"."+leaf.Path)
	}
	return true
}

// Evaluate the new bare String before retiring the old optional payload.
// The normal optional injection then installs its value, token and present tag.
func (b *builder) walkOwnedStringOptionalFieldOverwriteV10(stmt *frontend.AssignStmt) bool {
	target := exprPath(stmt.Target)
	root, _, field := strings.Cut(target, ".")
	if !b.fn.ExplicitMemoryRuntimeV2 || !field || b.typeNameForValuePath(target) != "str?" ||
		b.frameIsReleaseQuarantinedV1() || exprPath(stmt.Value) == target {
		return false
	}
	_, empty := stmt.Value.(*frontend.NoneLitExpr)
	if exprPath(stmt.Value) == "" && !empty {
		return false // A checked named RHS uses the ordinary cleanup planner.
	}
	for _, param := range b.fn.Decl.Params {
		if param.Name == root {
			return false
		}
	}
	if _, composite := b.releaseBindingForValue(root); composite {
		return false // A composite root keeps its separate writeback boundary.
	}
	old, live := b.releaseBindingForValue(target + ".value")
	descriptor, _ := semantics.OwnedAllocationDescriptorIDV1("str")
	if live && (!ownedStringExactTokenV8(old, descriptor) ||
		!releaseOperationValueMatches(old.ValueID, target+".value")) {
		b.setReleaseError("plir: optional String field has no exact old leaf token")
		return true
	}
	temporary := fmt.Sprintf("%s.value$overwrite%d", target, b.opSeq)
	b.walkExpr(stmt.Value, temporary)
	if b.releaseErr != nil {
		return true
	}
	source := exprPath(stmt.Value)
	if _, born := b.releaseBindingForValue(temporary); born {
		source = temporary
	}
	if !empty {
		next, found := b.releaseBindingForValue(source)
		if !found || !ownedStringExactTokenV8(next, descriptor) {
			return false
		}
	}
	if live {
		use, exact := b.terminalReleaseUseForValue(target+".value", ReleaseUseDrop, descriptor)
		if !exact {
			b.setReleaseError("plir: optional String field lost its predecessor token")
			return true
		}
		b.addOperation(Operation{
			Kind: OpRelease, Source: sourceString(stmt.At), Inputs: []string{old.ValueID},
			ReleaseUses: []ReleaseUseV1{use},
			Note:        "owned String optional field retires predecessor after RHS v10",
		})
	}
	if empty {
		index := b.recordLocalAssignmentPath(target, "none", stmt.At)
		b.ops[index].Note = ownedStringEmptySuccessorV8
		return true
	}
	index := b.recordLocalAssignmentPath(target, source, stmt.At)
	b.attachLocalMoveReleaseLifecycle(index, source, target)
	b.refreshOwnedStringStorageViewsV7(target)
	return true
}

func ownedStringOptionalFieldEmptyProofV10(fn Function, op, previous Operation) (string, bool) {
	if !fn.ExplicitMemoryRuntimeV2 || op.Kind != OpAssign ||
		op.Note != ownedStringEmptySuccessorV8 || len(op.Inputs) != 1 ||
		op.Inputs[0] != "none" || len(op.Outputs) != 1 || len(op.ReleaseUses) != 0 ||
		previous.Kind != OpRelease || previous.Block != op.Block ||
		previous.Source != op.Source || len(previous.ReleaseUses) != 1 {
		return "", false
	}
	root := releaseDataflowValuePathV1(op.Outputs[0])
	if !strings.Contains(root, ".") {
		return "", false
	}
	use := previous.ReleaseUses[0]
	descriptor, _ := semantics.OwnedAllocationDescriptorIDV1("str")
	if use.Role != ReleaseUseDrop || use.DescriptorID != descriptor || len(use.GuardIDs) != 0 {
		return "", false
	}
	for _, binding := range fn.ReleaseBindings {
		if binding.ID != use.BindingID || !ownedStringExactTokenV8(binding, descriptor) ||
			releaseDataflowValuePathV1(binding.ValueID) != root+".value" ||
			!releaseDataflowInputReadsV1(binding.ValueID, previous.Inputs) {
			continue
		}
		for _, value := range fn.Values {
			if releaseDataflowValuePathV1(value.ID) == root && value.Type == "str?" {
				return root + ".value", true
			}
		}
	}
	return "", false
}

func (b *builder) walkOwnedStringGuardedDropV10(stmt *frontend.DropStmt) bool {
	root := exprPath(stmt.Value)
	name := b.typeNameForValuePath(root)
	info := b.types[name]
	if !b.fn.ExplicitMemoryRuntimeV2 || info == nil || info.Kind != semantics.TypeStruct ||
		!semantics.OwnedStringGuardedSuccessorTypeV10(name, b.types) {
		return false
	}
	if _, plain := semantics.OwnedReleaseLeavesV2(name, b.types); plain {
		return false
	}
	if _, composite := b.releaseBindingForValue(root); composite {
		b.setReleaseError("plir: guarded String drop needs separate frame leaf bindings")
		return true
	}
	leaves, _ := semantics.OwnedReleaseGuardedLeavesV2(name, b.types)
	descriptor, _ := semantics.OwnedAllocationDescriptorIDV1("str")
	for _, leaf := range leaves {
		path := root + "." + leaf.Path
		binding, live := b.releaseBindingForValue(path)
		if !live {
			continue
		}
		if !ownedStringExactTokenV8(binding, descriptor) ||
			!releaseOperationValueMatches(binding.ValueID, path) {
			b.setReleaseError("plir: guarded String drop has no exact frame leaf token")
			return true
		}
		use, exact := b.terminalReleaseUseForValue(path, ReleaseUseDrop, descriptor)
		if !exact {
			b.setReleaseError("plir: guarded String drop lost a frame leaf token")
			return true
		}
		b.addOperation(Operation{Kind: OpRelease, Source: sourceString(stmt.At),
			Inputs: []string{binding.ValueID}, ReleaseUses: []ReleaseUseV1{use},
			Note: "owned String guarded frame drop v10"})
	}
	return true
}

// Optional injection has one header output and one String payload output.
// This is the exact predecessor/successor token proof used for storage aliases.
func ownedStringOptionalInjectionSuccessorV10(fn Function, op Operation) (string, string, bool) {
	if !fn.ExplicitMemoryRuntimeV2 || op.Kind != OpAssign || len(op.Inputs) != 1 ||
		len(op.Outputs) != 2 || len(op.ReleaseUses) != 2 {
		return "", "", false
	}
	transfer, produce := op.ReleaseUses[0], op.ReleaseUses[1]
	descriptor, _ := semantics.OwnedAllocationDescriptorIDV1("str")
	if transfer.Role != ReleaseUseTransfer || produce.Role != ReleaseUseProduce ||
		transfer.BindingID == produce.BindingID || transfer.DescriptorID != descriptor ||
		produce.DescriptorID != descriptor || len(transfer.GuardIDs) != 0 || len(produce.GuardIDs) != 0 {
		return "", "", false
	}
	var source, target ReleaseBindingV1
	for _, binding := range fn.ReleaseBindings {
		if binding.ID == transfer.BindingID {
			source = binding
		}
		if binding.ID == produce.BindingID {
			target = binding
		}
	}
	root := releaseDataflowValuePathV1(op.Outputs[0])
	path := releaseDataflowValuePathV1(op.Outputs[1])
	if path != root+".value" || !ownedStringExactTokenV8(source, descriptor) ||
		!ownedStringExactTokenV8(target, descriptor) || source.FunctionID != fn.Name ||
		target.FunctionID != fn.Name || target.BirthID != op.ID+":output:1" ||
		!releaseOperationValueMatches(source.ValueID, op.Inputs[0]) ||
		!releaseOperationValueMatches(target.ValueID, op.Outputs[1]) ||
		source.Tokens[0].TokenValueID == target.Tokens[0].TokenValueID ||
		!reflect.DeepEqual(source.Tokens[0].Allocation, target.Tokens[0].Allocation) {
		return "", "", false
	}
	for _, value := range fn.Values {
		if releaseDataflowValuePathV1(value.ID) == root && value.Type == "str?" {
			return path, target.ID, true
		}
	}
	return "", "", false
}

func OwnedStringOptionalInjectionBirthV10(fn Function, op Operation, bindingID string) bool {
	_, successor, exact := ownedStringOptionalInjectionSuccessorV10(fn, op)
	return exact && successor == bindingID
}

// At a new lexical loop iteration, a checked String call can create a different
// live owner in the same field storage before its header is assembled. The
// previous overwrite scratch is separate storage. Reads of the new binding
// still take the ordinary lifetime proof; saved views keep their old binding.
func ownedStringStageStorageBornBeforeReadV10(
	fn Function, group map[string]bool, storage string, at Operation,
) bool {
	if !fn.ExplicitMemoryRuntimeV2 {
		return false
	}
	descriptor, _ := semantics.OwnedAllocationDescriptorIDV1("str")
	bindings := map[string]ReleaseBindingV1{}
	for _, binding := range fn.ReleaseBindings {
		bindings[binding.ID] = binding
	}
	ops := map[string]Operation{}
	for _, op := range fn.Ops {
		ops[op.ID] = op
	}
	for _, block := range fn.Blocks {
		if block.ID != at.Block {
			continue
		}
		born := false
		for _, id := range block.Ops {
			if id == at.ID {
				return born
			}
			candidate := ops[id]
			if candidate.Kind != OpCall && candidate.Kind != OpAllocIntent ||
				candidate.Block != at.Block {
				continue
			}
			for _, use := range candidate.ReleaseUses {
				binding := bindings[use.BindingID]
				if use.Role != ReleaseUseProduce || use.DescriptorID != descriptor ||
					len(use.GuardIDs) != 0 || group[binding.ID] || binding.FunctionID != fn.Name ||
					!ownedStringExactTokenV8(binding, descriptor) ||
					releaseDataflowValuePathV1(binding.ValueID) != storage {
					continue
				}
				for ordinal, output := range candidate.Outputs {
					born = born || binding.BirthID == fmt.Sprintf("%s:output:%d", id, ordinal) &&
						releaseOperationValueMatches(binding.ValueID, output)
				}
			}
		}
	}
	return false
}
