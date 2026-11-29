package plir

import (
	"strings"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/semantics"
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
