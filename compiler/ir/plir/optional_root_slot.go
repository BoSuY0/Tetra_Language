package plir

import (
	"fmt"
	"strings"
	"tetra_language/compiler/frontend/syntax"
	"tetra_language/compiler/ir/releasecontract"
	"tetra_language/compiler/sema/semantics"
)

// A root declared absent and assigned inside an if arm reaches the join with
// a payload on one path and none on the other. The guarded slot keeps one
// binding per path, so the join merges two generations of the same slot and
// the scope exit releases under the presence flag. Only explicit v2 selects
// it, for an enum payload or one plain owned slice payload.
func (b *builder) optionalRootBranchSlotV16(
	root *frontend.LetStmt, assign *frontend.AssignStmt,
) bool {
	if b == nil || root == nil || assign == nil || !b.fn.ExplicitMemoryRuntimeV2 {
		return false
	}
	_, absent := root.Value.(*frontend.NoneLitExpr)
	return (absent || b.optionalRootPayloadBirthV17(root)) &&
		(b.optionalRootEnumPayloadV16(root.Name) || b.optionalRootSlicePayloadV17(root.Name))
}

// optionalRootBranchSuccessorV16 keeps a guarded optional root slot live
// across an if join when every reaching arm holds exactly one generation of
// that same slot. The exit cleanup then names the latest generation, and the
// slot's presence flag decides at run time whether a payload is released.
// The dataflow verifier still proves one release per path.
func (p *cleanupPlanBuilder) optionalRootBranchSuccessorV16(
	incoming cleanupPlanItem, arms []cleanupPlanState,
) bool {
	if p == nil || p.builder == nil || !p.builder.fn.ExplicitMemoryRuntimeV2 ||
		len(p.loops) != 0 || len(arms) < 2 || incoming.ownerPath == "" ||
		strings.Contains(incoming.ownerPath, ".") || incoming.conditional != nil ||
		!p.builder.hasOptionalRootSlotV2(incoming.ownerPath) {
		return false
	}
	base, ok := p.builder.releaseBindingByID[incoming.releaseBindingID]
	if !ok || base.DescriptorID == "" || len(base.DropFlags) != 0 ||
		base.ValueID != valueID(ValueLocal, incoming.ownerPath) {
		return false
	}
	changed := false
	for _, arm := range arms {
		match, matches := cleanupPlanItem{}, 0
		for _, candidate := range arm.owners {
			if candidate.ownerPath == incoming.ownerPath {
				match = candidate
				matches++
			}
		}
		if matches != 1 || match.kind != incoming.kind || match.conditional != nil {
			return false
		}
		binding, found := p.builder.releaseBindingByID[match.releaseBindingID]
		if !found || binding.ValueID != base.ValueID || binding.TypeName != base.TypeName ||
			binding.DescriptorID != base.DescriptorID || len(binding.DropFlags) != 0 {
			return false
		}
		changed = changed || binding.ID != base.ID
	}
	return changed
}

// An optional enum root joins the guarded slot lane only when its one
// declaration is literal none or a direct owned payload birth. Its descriptor
// must guard the payload with the presence flag and then with the enum's own
// case guards, and every leaf must be a plain allocation. Other payload-first
// enum roots keep their sum generations.
func (b *builder) optionalRootEnumSlotDescriptorV16(
	name string, info *semantics.TypeInfo,
) (string, bool) {
	payload := b.types[info.ElemType]
	if payload == nil || payload.Kind != semantics.TypeEnum ||
		!b.optionalRootAbsentDeclarationV16(name) {
		return "", false
	}
	byID := releaseDescriptorsInPool(b.releasePool)
	shape := releaseDataflowSumShapeIDV2(releasecontract.ReleaseLayoutOptional, info.Name, 1)
	id := ""
	for _, descriptor := range b.releasePool.Descriptors {
		if descriptor.Layout.ShapeID != shape ||
			descriptor.Layout.Kind != releasecontract.ReleaseLayoutOptional {
			continue
		}
		if id != "" || len(descriptor.Children) != 1 {
			return "", false
		}
		child := descriptor.Children[0]
		if child.Path != "value" || child.TypeParamIndex != nil || child.Repeat != nil ||
			byID[child.DescriptorID].Layout.Kind != releasecontract.ReleaseLayoutEnum ||
			!optionalRootPlainLeavesV16(byID, child.DescriptorID) ||
			len(releaseDescriptorGuardIDs(b.releasePool, descriptor.ID)) !=
				1+len(releaseDescriptorGuardIDs(b.releasePool, child.DescriptorID)) {
			return "", false
		}
		id = descriptor.ID
	}
	return id, id != ""
}

