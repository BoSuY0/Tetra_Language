package plir

import (
	"fmt"
	"sort"
	"strings"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/semantics"
)

type aggregateReleaseLeafV1 struct {
	path, typeName, descriptorID string
}

type aggregateParamReleaseClaimV1 struct {
	path, typeName, descriptorID, suffix string
}

func (b *builder) ownsInoutReleaseV1() bool {
	if b == nil || !b.fn.CanonicalAggregateReleaseV1 || b.fn.Decl == nil {
		return false
	}
	for index := range b.fn.Decl.Params {
		if semantics.InoutOwnedReleaseWritebackV1(b.funcs[b.fn.Name], index) {
			return true
		}
	}
	return false
}

// recordReleaseArmCleanupPointsV1 remembers where each arm of a branch ends,
// in source order, with the path past the last test of an open match last.
func (b *builder) recordReleaseArmCleanupPointsV1(
	stmt frontend.Stmt, points ...releaseCleanupPointV1,
) {
	if !b.ownsInoutReleaseV1() {
		return
	}
	if b.releaseArmCleanupPoints == nil {
		b.releaseArmCleanupPoints = map[frontend.Stmt][]releaseCleanupPointV1{}
	}
	b.releaseArmCleanupPoints[stmt] = points
}

// A consumed replacement can leave through one arm's inout field. Retire its
// unused authority on every other arm that reaches the join. The checker has
// already excluded a later use of that partially moved value. An arm that
// returned, threw, broke or continued released its owners on its own edge.
func (p *cleanupPlanBuilder) closeInoutBranchOwnersV1(
	stmt frontend.Stmt, before cleanupPlanState, arms []*cleanupPlanState, edges []string,
) {
	if p == nil || !p.builder.ownsInoutReleaseV1() {
		return
	}
	points, ok := p.builder.releaseArmCleanupPoints[stmt]
	if !ok || len(points) != len(arms) || len(edges) != len(arms) {
		return
	}
	at := sourceString(stmt.Pos())
	for _, owner := range before.owners {
		binding := p.builder.releaseBindingByID[owner.releaseBindingID]
		if !strings.HasPrefix(binding.BirthID, "entry:param:") {
			continue
		}
		held := make([]bool, len(arms))
		someHeld, someMoved := false, false
		for index, arm := range arms {
			if arm.stopped {
				continue
			}
			for _, candidate := range arm.owners {
				held[index] = held[index] || candidate.ownerPath == owner.ownerPath
			}
			someHeld = someHeld || held[index]
			someMoved = someMoved || !held[index]
		}
		if !someHeld || !someMoved {
			continue
		}
		for index, arm := range arms {
			if arm.stopped || !held[index] {
				continue
			}
			p.appendAction(owner, edges[index]+"@"+at)
			action := &p.actions[len(p.actions)-1]
			action.Block, action.AfterOp = points[index].block, points[index].after
			p.markTransferred(owner.ownerPath, arm)
		}
	}
}

func (b *builder) checkInoutReleaseBirthV1(stmt frontend.Stmt, binding ReleaseBindingV1) {
	if !b.fn.CanonicalAggregateReleaseV1 {
		return
	}
	_, path, _ := strings.Cut(binding.ValueID, ":")
	// An overwrite temporary names the field it replaces; report the field.
	path, _, _ = strings.Cut(path, "$")
	root, _, _ := strings.Cut(path, ".")
	for index, param := range b.fn.Decl.Params {
		if param.Name != root || param.Ownership != "inout" {
			continue
		}
		sig := b.funcs[b.fn.Name]
		_, unguarded := semantics.OwnedAllocationLeavesV1(sig.ParamTypes[index], b.types)
		supported := semantics.InoutOwnedReleaseWritebackV1(sig, index) &&
			index < len(sig.ParamReleaseDescriptors) && sig.ParamReleaseDescriptors[index] != nil &&
			unguarded && !plirOwnedAllocationSliceType(sig.ParamTypes[index]) &&
			b.fn.ThrowsType == ""
		if b.fn.ExplicitMemoryRuntimeV2 && b.fn.InoutOwnedSlicesV2[index] && b.fn.ThrowsType == "" &&
			index < len(sig.ParamReleaseDescriptors) && sig.ParamReleaseDescriptors[index] != nil {
			if semantics.BareInoutOwnerType(sig.ParamTypes[index], b.types) && path == root {
				supported = true
			}
			if field, carrier := semantics.ManagedBackingInoutField(sig, index, b.types); carrier &&
				(path == root+"."+field.Name && binding.TypeName == field.TypeName ||
					sig.ManagedBackingDirectory != "" &&
						path == root+"."+sig.ManagedBackingDirectory && binding.TypeName == "[]i32") {
				supported = true
			}
		}
		if !supported {
			supported = b.globalOwnedBareInoutV10(index)
		}
		if !supported {
			supported = b.inoutGuardedEnumWritebackV13(index)
		}
		if !supported {
			b.setReleaseError(
				("%s: owned slice inout assignment to '%s' is unsupported until " +
					"inout token sidecars and overwrite cleanup are available"),
				sourceString(stmt.Pos()), path,
			)
		}
	}
}

func (b *builder) attachInoutReturnReleaseV1(op *Operation) {
	if !b.fn.CanonicalAggregateReleaseV1 {
		return
	}
	sig := b.funcs[b.fn.Name]
	for index, param := range b.fn.Decl.Params {
		if !semantics.InoutOwnedReleaseWritebackV1(sig, index) {
			continue
		}
		uses, paths := b.aggregatePathReleaseUsesV1(param.Name)
		op.Inputs = append(op.Inputs, paths...)
		op.ReleaseUses = append(op.ReleaseUses, uses...)
	}
}

