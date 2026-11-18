package plir

import (
	"fmt"
	"strings"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/semantics"
)

const (
	optionalRootEmptySlotV2 = "optional root guarded empty slot v2"
	optionalRootRebindV2    = "optional root guarded payload replacement v2"
)

// The root claim covers a slot, including its absent state. Its descriptor
// guards the payload release with the optional's physical presence flag.
// This is limited to one ordinary heap slice, with no recursive collection,
// String, Island, mutable drop flags, or new release ABI.
func (b *builder) optionalRootSlotDescriptorV2(name string) (string, bool) {
	if b == nil || !b.fn.ExplicitMemoryRuntimeV2 || !b.fn.CanonicalAggregateReleaseV1 ||
		b.frameIsReleaseQuarantinedV1() || name == "" || strings.Contains(name, ".") {
		return "", false
	}
	info := b.types[b.typeNameForValuePath(name)]
	if info == nil || info.Kind != semantics.TypeOptional {
		return "", false
	}
	if info.SlotCount != 3 || !plirOwnedAllocationSliceType(info.ElemType) {
		return b.optionalRootEnumSlotDescriptorV16(name, info)
	}
	shape := releaseDataflowSumShapeIDV2(releasecontract.ReleaseLayoutOptional, info.Name, 1)
	id := ""
	for _, descriptor := range b.releasePool.Descriptors {
		if descriptor.Layout.ShapeID != shape ||
			descriptor.Layout.Kind != releasecontract.ReleaseLayoutOptional {
			continue
		}
		if id != "" || len(descriptor.Children) != 1 ||
			descriptor.Children[0].Path != "value" ||
			len(releaseDescriptorGuardIDs(b.releasePool, descriptor.ID)) != 1 {
			return "", false
		}
		id = descriptor.ID
	}
	return id, id != ""
}

func (b *builder) walkOptionalEmptyRootLetV2(stmt *frontend.LetStmt) bool {
	if _, none := stmt.Value.(*frontend.NoneLitExpr); !none {
		return b.walkOptionalPayloadRootLetV4(stmt)
	}
	descriptor, supported := b.optionalRootSlotDescriptorV2(stmt.Name)
	if !supported || !b.optionalRootNeedsGuardedSlotV2(stmt) {
		return false
	}
	index := len(b.ops)
	b.addOperation(Operation{
		Kind: OpAssign, Source: sourceString(stmt.At), Inputs: []string{"none"},
		Outputs: []string{stmt.Name}, Note: optionalRootEmptySlotV2,
	})
	b.produceOptionalRootSlotV2(index, stmt.Name, descriptor)
	b.rememberLocalProofMetadata(stmt.Name, stmt.Value)
	b.defineGuardedViewLocalV3(stmt.Name, "let", sourceString(stmt.At), 0)
	return true
}

// An absence-only root still needs its zero-token claim for an owned transfer.
// A root replaced in a loop below its declaration needs the outer slot claim.
// Other replacements keep their existing sum release generations. This only
// selects the lane; it supplies no release proof.
func (b *builder) optionalRootNeedsGuardedSlotV2(root *frontend.LetStmt) bool {
	if b == nil || b.fn.Decl == nil || root == nil {
		return false
	}
	assigned := false
	declaredBranch, branchDepth := 0, 0
	var walk func([]frontend.Stmt, *frontend.LetStmt, int, int) bool
	walk = func(
		body []frontend.Stmt, declaration *frontend.LetStmt, declaredDepth, loopDepth int,
	) bool {
		for _, stmt := range body {
			switch s := stmt.(type) {
			case *frontend.LetStmt:
				if s.Name == root.Name {
					declaration, declaredDepth = s, loopDepth
					if s == root {
						declaredBranch = branchDepth
					}
				}
			case *frontend.AssignStmt:
				target, direct := s.Target.(*frontend.IdentExpr)
				if direct && target.Name == root.Name && declaration == root {
					assigned = true
					if b.optionalRootConsumeReturnReplacementV4(s, root.Name) {
						return true
					}
					if loopDepth > declaredDepth || b.optionalRootBranchSlotV16(root, s) &&
						branchDepth > declaredBranch {
						return true
					}
				}
			case *frontend.IfStmt:
				branchDepth++
				carried := walk(s.Then, declaration, declaredDepth, loopDepth) ||
					walk(s.Else, declaration, declaredDepth, loopDepth)
				branchDepth--
				if carried {
					return true
				}
			case *frontend.IfLetStmt:
				thenDeclaration := declaration
				if s.Name == root.Name {
					thenDeclaration = nil
				}
				branchDepth++
				carried := walk(s.Then, thenDeclaration, declaredDepth, loopDepth) ||
					walk(s.Else, declaration, declaredDepth, loopDepth)
				branchDepth--
				if carried {
					return true
				}
			case *frontend.MatchStmt:
				branchDepth++
				carried := false
				for _, arm := range s.Cases {
					carried = carried || walk(arm.Body, declaration, declaredDepth, loopDepth)
				}
				branchDepth--
				if carried {
					return true
				}
			case *frontend.WhileStmt:
				if walk(s.Body, declaration, declaredDepth, loopDepth+1) {
					return true
				}
			case *frontend.ForRangeStmt:
				loopDeclaration := declaration
				if s.Name == root.Name {
					loopDeclaration = nil
				}
				if walk(s.Body, loopDeclaration, declaredDepth, loopDepth+1) {
					return true
				}
			case *frontend.UnsafeStmt:
				if walk(s.Body, declaration, declaredDepth, loopDepth) {
					return true
				}
			case *frontend.IslandStmt:
				if walk(s.Body, declaration, declaredDepth, loopDepth) {
					return true
				}
			}
		}
		return false
	}
	loopCarried := walk(b.fn.Decl.Body, nil, 0, 0)
	_, absent := root.Value.(*frontend.NoneLitExpr)
	return loopCarried || !assigned && absent && !b.optionalRootEnumPayloadV16(root.Name)
}