func optionalRootPlainLeavesV16(
	byID map[string]releasecontract.ReleaseDescriptorV1, id string,
) bool {
	leaves := 0
	var walk func(string, int) bool
	walk = func(id string, depth int) bool {
		descriptor, found := byID[id]
		if !found || depth > 8 {
			return false
		}
		if descriptor.Action.Kind == releasecontract.ReleaseActionAllocation {
			leaves++
			return len(descriptor.Children) == 0
		}
		switch descriptor.Layout.Kind {
		case releasecontract.ReleaseLayoutEnum, releasecontract.ReleaseLayoutStruct:
		default:
			return false
		}
		for _, child := range descriptor.Children {
			if child.TypeParamIndex != nil || child.Repeat != nil ||
				!walk(child.DescriptorID, depth+1) {
				return false
			}
		}
		return true
	}
	return walk(id, 0) && leaves != 0
}

// An absence-only enum root is never replaced, so it keeps its existing sum
// route; only a carried replacement moves it onto the guarded slot.
func (b *builder) optionalRootEnumPayloadV16(name string) bool {
	info := b.types[b.typeNameForValuePath(name)]
	if info == nil || info.Kind != semantics.TypeOptional {
		return false
	}
	payload := b.types[info.ElemType]
	return payload != nil && payload.Kind == semantics.TypeEnum
}

func (b *builder) optionalRootAbsentDeclarationV16(name string) bool {
	if b == nil || b.fn.Decl == nil || !b.fn.ExplicitMemoryRuntimeV2 {
		return false
	}
	lets, absent, rebound := 0, false, false
	var walk func([]frontend.Stmt)
	walk = func(body []frontend.Stmt) {
		for _, stmt := range body {
			switch s := stmt.(type) {
			case *frontend.LetStmt:
				if s.Name == name {
					lets++
					_, absent = s.Value.(*frontend.NoneLitExpr)
					absent = absent || b.optionalRootPayloadBirthV17(s)
				}
			case *frontend.IfStmt:
				walk(s.Then)
				walk(s.Else)
			case *frontend.IfLetStmt:
				rebound = rebound || s.Name == name
				walk(s.Then)
				walk(s.Else)
			case *frontend.MatchStmt:
				for _, arm := range s.Cases {
					walk(arm.Body)
				}
			case *frontend.WhileStmt:
				walk(s.Body)
			case *frontend.ForRangeStmt:
				rebound = rebound || s.Name == name
				walk(s.Body)
			case *frontend.UnsafeStmt:
				walk(s.Body)
			case *frontend.IslandStmt:
				walk(s.Body)
			}
		}
	}
	walk(b.fn.Decl.Body)
	for _, param := range b.fn.Decl.Params {
		rebound = rebound || param.Name == name
	}
	return lets == 1 && absent && !rebound
}

// A slot claim keeps one token per payload allocation leaf, under "value".
// A slice payload has exactly that one leaf.
func optionalRootSlotTargetTokensV16(target releasecontract.ReleaseBindingV1) bool {
	payload := strings.TrimSuffix(target.TypeName, "?")
	if optionalRootSingleLeafPayloadV16(payload) {
		return len(target.Tokens) == 1 && target.Tokens[0].LeafPath == "value" &&
			target.Tokens[0].TokenOrdinal == 0
	}
	if len(target.Tokens) == 0 {
		return false
	}
	for index, token := range target.Tokens {
		if token.TokenOrdinal != uint32(index) || !strings.HasPrefix(token.LeafPath, "value/") {
			return false
		}
	}
	return true
}

// A heap slice or a String payload is one allocation leaf. This stays local:
// plirOwnedAllocationSliceType itself must not admit String.
func optionalRootSingleLeafPayloadV16(name string) bool {
	return plirOwnedAllocationSliceType(name) || name == "str"
}