func (b *builder) checkManagedBackingReturn(op *Operation, root string) {
	if !b.fn.ExplicitMemoryRuntimeV2 {
		return
	}
	sig := b.funcs[b.fn.Name]
	fields := semantics.ManagedBackingConstructorFields(sig, b.types)
	if len(fields) == 0 {
		return
	}
	local, found := b.fn.Locals[root]
	if found && !local.ActorField && local.TypeName == sig.ReturnType &&
		len(op.ReleaseUses) == len(fields) {
		matches := 0
		for _, field := range fields {
			path := root + "." + field.Name
			backing, err := semantics.OwnedAllocationDescriptorIDV1(field.TypeName)
			for _, use := range op.ReleaseUses {
				binding, bound := b.releaseBindingByID[use.BindingID]
				if bound && err == nil && use.Role == ReleaseUseTransfer &&
					binding.TypeName == field.TypeName && binding.DescriptorID == backing &&
					releaseOperationValueMatches(binding.ValueID, path) {
					matches++
					break
				}
			}
		}
		if matches == len(fields) {
			return
		}
	}
	b.setReleaseError("plir: %s must return its exact backing owner", b.fn.Name)
}

func (p *cleanupPlanBuilder) markReleaseUsesAtSourceV1(
	source string, role ReleaseUseRole, state *cleanupPlanState,
) {
	if p == nil || p.builder == nil || state == nil {
		return
	}
	ops := p.builder.ops
	for position := range ops {
		op := &ops[position]
		if op.Source != source {
			continue
		}
		for _, use := range op.ReleaseUses {
			if use.Role == role {
				binding := p.builder.releaseBindingByID[use.BindingID]
				_, path, _ := strings.Cut(binding.ValueID, ":")
				p.markTransferred(path, state)
			}
		}
	}
}

// Inout values are written back after the call. Retire storage owned by the
// destination before that writeback, then retain the source's canonical claim.
func (b *builder) attachInoutAggregateReleaseV1(
	opIndex int, call *frontend.CallExpr, sig semantics.FuncSig,
) {
	if b.frameIsReleaseQuarantinedV1() {
		return
	}
	var destinations []int
	for index := range sig.InoutSliceOwnerSummary {
		destinations = append(destinations, index)
	}
	sort.Ints(destinations)
	for _, index := range destinations {
		if index < 0 || index >= len(call.Args) {
			continue
		}
		root := exprPath(call.Args[index])
		if b.fn.CanonicalAggregateReleaseV1 &&
			semantics.InoutOwnedReleaseWritebackV1(sig, index) {
			b.attachOwnedInoutReleaseV1(opIndex, root, sig, index)
			continue
		}
		var paths []string
		for path := range sig.InoutSliceOwnerSummary[index] {
			paths = append(paths, path)
		}
		sort.Strings(paths)
		for _, path := range paths {
			sources := sig.InoutSliceOwnerSummary[index][path]
			if len(sources) != 1 || sources[0].ParamIndex < 0 ||
				sources[0].ParamIndex >= len(call.Args) {
				continue
			}
			source := exprPath(call.Args[sources[0].ParamIndex])
			if sources[0].ParamPath != "" {
				source += "." + sources[0].ParamPath
			}
			target := root
			if path != "" {
				target += "." + path
			}
			if source == target {
				continue
			}
			old, exists := b.releaseBindingForValue(target)
			next, found := b.releaseBindingForValue(source)
			if exists && (!found || old.ID != next.ID) &&
				releaseOperationValueMatches(old.ValueID, target) {
				use, live := b.terminalReleaseUseForValue(target, ReleaseUseDrop, "")
				if live {
					b.addOperation(Operation{
						Kind: OpRelease, Source: sourceString(call.At),
						Inputs: []string{old.ValueID}, ReleaseUses: []ReleaseUseV1{use},
						Note: "inout writeback retires previous field",
					})
				}
			}
			delete(b.releaseBindingByValue, target)
			b.bindAggregateReleaseAliasV1(target, source)
			if !found {
				b.recordLocalAssignmentPath(target, source, call.At)
			}
		}
	}
}

func (b *builder) attachOwnedInoutReleaseV1(
	opIndex int, root string, sig semantics.FuncSig, index int,
) {
	if index >= len(sig.ParamReleaseDescriptors) || sig.ParamReleaseDescriptors[index] == nil {
		b.setReleaseError("plir: %s unsupported inout allocation layout", b.fn.Name)
		return
	}
	ref := sig.ParamReleaseDescriptors[index]
	typeName := sig.ParamTypes[index]
	leaves, supported := b.aggregateReleaseLeavesV1(typeName, ref.DescriptorID)
	if !supported {
		leaves, supported = b.globalOwnedCallerInoutLeavesV10(root, sig, index)
	}
	if b.fn.ExplicitMemoryRuntimeV2 && semantics.BareInoutOwnerType(typeName, b.types) &&
		sig.ThrowsType == "" &&
		sig.ReleaseContractLocal && semantics.InoutOwnedReleaseWritebackV1(sig, index) {
		descriptor := releaseDescriptorsInPool(b.releasePool)[ref.DescriptorID]
		if descriptor.Action.Kind == releasecontract.ReleaseActionAllocation &&
			descriptor.EarlyReleaseSafe &&
			len(descriptor.Children) == 0 && len(descriptor.Guards) == 0 {
			leaves = []aggregateReleaseLeafV1{{"", typeName, ref.DescriptorID}}
			supported = true
		}
	}
	if !supported {
		leaves, supported = b.inoutGuardedEnumCallerLeavesV13(root, sig, index)
	}
	if !supported {
		b.setReleaseError("plir: %s unsupported inout allocation layout", b.fn.Name)
		return
	}
	for _, leaf := range leaves {
		path := root
		if leaf.path != "" {
			path += "." + leaf.path
		}
		old, found := b.releaseBindingForValue(path)
		if !found || !releaseOperationValueMatches(old.ValueID, path) {
			b.setReleaseError("plir: %s inout replacement requires canonical owner '%s'",
				b.fn.Name, path)
			return
		}
		use, _ := b.terminalReleaseUseForValue(path, ReleaseUseConsume, old.DescriptorID)
		b.ops[opIndex].Inputs = append(b.ops[opIndex].Inputs, old.ValueID)
		b.ops[opIndex].ReleaseUses = append(b.ops[opIndex].ReleaseUses, use)
		output := b.addAdoptedAggregateFieldValue(path, leaf.typeName, b.ops[opIndex])
		ordinal := len(b.ops[opIndex].Outputs)
		b.ops[opIndex].Outputs = append(b.ops[opIndex].Outputs, output)
		birth := fmt.Sprintf("%s:output:%d", b.ops[opIndex].ID, ordinal)
		binding := releasecontract.ReleaseBindingV1{
			ID: "binding:" + b.fn.Name + ":" + birth, FunctionID: b.fn.Name,
			ValueID: output, BirthID: birth, TypeName: leaf.typeName,
			DescriptorID: leaf.descriptorID,
			Tokens:       releaseInheritedTokenBindings(b.releasePool, leaf.descriptorID, birth),
		}
		final, err := releasecontract.FinalizeReleaseBindingV1(binding, b.releasePool)
		if err == nil {
			err = b.addCallResultReleaseValues(final, path, b.ops[opIndex])
		}
		if err == nil {
			err = b.registerReleaseBinding(final, path)
		}
		if err != nil {
			b.setReleaseError("plir: inout producer: %v", err)
			return
		}
		b.appendReleaseBirth(path, final.ID)
		b.ops[opIndex].ReleaseUses = append(b.ops[opIndex].ReleaseUses, ReleaseUseV1{
			Role: ReleaseUseProduce, BindingID: final.ID, DescriptorID: final.DescriptorID,
		})
	}
}