func (b *builder) hasOptionalRootSlotV2(name string) bool {
	if _, supported := b.optionalRootSlotDescriptorV2(name); !supported {
		return false
	}
	births := b.releaseBirthByOwner[name]
	if len(births) == 0 {
		return false
	}
	first := b.releaseBindingByID[births[0]]
	for _, op := range b.ops {
		if first.BirthID == op.ID+":output:0" &&
			(op.Note == optionalRootEmptySlotV2 || op.Note == optionalRootInitialPayloadV4) {
			return true
		}
	}
	return false
}

func (b *builder) walkOptionalRootReplacementV2(stmt *frontend.AssignStmt) bool {
	target, direct := stmt.Target.(*frontend.IdentExpr)
	if !direct {
		return false
	}
	if !b.hasOptionalRootSlotV2(target.Name) {
		return b.walkOptionalSumRootNoneV17(stmt, target.Name)
	}
	name := target.Name
	if b.optionalRootConsumeReturnReplacementV4(stmt, name) {
		return b.walkOwnedReleaseOverwrite(stmt, name)
	}
	old, live := b.releaseBindingForValue(name)
	if !live && b.walkOptionalRootRebornV17(stmt, name) {
		return true
	}
	if !live || old.TypeName != b.typeNameForValuePath(name) {
		b.setReleaseError("plir: optional root replacement has no guarded incoming slot")
		return true
	}
	input := "none"
	var transfer ReleaseUseV1
	if _, none := stmt.Value.(*frontend.NoneLitExpr); !none {
		call, directCall := stmt.Value.(*frontend.CallExpr)
		if !directCall {
			b.setReleaseError("plir: optional root replacement needs none or a direct owned payload birth")
			return true
		}
		sig, resolved := b.funcSigForReleaseCall(call, call.Name)
		if !resolved || sig.ReturnType != b.types[old.TypeName].ElemType ||
			sig.ReturnOwnership == "borrow" || sig.ThrowsType != "" {
			b.setReleaseError("plir: optional root replacement needs none or a direct owned payload birth")
			return true
		}
		temporary := fmt.Sprintf("%s$overwrite%d", name, b.opSeq)
		b.walkExpr(stmt.Value, temporary)
		input = temporary + ".value"
		payload, born := b.releaseBindingForValue(input)
		if !born || payload.TypeName != sig.ReturnType ||
			!releaseOperationValueMatches(payload.ValueID, input) {
			b.setReleaseError("plir: optional root replacement lacks distinct staged payload authority")
			return true
		}
		var found bool
		transfer, found = b.terminalReleaseUseForValue(input, ReleaseUseTransfer, payload.DescriptorID)
		if !found {
			return true
		}
	}
	// Evaluate the RHS first. The old presence flag still names the old value
	// until the guarded release finishes and the new value is stored.
	drop, found := b.terminalReleaseUseForValue(name, ReleaseUseDrop, old.DescriptorID)
	if !found {
		return true
	}
	b.addOperation(Operation{
		Kind: OpRelease, Source: sourceString(stmt.At), Inputs: []string{old.ValueID},
		Note:        "owned overwrite drops previous value after RHS evaluation",
		ReleaseUses: []ReleaseUseV1{drop},
	})
	index := b.recordLocalAssignmentPath(name, input, stmt.At)
	b.ops[index].Note = optionalRootRebindV2
	if transfer.BindingID != "" {
		b.ops[index].ReleaseUses = append(b.ops[index].ReleaseUses, transfer)
	}
	b.produceOptionalRootSlotV2(index, name, old.DescriptorID)
	return true
}