// The payload's tokens map one to one, in order, onto the slot tokens under
// "value", and each keeps its allocation authority.
func optionalRootPayloadTokensV16(
	source releasecontract.ReleaseBindingV1, target []releasecontract.ReleaseTokenBindingV1,
) bool {
	if len(source.Tokens) == 0 || len(source.Tokens) != len(target) {
		return false
	}
	for index, token := range source.Tokens {
		if token.TokenOrdinal != uint32(index) || target[index].TokenOrdinal != uint32(index) ||
			optionalRootSlotLeafPathV16(token.LeafPath) != target[index].LeafPath ||
			token.Allocation != target[index].Allocation {
			return false
		}
	}
	return true
}

// The payload path is already canonical, so it joins under "value" as is.
func optionalRootSlotLeafPathV16(path string) string {
	if path == "" {
		return "value"
	}
	return "value/" + path
}

func optionalRootCopyPayloadTokensV16(
	source releasecontract.ReleaseBindingV1, target []releasecontract.ReleaseTokenBindingV1,
) bool {
	if len(source.Tokens) != len(target) {
		return false
	}
	for index := range target {
		target[index].Allocation = source.Tokens[index].Allocation
	}
	return optionalRootPayloadTokensV16(source, target)
}

// The slot descriptor has the presence guard and, for an enum payload, exactly
// the enum's case guards below it.
func optionalRootSlotGuardsExactV16(
	target releasecontract.ReleaseBindingV1, descriptor releasecontract.ReleaseDescriptorV1,
	descriptors map[string]releasecontract.ReleaseDescriptorV1,
) bool {
	if len(descriptor.Children) != 1 || len(descriptor.Children[0].Guards) != 1 ||
		descriptor.Children[0].Guards[0].Kind != releasecontract.ReleaseGuardOptionalPresent {
		return false
	}
	guards := len(descriptorScopedReleaseGuardIDs(target.DescriptorID, descriptors))
	child := descriptor.Children[0].DescriptorID
	if optionalRootSingleLeafPayloadV16(strings.TrimSuffix(target.TypeName, "?")) {
		return guards == 1
	}
	return descriptors[child].Layout.Kind == releasecontract.ReleaseLayoutEnum &&
		optionalRootPlainLeavesV16(descriptors, child) &&
		guards == 1+len(descriptorScopedReleaseGuardIDs(child, descriptors))
}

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
		if use.Role != ReleaseUseTransfer {
			continue
		}
		source := b.releaseBindingByID[use.BindingID]
		if OptionalRootInitialNominalMemberV4(op) && len(source.Tokens) == 1 && len(binding.Tokens) == 1 {
			binding.Tokens[0].Allocation = source.Tokens[0].Allocation
		} else if !optionalRootCopyPayloadTokensV16(source, binding.Tokens) {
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
			!OptionalRootInitialPayloadV4(op)) {
		return "", false, false
	}
	return op.Outputs[0], op.Inputs[0] == "none", true
}

func OptionalRootInitialPayloadV4(op Operation) bool {
	return op.Note == optionalRootInitialPayloadV4 || OptionalRootInitialNominalMemberV4(op)
}

const optionalRootNominalMemberV4 = "optional root initial nominal member v4"

func OptionalRootInitialNominalMemberV4(op Operation) bool {
	return op.Note == optionalRootNominalMemberV4
}