// A structural alias is admissible only when every use of the materialized
// leaf is visible to the dataflow proof. Guarded carriers use the existing
// guarded verifier until they have materialized leaf aliases of their own.
func canonicalAggregateAliasUseV1(fn Function, birth Operation, binding ReleaseBindingV1) bool {
	if !aggregateBirthNoteV1(birth.Note) || len(birth.Outputs) != 1 {
		return false
	}
	var aliases []string
	_, owner, _ := strings.Cut(binding.ValueID, ":")
	if strings.HasPrefix(owner, birth.Outputs[0]+".") {
		aliases = append(aliases, owner)
	}
	for _, value := range fn.Values {
		if value.Kind == ValueView &&
			releaseOperationValueMatches(binding.ValueID, value.Lifetime.Owner) {
			_, name, _ := strings.Cut(value.ID, ":")
			if strings.HasPrefix(name, birth.Outputs[0]+".") {
				aliases = append(aliases, name)
			}
		}
	}
	if len(aliases) == 0 {
		return false
	}
	for _, op := range fn.Ops {
		if op.ID == birth.ID || len(op.ReleaseUses) != 0 {
			continue
		}
		for _, alias := range aliases {
			if op.Kind == OpAggregate && aggregateBirthNoteV1(op.Note) &&
				len(op.Outputs) == 1 && strings.HasPrefix(alias, op.Outputs[0]+".") {
				continue
			}
			if releaseDataflowInputReadsV1("view:"+alias, op.Outputs) && op.Kind != OpAssign {
				return false
			}
			if !releaseDataflowInputReadsV1("view:"+alias, op.Inputs) {
				continue
			}
			switch op.Kind {
			case OpAssign:
				if len(op.Inputs) != 1 || len(op.Outputs) != 1 {
					return false
				}
			case OpAllocIntent:
				if !releaseDataflowIslandAggregateAliasAllocationV12(
					fn, op, alias, binding,
				) {
					return false
				}
			case OpIndexLoad, OpIndexStore:
				if len(op.Inputs) != 2 || op.Inputs[0] != alias {
					return false
				}
			case OpGuard:
				if len(op.Outputs) != 0 {
					return false
				}
			case OpCall:
				if op.CallDispatch != CallDispatchDirect || op.CallTarget == "" {
					return false
				}
			case OpAggregate:
				if !aggregateBirthNoteV1(op.Note) {
					return false
				}
			case OpReturn, OpThrow:
			default:
				return false
			}
		}
	}
	return true
}

func (b *builder) aggregateParamReleaseClaimsV1(
	name, typeName, descriptorID string,
) []aggregateParamReleaseClaimV1 {
	leaves, supported := b.aggregateReleaseLeavesV1(typeName, descriptorID)
	if !supported {
		leaves, supported = b.conditionalIslandResultLeavesV2(typeName, descriptorID)
	}
	if !supported {
		if claims, exact := b.guardedStructArgumentClaimsV13(
			name, typeName, descriptorID,
		); exact {
			return claims
		}
		path, leafType := b.consumedReleaseClaimV1(name, typeName)
		return []aggregateParamReleaseClaimV1{{path, leafType, descriptorID, ""}}
	}
	var claims []aggregateParamReleaseClaimV1
	for _, leaf := range leaves {
		claims = append(claims, aggregateParamReleaseClaimV1{
			name + "." + leaf.path, leaf.typeName, leaf.descriptorID, ":" + leaf.path,
		})
	}
	return claims
}

func (b *builder) aggregateReleaseLeavesV1(
	typeName, descriptorID string,
) ([]aggregateReleaseLeafV1, bool) {
	if b.fn.ExplicitMemoryRuntimeV2 {
		fields, derived, err := semantics.ManagedBackingCarrierDescriptor(typeName, b.types)
		if err != nil {
			b.setReleaseError("plir: derive %s backing carrier: %v", typeName, err)
			return nil, false
		}
		if len(fields) != 0 && derived.Root != nil && derived.Root.DescriptorID == descriptorID {
			root := releaseDescriptorsInPool(b.releasePool)[descriptorID]
			if root.Action.Kind != releasecontract.ReleaseActionChildren ||
				len(root.Guards) != 0 || len(root.Children) != len(fields) {
				b.setReleaseError("plir: %s backing carrier descriptor disagrees with layout", typeName)
				return nil, false
			}
			out := make([]aggregateReleaseLeafV1, 0, len(fields))
			for _, field := range fields {
				leaf, err := semantics.OwnedAllocationDescriptorIDV1(field.TypeName)
				if err != nil {
					b.setReleaseError("plir: derive %s backing claim: %v", typeName, err)
					return nil, false
				}
				for _, child := range root.Children {
					if child.Path == field.Name && child.DescriptorID == leaf &&
						len(child.Guards) == 0 {
						out = append(out, aggregateReleaseLeafV1{field.Name, field.TypeName, leaf})
						break
					}
				}
			}
			if len(out) != len(fields) {
				b.setReleaseError("plir: %s backing carrier descriptor disagrees with layout", typeName)
				return nil, false
			}
			return out, true
		}
	}
	leaves, supported := semantics.OwnedAllocationLeavesV1(typeName, b.types)
	if b.fn.CanonicalAggregateReleaseV1 {
		leaves, supported = semantics.OwnedReleaseLeavesV2(typeName, b.types)
	}
	if !supported || plirOwnedAllocationSliceType(typeName) {
		return nil, false
	}
	if len(releaseDescriptorGuardIDs(b.releasePool, descriptorID)) != 0 {
		return nil, false
	}
	descriptors := releaseDescriptorsInPool(b.releasePool)
	if descriptors[descriptorID].Action.Kind != releasecontract.ReleaseActionChildren {
		return nil, false
	}
	var out []aggregateReleaseLeafV1
	for _, leaf := range leaves {
		id := descriptorID
		for _, field := range strings.Split(leaf.Path, ".") {
			next := ""
			for _, child := range descriptors[id].Children {
				if child.Path == field {
					next = child.DescriptorID
					break
				}
			}
			id = next
		}
		if id == "" {
			b.setReleaseError("plir: aggregate %s has no descriptor for %s", typeName, leaf.Path)
			return nil, true
		}
		out = append(out, aggregateReleaseLeafV1{leaf.Path, leaf.TypeName, id})
	}
	return out, true
}