func (b *builder) produceOptionalRootSlotV2(index int, name, descriptor string) {
	op := b.ops[index]
	birth := op.ID + ":output:0"
	binding := releasecontract.ReleaseBindingV1{
		ID: "binding:" + b.fn.Name + ":" + birth, FunctionID: b.fn.Name,
		ValueID: valueID(ValueLocal, name), BirthID: birth,
		TypeName: b.typeNameForValuePath(name), DescriptorID: descriptor,
		Tokens: releaseInheritedTokenBindings(b.releasePool, descriptor, birth),
	}
	for _, use := range op.ReleaseUses {
		if use.Role == ReleaseUseTransfer &&
			!optionalRootCopyPayloadTokensV16(b.releaseBindingByID[use.BindingID], binding.Tokens) {
			b.setReleaseError("plir: optional root payload needs its exact allocation tokens")
			return
		}
	}
	final, err := releasecontract.FinalizeReleaseBindingV1(binding, b.releasePool)
	if err == nil {
		err = b.addCallResultReleaseValues(final, name, op)
	}
	if err == nil {
		err = b.registerReleaseBinding(final, name)
	}
	if err != nil {
		b.setReleaseError("plir: optional root slot: %v", err)
		return
	}
	b.appendReleaseBirth(name, final.ID)
	b.ops[index].ReleaseUses = append(b.ops[index].ReleaseUses, ReleaseUseV1{
		Role: ReleaseUseProduce, BindingID: final.ID, DescriptorID: descriptor,
		GuardIDs: releaseDescriptorGuardIDs(b.releasePool, descriptor),
	})
}

// Loop cleanup names the latest static generation of the same guarded slot.
// The entry and backedge share its physical token local. A zero-iteration
// exit therefore sees the entry's zero token and absent discriminant.
func (p *cleanupPlanBuilder) optionalRootCleanupGenerationV2(item cleanupPlanItem) cleanupPlanItem {
	if p.builder == nil || !p.builder.hasOptionalRootSlotV2(item.ownerPath) {
		return item
	}
	births := p.builder.releaseBirthByOwner[item.ownerPath]
	index := p.releaseBirthIndex[item.ownerPath] - 1
	if index < 0 || index >= len(births) {
		return item
	}
	latest := p.builder.releaseBindingByID[births[index]]
	old := p.builder.releaseBindingByID[item.releaseBindingID]
	if latest.TypeName == old.TypeName && latest.DescriptorID == old.DescriptorID &&
		latest.ValueID == old.ValueID && len(latest.DropFlags) == 0 {
		item.releaseBindingID = latest.ID
	}
	return item
}

// OptionalRootSlotOperationV2 identifies a verified slot operation for the
// source-aware lowering proof. It does not authorize a birth by itself.
func OptionalRootSlotOperationV2(op Operation) (string, bool, bool) {
	if op.Kind != OpAssign || len(op.Inputs) != 1 || len(op.Outputs) != 1 ||
		(op.Note != optionalRootEmptySlotV2 && op.Note != optionalRootRebindV2 &&
			op.Note != optionalRootInitialPayloadV4) {
		return "", false, false
	}
	return op.Outputs[0], op.Inputs[0] == "none", true
}

func OptionalRootInitialPayloadV4(op Operation) bool {
	return op.Note == optionalRootInitialPayloadV4
}