func optionalRootNominalDescriptorV4(
	target releasecontract.ReleaseBindingV1, descriptor releasecontract.ReleaseDescriptorV1,
	descriptors map[string]releasecontract.ReleaseDescriptorV1,
) (string, bool) {
	if len(descriptor.Children) != 1 || len(descriptor.Children[0].Guards) != 1 ||
		descriptor.Children[0].Guards[0].Kind != releasecontract.ReleaseGuardOptionalPresent ||
		len(target.Tokens) != 1 {
		return "", false
	}
	child := descriptors[descriptor.Children[0].DescriptorID]
	if child.Layout.Kind != releasecontract.ReleaseLayoutStruct || len(child.Children) != 1 {
		return "", false
	}
	field := child.Children[0]
	member, err := semantics.OwnedAllocationDescriptorIDV1("[]u8")
	return member, err == nil && field.DescriptorID == member && field.Repeat == nil &&
		field.TypeParamIndex == nil && len(field.Guards) == 0 &&
		target.Tokens[0].LeafPath == "value/"+field.Path &&
		len(descriptorScopedReleaseGuardIDs(target.DescriptorID, descriptors)) == 1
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
	if (op.Note != optionalRootRebindV2 && !OptionalRootInitialPayloadV4(op)) ||
		source.ID == "" || len(op.ReleaseUses) != 2 ||
		len(source.DropFlags) != 0 ||
		!releaseOperationValueMatches(source.ValueID, op.Inputs[0]) {
		return false
	}
	if OptionalRootInitialNominalMemberV4(op) {
		return source.TypeName == "[]u8" && len(source.Tokens) == 1 &&
			len(target.Tokens) == 1 && source.Tokens[0].LeafPath == "" &&
			strings.HasPrefix(target.Tokens[0].LeafPath, "value/") &&
			source.Tokens[0].Allocation == target.Tokens[0].Allocation
	}
	return source.TypeName+"?" == target.TypeName &&
		optionalRootPayloadTokensV16(source, target.Tokens)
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
				note != optionalRootInitialPayloadV4 && note != optionalRootNominalMemberV4 {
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
			member, nominal := optionalRootNominalDescriptorV4(target, descriptor, descriptors)
			validGuard := optionalRootSlotGuardsExactV16(target, descriptor, descriptors)
			if nominal {
				validGuard = op.Note == optionalRootEmptySlotV2 || OptionalRootInitialNominalMemberV4(op)
			} else if OptionalRootInitialNominalMemberV4(op) {
				validGuard = false
			}
			if descriptor.Layout.Kind != releasecontract.ReleaseLayoutOptional ||
				descriptor.Layout.ShapeID != releaseDataflowSumShapeIDV2(
					releasecontract.ReleaseLayoutOptional, target.TypeName, 1) ||
				len(descriptor.Children) != 1 || descriptor.Children[0].Path != "value" || !validGuard {
				return fmt.Errorf(
					"plir verifier: %s optional root slot has no exact optional descriptor", fn.Name,
				)
			}
			sourceDescriptor := descriptor.Children[0].DescriptorID
			if nominal {
				sourceDescriptor = member
				if index+1 >= len(block.Ops) {
					return fmt.Errorf("plir verifier: %s nominal optional has no guarded put", fn.Name)
				}
				put := ops.at(block.Ops[index+1])
				if !nominalOptionalPutProofV4(fn, put, target, bindings) {
					return fmt.Errorf("plir verifier: %s nominal optional lacks its exact guarded put", fn.Name)
				}
			}
			for _, use := range op.ReleaseUses {
				if use.Role != ReleaseUseTransfer {
					continue
				}
				source := bindings[use.BindingID]
				if source.DescriptorID != sourceDescriptor {
					return fmt.Errorf("plir verifier: %s optional root slot changed its heap descriptor", fn.Name)
				}
				if nominal {
					id, _, _ := strings.Cut(source.BirthID, ":output:")
					call, found := ops.find(id)
					if !found || call.Kind != OpCall || call.CallDispatch != CallDispatchDirect ||
						len(call.Inputs) != 0 || len(call.ReleaseUses) != 1 ||
						call.ReleaseUses[0].Role != ReleaseUseProduce ||
						call.ReleaseUses[0].BindingID != source.ID {
						return fmt.Errorf("plir verifier: %s nominal member has no exact call birth", fn.Name)
					}
				}
			}
			if op.Note == optionalRootEmptySlotV2 {
				if op.Inputs[0] != "none" {
					return fmt.Errorf("plir verifier: %s optional root entry is not absent", fn.Name)
				}
				continue
			}
			if OptionalRootInitialPayloadV4(op) && fn.ExplicitMemoryRuntimeV2 {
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

func nominalOptionalPutProofV4(
	fn Function, put Operation, source releasecontract.ReleaseBindingV1,
	bindings map[string]releasecontract.ReleaseBindingV1,
) bool {
	store := put.CollectionElementStoreV2
	if put.Kind != OpIndexStore || store == nil || store.CollectionType != "[]("+source.TypeName+")" ||
		len(put.Inputs) != 3 || !releaseOperationValueMatches(source.ValueID, put.Inputs[2]) ||
		len(put.ReleaseUses) != 1 || put.ReleaseUses[0].BindingID != source.ID ||
		put.ReleaseUses[0].Role != ReleaseUseTransfer {
		return false
	}
	found := false
	for _, backing := range bindings {
		if backing.TypeName != store.CollectionType ||
			!releaseOperationValueMatches(backing.ValueID, put.Inputs[0]) {
			continue
		}
		if found || !releaseDataflowCollectionElementStoreV2(fn, backing, put) {
			return false
		}
		found = true
	}
	return found
}