func (b *builder) adoptAggregateReleaseLeavesV1(
	opIndex int, call *frontend.CallExpr, target, typeName, descriptorID string,
) bool {
	leaves, supported := b.aggregateReleaseLeavesV1(typeName, descriptorID)
	if !supported {
		leaves, supported = b.conditionalIslandResultLeavesV2(typeName, descriptorID)
	}
	if !supported {
		return false
	}
	if b.frameIsReleaseQuarantinedV1() {
		return true
	}
	sig, _ := b.funcSigForReleaseCall(call, call.Name)
	for _, leaf := range leaves {
		path := target + "." + leaf.path
		source, aliases := semantics.OwnedAllocationReturnSourceV1(sig,
			semantics.OwnedAllocationLeafV1{Path: leaf.path, TypeName: leaf.typeName}, b.types)
		if aliases && source.ParamIndex < len(call.Args) &&
			semanticStringAtV1(sig.ParamOwnership, source.ParamIndex) != "consume" {
			arg := exprPath(call.Args[source.ParamIndex])
			if source.ParamPath != "" {
				arg += "." + source.ParamPath
			}
			b.bindAggregateReleaseAliasV1(path, arg)
			continue
		}
		checkedLeaf := semantics.OwnedAllocationLeafV1{Path: leaf.path, TypeName: leaf.typeName}
		if !aliases && semantics.OwnedAllocationReturnMayAliasV1(sig, checkedLeaf, b.types) &&
			!(b.fn.CanonicalAggregateReleaseV1 &&
				semantics.AggregateReturnLeafProvenFreshV17(sig, checkedLeaf, b.types)) {
			b.setReleaseError(
				"plir: %s release lifecycle unsupported: aggregate transfer (ambiguous return leaf %s)",
				b.fn.Name, path,
			)
			return true
		}
		if !b.adoptAggregateReleaseLeafV1(opIndex, path, leaf) {
			return true
		}
	}
	return true
}

func (b *builder) adoptAggregateReleaseLeafV1(
	opIndex int, path string, leaf aggregateReleaseLeafV1,
) bool {
	op := &b.ops[opIndex]
	output := b.addAdoptedAggregateFieldValue(path, leaf.typeName, *op)
	birth := fmt.Sprintf("%s:output:%d", op.ID, len(op.Outputs))
	op.Outputs = append(op.Outputs, output)
	binding := releasecontract.ReleaseBindingV1{
		ID: "binding:" + b.fn.Name + ":" + birth, FunctionID: b.fn.Name,
		ValueID: output, BirthID: birth, TypeName: leaf.typeName,
		DescriptorID: leaf.descriptorID,
		Tokens:       releaseInheritedTokenBindings(b.releasePool, leaf.descriptorID, birth),
	}
	final, err := releasecontract.FinalizeReleaseBindingV1(binding, b.releasePool)
	if err == nil {
		err = b.addCallResultReleaseValues(final, path, *op)
	}
	if err == nil {
		err = b.registerReleaseBinding(final, path)
	}
	if err != nil {
		b.setReleaseError("plir: aggregate producer: %v", err)
		return false
	}
	b.appendReleaseBirth(path, final.ID)
	op.ReleaseUses = append(op.ReleaseUses, ReleaseUseV1{
		Role: ReleaseUseProduce, BindingID: final.ID, DescriptorID: final.DescriptorID,
	})
	return true
}

// Aliases retain one canonical binding. A release through any name retires all
// names. The view value also makes reads through the field visible to dataflow.
func (b *builder) bindAggregateReleaseAliasV1(target, source string) {
	if b.frameIsReleaseQuarantinedV1() {
		return
	}
	binding, found := b.releaseBindingForValue(source)
	if !found || target == "" || target == source ||
		b.typeNameForValuePath(target) != binding.TypeName {
		return
	}
	b.releaseBindingByValue[target] = binding.ID
	id := valueID(ValueView, target)
	b.addValue(Value{
		ID: id, Kind: ValueView, Type: binding.TypeName,
		Region: "fn:" + b.fn.Name, Lifetime: Lifetime{Owner: binding.ValueID},
		Borrow: BorrowImm, Escape: EscapeNoEscape,
		Provenance: Provenance{Kind: ProvenanceStack, Root: binding.ValueID},
	})
	index := b.recordLocalAssignmentPath(target, source, frontend.Position{})
	if index > 0 {
		b.ops[index].Source = b.ops[index-1].Source
	}
}

func (b *builder) bindAggregateExpressionAliasesV1(target string, expr frontend.Expr) {
	if b.moveOwnedStringAggregateFieldV7(target, expr) {
		return
	}
	source := exprPath(expr)
	b.bindAggregatePathAliasesV1(target, source)
}