func optionalRootSlotAssignProofV2(
	fn Function, op Operation, bindings map[string]releasecontract.ReleaseBindingV1,
) bool {
	root, empty, marked := OptionalRootSlotOperationV2(op)
	if !marked || root == "" || strings.Contains(root, ".") {
		return false
	}
	var source, target releasecontract.ReleaseBindingV1
	for _, use := range op.ReleaseUses {
		switch use.Role {
		case ReleaseUseProduce:
			if target.ID != "" {
				return false
			}
			target = bindings[use.BindingID]
		case ReleaseUseTransfer:
			if source.ID != "" {
				return false
			}
			source = bindings[use.BindingID]
		default:
			return false
		}
	}
	if target.ID == "" || target.ValueID != valueID(ValueLocal, root) ||
		target.BirthID != op.ID+":output:0" || !optionalRootSlotTargetTokensV16(target) ||
		len(target.DropFlags) != 0 || !strings.HasSuffix(target.TypeName, "?") {
		return false
	}
	if empty {
		if source.ID != "" || len(op.ReleaseUses) != 1 {
			return false
		}
		for _, token := range target.Tokens {
			if token.Allocation != (releasecontract.ReleaseAllocationRefV1{
				Kind: releasecontract.ReleaseAllocationInherited,
			}) {
				return false
			}
		}
		return true
	}
	if (op.Note != optionalRootRebindV2 && op.Note != optionalRootInitialPayloadV4) ||
		source.ID == "" || len(op.ReleaseUses) != 2 ||
		source.TypeName+"?" != target.TypeName || len(source.DropFlags) != 0 ||
		!releaseOperationValueMatches(source.ValueID, op.Inputs[0]) {
		return false
	}
	return optionalRootPayloadTokensV16(source, target.Tokens)
}

// ops and bindings index fn.Ops and fn.ReleaseBindings by ID; the release
// contract verifier builds both once per function and shares them.
func verifyOptionalRootSlotSitesV2(
	fn Function,
	descriptors map[string]releasecontract.ReleaseDescriptorV1,
	ops operationIndex,
	bindings map[string]releasecontract.ReleaseBindingV1,
) error {
	for _, block := range fn.Blocks {
		for index, id := range block.Ops {
			// Read the note in place; an unknown ID has the empty note of the
			// zero operation. Only an optional root site is copied.
			note := ""
			if found := ops[id]; found != nil {
				note = found.Note
			}
			if note != optionalRootEmptySlotV2 && note != optionalRootRebindV2 &&
				note != optionalRootInitialPayloadV4 {
				continue
			}
			op := ops.at(id)
			if !fn.ExplicitMemoryRuntimeV2 {
				return fmt.Errorf("plir verifier: %s optional root slot needs explicit v2", fn.Name)
			}
			if !optionalRootSlotAssignProofV2(fn, op, bindings) {
				return fmt.Errorf(
					"plir verifier: %s invalid optional root slot assignment at %s", fn.Name, op.ID,
				)
			}
			root, _, _ := OptionalRootSlotOperationV2(op)
			var target releasecontract.ReleaseBindingV1
			for _, use := range op.ReleaseUses {
				if use.Role == ReleaseUseProduce {
					target = bindings[use.BindingID]
				}
			}
			descriptor := descriptors[target.DescriptorID]
			if descriptor.Layout.Kind != releasecontract.ReleaseLayoutOptional ||
				descriptor.Layout.ShapeID != releaseDataflowSumShapeIDV2(
					releasecontract.ReleaseLayoutOptional, target.TypeName, 1) ||
				len(descriptor.Children) != 1 || descriptor.Children[0].Path != "value" ||
				!optionalRootSlotGuardsExactV16(target, descriptor, descriptors) {
				return fmt.Errorf(
					"plir verifier: %s optional root slot has no exact optional descriptor", fn.Name,
				)
			}
			for _, use := range op.ReleaseUses {
				if use.Role == ReleaseUseTransfer &&
					bindings[use.BindingID].DescriptorID != descriptor.Children[0].DescriptorID {
					return fmt.Errorf("plir verifier: %s optional root slot changed its heap descriptor", fn.Name)
				}
			}
			if op.Note == optionalRootEmptySlotV2 {
				if op.Inputs[0] != "none" {
					return fmt.Errorf("plir verifier: %s optional root entry is not absent", fn.Name)
				}
				continue
			}
			if op.Note == optionalRootInitialPayloadV4 && fn.ExplicitMemoryRuntimeV2 {
				continue // Exact transfer and guarded produce were proved above.
			}
			if index == 0 {
				return fmt.Errorf("plir verifier: %s optional replacement lacks old release", fn.Name)
			}
			previous := ops.at(block.Ops[index-1])
			if previous.Kind != OpRelease || previous.Source != op.Source ||
				len(previous.ReleaseUses) != 1 || previous.ReleaseUses[0].Role != ReleaseUseDrop ||
				bindings[previous.ReleaseUses[0].BindingID].ValueID != valueID(ValueLocal, root) ||
				previous.ReleaseUses[0].DescriptorID != target.DescriptorID {
				return fmt.Errorf(
					"plir verifier: %s optional replacement lacks exact old root release", fn.Name,
				)
			}
		}
	}
	return nil
}