func (b *builder) bindAggregatePathAliasesV1(target, source string) {
	if source == "" || target == "" {
		return
	}
	b.bindAggregateReleaseAliasV1(target, source)
	var names []string
	for name := range b.releaseBindingByValue {
		if strings.HasPrefix(name, source+".") {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	for _, name := range names {
		b.bindAggregateReleaseAliasV1(target+strings.TrimPrefix(name, source), name)
	}
}

// bindSumPatternReleaseAliasesV1 gives an active pattern payload the one
// guarded claim held by a called enum or optional root. The alias is scoped by
// the branch-state snapshot, and the root binding remains the lifecycle unit:
// only one runtime arm exists, so a consume in that arm terminates that root
// on this CFG path while sibling arms keep their own restored copy.
func (b *builder) bindSumPatternReleaseAliasesV1(
	pattern frontend.Expr,
	root string,
	typeName string,
) {
	if b == nil || !b.fn.CanonicalAggregateReleaseV1 || root == "" {
		return
	}
	binding, found := b.releaseBindingForValue(root)
	if !found || binding.TypeName != typeName || len(binding.Tokens) == 0 {
		if !found {
			b.bindSumPatternLeafReleaseAliasesV1(pattern, root, typeName)
		}
		return
	}
	info := b.types[typeName]
	if info == nil {
		return
	}
	bind := func(name string, payloadType string, leafPath string) {
		if name == "" || !plirOwnedAllocationSliceType(payloadType) {
			return
		}
		leafFound := false
		for _, token := range binding.Tokens {
			leafFound = leafFound || token.LeafPath == leafPath
		}
		leafDescriptor := b.releaseDescriptorLeafIDV1(binding.DescriptorID, leafPath)
		if !leafFound || leafDescriptor == "" {
			return
		}
		b.releaseBindingByValue[name] = binding.ID
		b.releaseLeafByValue[name] = leafPath
		b.releaseExpectedByValue[name] = leafDescriptor
		id := valueID(ValueView, name)
		b.addValue(Value{
			ID: id, Kind: ValueView, Type: payloadType,
			Region:   "fn:" + b.fn.Name,
			Lifetime: Lifetime{Owner: binding.ValueID},
			Borrow:   BorrowImm, Escape: EscapeNoEscape,
			Provenance: Provenance{
				Kind: ProvenanceStack,
				Root: binding.ValueID + "." + leafPath,
			},
		})
	}
	switch value := pattern.(type) {
	case *frontend.SomePatternExpr:
		if info.Kind == semantics.TypeOptional {
			bind(value.Name, info.ElemType, "value")
		}
	case *frontend.EnumCasePatternExpr:
		if info.Kind != semantics.TypeEnum {
			return
		}
		caseInfo, ok := info.CaseMap[value.CaseName]
		if !ok || caseInfo.Ordinal != value.EnumOrdinal {
			return
		}
		for index, name := range value.Bindings {
			if index >= len(caseInfo.PayloadTypes) {
				break
			}
			bind(
				name,
				caseInfo.PayloadTypes[index],
				fmt.Sprintf("%s.%d", caseInfo.Name, index),
			)
		}
	}
}

// bindSumPatternLeafReleaseAliasesV1 lends a pattern binder the release
// binding of the scrutinee leaf it names. A sum local built with a statically
// known case holds no root binding: each owned leaf of that case has a binding
// of its own under "<root>.<case>.<index>", or "<root>.value" for an optional.
// The binder and that leaf are one allocation, so on an explicit V2 build a
// move or drop through the binder retires the leaf on this CFG path while the
// sibling arms keep their own restored copy.
func (b *builder) bindSumPatternLeafReleaseAliasesV1(
	pattern frontend.Expr,
	root string,
	typeName string,
) {
	if b == nil || !b.fn.ExplicitMemoryRuntimeV2 || strings.Contains(root, ".") {
		return
	}
	info := b.types[typeName]
	if info == nil {
		return
	}
	switch value := pattern.(type) {
	case *frontend.SomePatternExpr:
		if info.Kind == semantics.TypeOptional && value.Name != "" {
			b.bindAggregatePathAliasesV1(value.Name, root+".value")
		}
	case *frontend.EnumCasePatternExpr:
		if info.Kind != semantics.TypeEnum {
			return
		}
		caseInfo, ok := info.CaseMap[value.CaseName]
		if !ok || caseInfo.Ordinal != value.EnumOrdinal {
			return
		}
		for index, name := range value.Bindings {
			if index >= len(caseInfo.PayloadTypes) || name == "" || name == "_" {
				continue
			}
			b.bindAggregatePathAliasesV1(
				name, fmt.Sprintf("%s.%s.%d", root, caseInfo.Name, index),
			)
		}
	}
}

// sumPayloadReleaseAliasV1 reports whether path is a pattern binder that
// bindSumPatternLeafReleaseAliasesV1 lent the leaf binding of an enum or
// optional local: an exact view of that leaf's own binding.
func (b *builder) sumPayloadReleaseAliasV1(
	path string,
	binding releasecontract.ReleaseBindingV1,
) bool {
	if b == nil || !b.fn.ExplicitMemoryRuntimeV2 || path == "" ||
		releaseOperationValueMatches(binding.ValueID, path) {
		return false
	}
	value, found := b.values[valueID(ValueView, path)]
	if !found || value.Lifetime.Owner != binding.ValueID ||
		value.Provenance.Root != binding.ValueID {
		return false
	}
	kind, name, ok := strings.Cut(binding.ValueID, ":")
	root, _, nested := strings.Cut(name, ".")
	if !ok || kind != string(ValueLocal) || !nested {
		return false
	}
	info := b.types[b.typeNameForValuePath(root)]
	return info != nil &&
		(info.Kind == semantics.TypeEnum || info.Kind == semantics.TypeOptional)
}

func (b *builder) aggregatePathReleaseUsesV1(path string) ([]ReleaseUseV1, []string) {
	names := map[string]bool{}
	for name := range b.releaseBindingByValue {
		if name == path || strings.HasPrefix(name, path+".") {
			names[name] = true
		}
	}
	var keys []string
	for name := range names {
		keys = append(keys, name)
	}
	sort.Strings(keys)
	var uses []ReleaseUseV1
	var paths []string
	for _, key := range keys {
		use, found := b.terminalReleaseUseForValue(key, ReleaseUseTransfer, "")
		if found {
			binding := b.releaseBindingByID[use.BindingID]
			uses = append(uses, use)
			paths = append(paths, binding.ValueID)
		}
	}
	return uses, paths
}

// A loop can execute zero times. A terminal body path cannot erase the
// identities needed to describe the path after the loop. Retain each entry
// identity unless an overwrite supplied a new one; dataflow checks liveness.
func (b *builder) restoreLoopEntryReleaseBindingsV1(entry releaseBindingsAtBranchV1) {
	for value, binding := range entry.bindings {
		if b.releaseBindingByValue[value] == "" {
			b.releaseBindingByValue[value] = binding
			b.releaseExpectedByValue[value] = entry.expected[value]
		}
	}
}

func (b *builder) walkAggregateReleaseOverwriteV1(stmt *frontend.AssignStmt) bool {
	if b.walkOwnedStringOptionalFieldOverwriteV10(stmt) {
		return true
	}
	if b.walkBareOwnedSliceInoutOverwriteV2(stmt) {
		return true
	}
	if b.frameIsReleaseQuarantinedV1() {
		return false
	}
	target := exprPath(stmt.Target)
	if b.walkSumReleaseOverwriteV1(stmt, target) {
		return true
	}
	leaves, supported := semantics.OwnedAllocationLeavesV1(b.typeNameForValuePath(target), b.types)
	if !supported || len(leaves) == 0 || leaves[0].Path == "" || exprPath(stmt.Value) == target {
		return false
	}
	temporary := fmt.Sprintf("%s$overwrite%d", target, b.opSeq)
	b.walkExpr(stmt.Value, temporary)
	source := exprPath(stmt.Value)
	if _, born := b.releaseBindingForValue(temporary + "." + leaves[0].Path); born {
		source = temporary
	}
	for _, leaf := range leaves {
		path := target + "." + leaf.Path
		if old, exists := b.releaseBindingForValue(path); exists {
			use, ok := b.terminalReleaseUseForValue(path, ReleaseUseDrop, old.DescriptorID)
			if ok {
				b.addOperation(Operation{
					Kind: OpRelease, Source: sourceString(stmt.At), Inputs: []string{old.ValueID},
					Note:        "owned overwrite drops previous value after RHS evaluation",
					ReleaseUses: []ReleaseUseV1{use},
				})
			}
		}
		input := source + "." + leaf.Path
		index := b.recordLocalAssignmentPath(path, input, stmt.At)
		if binding, found := b.releaseBindingForValue(input); found &&
			!releaseOperationValueMatches(binding.ValueID, input) {
			b.bindAggregateReleaseAliasV1(path, input)
			continue
		}
		b.attachLocalMoveReleaseLifecycle(index, input, path)
	}
	return true
}

func (b *builder) walkBareOwnedSliceInoutOverwriteV2(stmt *frontend.AssignStmt) bool {
	if !b.fn.ExplicitMemoryRuntimeV2 {
		return false
	}
	target := exprPath(stmt.Target)
	root, field, projected := strings.Cut(target, ".")
	if root == "" {
		return false
	}
	for index, param := range b.fn.Decl.Params {
		if param.Name != root ||
			!b.fn.InoutOwnedSlicesV2[index] && !b.globalOwnedBareInoutV10(index) {
			continue
		}
		if projected {
			sig := b.funcs[b.fn.Name]
			record, paired := semantics.ManagedBackingInoutField(sig, index, b.types)
			if !paired || sig.ManagedBackingDirectory == "" ||
				field != record.Name && field != sig.ManagedBackingDirectory {
				return false
			}
		}
		if b.frameIsReleaseQuarantinedV1() {
			b.setReleaseError("plir: bare slice inout overwrite is release quarantined")
			return true
		}
		if _, live := b.releaseBindingForValue(target); !live {
			b.setReleaseError("plir: bare slice inout overwrite has no incoming owner")
			return true
		}
		// The incoming claim is a parameter value. The assignment creates the
		// successor local generation in the same two physical slots.
		b.ensureCallResultValue(target, "", stmt.At)
		return b.walkOwnedReleaseOverwrite(stmt, target)
	}
	return false
}

// walkSumReleaseOverwriteV1 overwrites a canonical enum or optional local.
// Only the case each value holds has live leaves, so the old value releases
// the leaves it still owns and the new value installs the leaves its case
// builds, which may be none at all.
func (b *builder) walkSumReleaseOverwriteV1(stmt *frontend.AssignStmt, target string) bool {
	if target == "" || strings.Contains(target, ".") && !b.guardedSumStructFieldTargetV16(target) ||
		!b.fn.CanonicalAggregateReleaseV1 ||
		b.releaseLifecycleQuarantinedV1() || exprPath(stmt.Value) == target {
		return false
	}
	leaves, supported := semantics.OwnedReleaseSumLeavesV2(
		b.typeNameForValuePath(target), b.types,
	)
	if !supported {
		return false
	}
	nestedIslandNone := false
	for _, leaf := range leaves {
		if leaf.TypeName == "island" {
			nestedIslandNone = true
		}
	}
	zeroRebindInput := ""
	activeRebindInput := ""
	if nestedIslandNone {
		zeroRebindInput = b.nestedIslandZeroRebindInputV2(
			b.typeNameForValuePath(target), stmt.Value,
		)
		if zeroRebindInput == "" {
			activeRebindInput = b.nestedIslandActiveRebindInputV2(
				b.typeNameForValuePath(target), stmt.Value,
			)
		}
		if zeroRebindInput == "" && activeRebindInput == "" || len(leaves) != 1 ||
			leaves[0].TypeName != "island" {
			b.setReleaseError("plir: nested Island replacement needs a checked direct RHS")
			return true
		}
	}
	temporary := fmt.Sprintf("%s$overwrite%d", target, b.opSeq)
	rhsOpStart := len(b.ops)
	b.walkExpr(stmt.Value, temporary)
	if b.releaseErr != nil {
		return true
	}
	if nestedIslandNone && (len(b.ops) != rhsOpStart ||
		b.releaseBindingByValue[temporary] != "") && activeRebindInput == "" {
		b.setReleaseError("plir: nested Island zero-owner RHS created release authority")
		return true
	}
	if nestedIslandNone {
		if _, live := b.releaseBindingForValue(target + "." + leaves[0].Path); live &&
			activeRebindInput == "" {
			b.addOperation(Operation{
				Kind: OpAggregate, Source: sourceString(stmt.At),
				Inputs: []string{zeroRebindInput}, Outputs: []string{temporary},
				Note: nestedIslandZeroRHSNoteV2,
			})
		}
	}
	if activeRebindInput != "" {
		input := temporary + "." + leaves[0].Path
		newBinding, born := b.releaseBindingForValue(input)
		oldBinding, live := b.releaseBindingForValue(target + "." + leaves[0].Path)
		if !born || !live || newBinding.ID == oldBinding.ID ||
			newBinding.TypeName != "island" ||
			newBinding.DescriptorID != oldBinding.DescriptorID ||
			!releaseOperationValueMatches(newBinding.ValueID, input) {
			b.setReleaseError("plir: nested Island active RHS lacks a distinct staged binding")
			return true
		}
	}
	if replacement := b.sumOverwriteReplacementV15(target, temporary); replacement != "" {
		drop := func(path string) {
			old, exists := b.releaseBindingForValue(path)
			if !exists {
				return
			}
			use, ok := b.terminalReleaseUseForValue(path, ReleaseUseDrop, old.DescriptorID)
			if !ok {
				return
			}
			b.addOperation(Operation{
				Kind: OpRelease, Source: sourceString(stmt.At), Inputs: []string{old.ValueID},
				Note:        "owned overwrite drops previous value after RHS evaluation",
				ReleaseUses: []ReleaseUseV1{use},
			})
		}
		drop(target)
		for _, leaf := range leaves {
			drop(target + "." + leaf.Path)
		}
		index := b.recordLocalAssignmentPath(target, temporary, stmt.At)
		b.attachLocalMoveReleaseLifecycle(index, replacement, target)
		return true
	}
	source := exprPath(stmt.Value)
	for _, leaf := range leaves {
		if _, born := b.releaseBindingForValue(temporary + "." + leaf.Path); born {
			source = temporary
		}
	}
	oldLeafDropped := false
	if !nestedIslandNone {
		b.dropInoutGuardedEnumRootV13(stmt, target)
		oldLeafDropped = b.dropGuardedSumFieldCallRootV16(stmt, target)
		oldLeafDropped = b.dropSumLocalCallRootV18(stmt, target) || oldLeafDropped
	}
	oldIslandDropped := false
	activeIslandMoved := false
	newLeafMoved := false
	for _, leaf := range leaves {
		path := target + "." + leaf.Path
		if old, exists := b.releaseBindingForValue(path); exists {
			if nestedIslandNone && !b.nestedIslandOverwriteOldUniqueV2(path, old) {
				b.setReleaseError("plir: nested Island overwrite has a live alias or wrong old owner")
				return true
			}
			use, ok := b.terminalReleaseUseForValue(path, ReleaseUseDrop, old.DescriptorID)
			if !ok && nestedIslandNone {
				b.setReleaseError("plir: nested Island overwrite lost its old release binding")
				return true
			}
			if ok {
				b.addOperation(Operation{
					Kind: OpRelease, Source: sourceString(stmt.At), Inputs: []string{old.ValueID},
					Note:        "owned overwrite drops previous value after RHS evaluation",
					ReleaseUses: []ReleaseUseV1{use},
				})
				oldIslandDropped = oldIslandDropped || nestedIslandNone
				oldLeafDropped = true
			}
			delete(b.releaseBindingByValue, path)
		}
		if source == "" {
			continue
		}
		input := source + "." + leaf.Path
		binding, found := b.releaseBindingForValue(input)
		if !found {
			continue
		}
		newLeafMoved = true
		index := b.recordLocalAssignmentPath(path, input, stmt.At)
		if !releaseOperationValueMatches(binding.ValueID, input) {
			b.bindAggregateReleaseAliasV1(path, input)
			continue
		}
		if activeRebindInput != "" {
			b.attachNestedIslandActiveMoveV2(index, input, path)
		} else {
			b.attachLocalMoveReleaseLifecycle(index, input, path)
		}
		if activeRebindInput != "" {
			activeIslandMoved = index >= 0 && len(b.ops[index].ReleaseUses) == 2
		}
	}
	if activeRebindInput != "" {
		if !oldIslandDropped || !activeIslandMoved {
			b.setReleaseError("plir: nested Island active replacement lacks one old drop and one move")
			return true
		}
		b.addOperation(Operation{
			Kind: OpAssign, Source: sourceString(stmt.At),
			Inputs: []string{activeRebindInput}, Outputs: []string{target},
			Note: nestedIslandActiveRootRebindNoteV2,
		})
	}
	if oldIslandDropped {
		if activeRebindInput != "" {
			return true
		}
		// The old leaf stays released. This assignment records the checked,
		// zero-owner value now stored in the same root; it mints no new owner.
		b.addOperation(Operation{
			Kind: OpAssign, Source: sourceString(stmt.At),
			Inputs: []string{temporary}, Outputs: []string{target},
			Note: nestedIslandZeroRootRebindNoteV2,
		})
	}
	if !nestedIslandNone && !newLeafMoved {
		b.finishSumOverwriteNoLeafV18(stmt, target, temporary, oldLeafDropped)
		if b.releaseErr != nil {
			return true
		}
	}
	b.recordOwnedStringEmptySuccessorV8(stmt, target)
	return true
}

const nestedIslandZeroRootRebindNoteV2 = "nested Island checked zero-owner root rebind"
const nestedIslandZeroRHSNoteV2 = "nested Island checked zero-owner RHS"
const nestedIslandActiveRootRebindNoteV2 = "nested Island checked active root rebind"

// A fresh direct producer is a distinct owner, not a local alias of the old
// Island. Retire its scratch binding once and mint one target binding. Ordinary
// Island local copies continue through the alias-only move path.
func (b *builder) attachNestedIslandActiveMoveV2(
	opIndex int, sourcePath string, targetPath string,
) {
	if opIndex < 0 || opIndex >= len(b.ops) ||
		b.ops[opIndex].Kind != OpAssign ||
		len(b.ops[opIndex].Outputs) != 1 ||
		b.ops[opIndex].Outputs[0] != targetPath {
		b.setReleaseError("plir: nested Island active move lacks exact assignment")
		return
	}
	source, found := b.releaseBindingForValue(sourcePath)
	if !found || source.TypeName != "island" ||
		!releaseOperationValueMatches(source.ValueID, sourcePath) ||
		b.typeNameForValuePath(targetPath) != "island" {
		b.setReleaseError("plir: nested Island active move lacks staged owner")
		return
	}
	transfer, found := b.terminalReleaseUseForValue(
		sourcePath, ReleaseUseTransfer, source.DescriptorID,
	)
	if !found {
		b.setReleaseError("plir: nested Island active move lacks transfer authority")
		return
	}
	op := b.ops[opIndex]
	birthID := fmt.Sprintf("%s:output:0", op.ID)
	binding := releasecontract.ReleaseBindingV1{
		ID:           fmt.Sprintf("binding:%s:%s", b.fn.Name, birthID),
		FunctionID:   b.fn.Name,
		ValueID:      valueID(ValueLocal, targetPath),
		BirthID:      birthID,
		TypeName:     "island",
		DescriptorID: source.DescriptorID,
	}
	finalized, err := releasecontract.FinalizeReleaseBindingV1(binding, b.releasePool)
	if err != nil {
		b.setReleaseError("plir: nested Island active move result: %v", err)
		return
	}
	if err := b.addCallResultReleaseValues(finalized, targetPath, op); err != nil {
		b.setReleaseError("%v", err)
		return
	}
	if err := b.registerReleaseBinding(finalized, targetPath); err != nil {
		b.setReleaseError("%v", err)
		return
	}
	b.appendReleaseBirth(targetPath, finalized.ID)
	b.ops[opIndex].ReleaseUses = append(
		b.ops[opIndex].ReleaseUses,
		transfer,
		ReleaseUseV1{
			Role: ReleaseUseProduce, BindingID: finalized.ID,
			DescriptorID: finalized.DescriptorID,
			GuardIDs:     releaseDescriptorGuardIDs(b.releasePool, finalized.DescriptorID),
		},
	)
}

func (b *builder) nestedIslandActiveRebindInputV2(
	typeName string, expr frontend.Expr,
) string {
	if direct := b.directIslandEnumActiveRebindInputV13(typeName, expr); direct != "" {
		return direct
	}
	outer := b.types[typeName]
	if outer == nil || outer.Kind != semantics.TypeOptional || outer.SlotCount != 3 {
		return ""
	}
	inner := b.types[outer.ElemType]
	if inner == nil || inner.Kind != semantics.TypeEnum ||
		inner.SlotCount != 2 || len(inner.EnumCases) != 2 {
		return ""
	}
	held, heldOK := inner.CaseMap["held"]
	empty, emptyOK := inner.CaseMap["empty"]
	if !heldOK || !emptyOK || held.Ordinal == empty.Ordinal ||
		len(held.PayloadTypes) != 1 || held.PayloadTypes[0] != "island" ||
		len(empty.PayloadTypes) != 0 {
		return ""
	}
	call, ok := expr.(*frontend.CallExpr)
	if !ok || len(call.Args) != 1 {
		return ""
	}
	variantType, variant, found := plirEnumCaseConstructor(call, b.types)
	if !found || variantType != outer.ElemType ||
		variant.Name != "held" || variant.Ordinal != held.Ordinal {
		return ""
	}
	producer, ok := call.Args[0].(*frontend.CallExpr)
	if !ok || producer.Name != "core.island_new" || len(producer.Args) != 1 {
		return ""
	}
	size, ok := producer.Args[0].(*frontend.NumberExpr)
	value, valid := size.Int32Value()
	if !ok || !valid || value <= 0 {
		return ""
	}
	return fmt.Sprintf("active_sum:enum:%s.held:%d", outer.ElemType, held.Ordinal)
}

func (b *builder) nestedIslandZeroRebindInputV2(
	typeName string, expr frontend.Expr,
) string {
	outer := b.types[typeName]
	if outer == nil || outer.Kind != semantics.TypeOptional ||
		outer.SlotCount != 3 {
		return ""
	}
	inner := b.types[outer.ElemType]
	if inner == nil || inner.Kind != semantics.TypeEnum ||
		inner.SlotCount != 2 || len(inner.EnumCases) != 2 {
		return ""
	}
	if _, none := expr.(*frontend.NoneLitExpr); none {
		return "zero_sum:none"
	}
	if !b.nestedIslandInactiveRHSV2(typeName, expr) {
		return ""
	}
	value := expr.(*frontend.FieldAccessExpr)
	return fmt.Sprintf("zero_sum:enum:%s.empty:%d", value.EnumType, value.EnumOrdinal)
}

func (b *builder) nestedIslandInactiveRHSV2(
	typeName string, expr frontend.Expr,
) bool {
	outer := b.types[typeName]
	if outer == nil || outer.Kind != semantics.TypeOptional ||
		outer.SlotCount != 3 {
		return false
	}
	inner := b.types[outer.ElemType]
	if inner == nil || inner.Kind != semantics.TypeEnum ||
		inner.SlotCount != 2 || len(inner.EnumCases) != 2 {
		return false
	}
	caseInfo, found := inner.CaseMap["empty"]
	if !found || len(caseInfo.PayloadTypes) != 0 {
		return false
	}
	value, ok := expr.(*frontend.FieldAccessExpr)
	return ok && value.EnumType == outer.ElemType &&
		value.Field == "empty" && value.EnumOrdinal == caseInfo.Ordinal
}

// A copied capability shares its original binding. Replacing one view must
// not free the owner's mapping while another view still names it.
func (b *builder) nestedIslandOverwriteOldUniqueV2(
	path string, old releasecontract.ReleaseBindingV1,
) bool {
	if !releaseOperationValueMatches(old.ValueID, path) {
		return false
	}
	for name, id := range b.releaseBindingByValue {
		if id != old.ID || name == path {
			continue
		}
		canonical := false
		for _, value := range valueIDsForPath(path) {
			canonical = canonical || name == value
		}
		if !canonical {
			return false
		}
	}
	return true
}
