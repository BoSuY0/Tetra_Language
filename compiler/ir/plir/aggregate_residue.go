package plir

import (
	"slices"
	"strings"
	"tetra_language/compiler/frontend/syntax"
	"tetra_language/compiler/sema/semantics"
)

// guardedSumBranchSuccessorV17 proves that every path reaching an if join
// still owns one generation of the same direct enum local. A path that
// overwrote the local holds the overwrite's generation, the others hold the
// incoming one; the overwrite already released the incoming generation on
// its own path. All generations live in the one local slot and share its
// guarded descriptor, so one guarded release at the join's cleanup reads the
// current discriminant and closes whichever generation reached it. The
// release dataflow verifier still checks the binding group on every path.
func (p *cleanupPlanBuilder) guardedSumBranchSuccessorV17(
	incoming cleanupPlanItem, arms []cleanupPlanState,
) bool {
	if strings.Contains(incoming.ownerPath, ".") {
		return p.structLeafBranchSuccessorV18(incoming, arms)
	}
	if len(incoming.guardIDs) == 0 {
		return p.ownedStringRootBranchSuccessorV20(incoming, arms)
	}
	if p == nil || p.builder == nil || !p.builder.fn.CanonicalAggregateReleaseV1 ||
		len(p.loops) != 0 || len(arms) < 2 || incoming.ownerPath == "" ||
		incoming.conditional != nil {
		return false
	}
	base, ok := p.builder.releaseBindingByID[incoming.releaseBindingID]
	if !ok || base.DescriptorID == "" || len(base.DropFlags) != 0 ||
		base.ValueID != valueID(ValueLocal, incoming.ownerPath) ||
		!guardedSumLocalTypeV17(base.TypeName, p.builder.types) {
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
		if matches != 1 || match.kind != incoming.kind || match.conditional != nil ||
			match.releaseDescriptorID != incoming.releaseDescriptorID ||
			!slices.Equal(match.guardIDs, incoming.guardIDs) {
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

// guardedSumLocalTypeV17 reports a user enum whose cases carry owned leaves.
func guardedSumLocalTypeV17(name string, types map[string]*semantics.TypeInfo) bool {
	info := types[name]
	return info != nil && info.Kind == semantics.TypeEnum
}

// sumOverwriteNoLeafNoteV18 names the refusal for a sum overwrite whose RHS
// moved no release leaf and is not a checked zero-owner value. The overwrite
// would otherwise return with no operation for the new value.
const sumOverwriteNoLeafNoteV18 = "plir: sum overwrite of %q matched no release leaf"

// sumOverwriteRootLeftLiveNoteV18 names the refusal for a sum overwrite that
// would leave the previous root generation live beside the new value.
const sumOverwriteRootLeftLiveNoteV18 = "plir: sum overwrite of %q left its previous root live"

// dropSumLocalCallRootV18 releases the previous generation of a direct enum
// local that a call bound as one root, as in `var o: Tri = make(1)` followed
// by `o = Tri.bytes(fill())`. The leaf walk only sees payload leaves, so the
// root generation would otherwise stay live. The drop runs after the RHS, as
// every owned overwrite does, and only when no payload leaf of the local is
// bound beside the root, so exactly one generation is closed.
func (b *builder) dropSumLocalCallRootV18(stmt *frontend.AssignStmt, target string) bool {
	if b == nil || stmt == nil || target == "" || strings.Contains(target, ".") ||
		!b.fn.CanonicalAggregateReleaseV1 {
		return false
	}
	old, live := b.releaseBindingForValue(target)
	if !live || old.ValueID != valueID(ValueLocal, target) || len(old.DropFlags) != 0 ||
		old.TypeName != b.typeNameForValuePath(target) || b.sumLeafBoundV18(target) {
		return false
	}
	use, ok := b.terminalReleaseUseForValue(target, ReleaseUseDrop, old.DescriptorID)
	if !ok {
		return false
	}
	b.addOperation(Operation{
		Kind: OpRelease, Source: sourceString(stmt.At), Inputs: []string{old.ValueID},
		Note:        "owned overwrite drops previous value after RHS evaluation",
		ReleaseUses: []ReleaseUseV1{use},
	})
	delete(b.releaseBindingByValue, target)
	delete(b.releaseBindingByValue, old.ValueID)
	return true
}

// sumLeafBoundV18 reports whether any value below root still names a live
// release binding.
func (b *builder) sumLeafBoundV18(root string) bool {
	for name, id := range b.releaseBindingByValue {
		if id == "" {
			continue
		}
		if prefix, path, found := strings.Cut(name, ":"); found && guardedSumValueKindV14(prefix) {
			name = path
		}
		if strings.HasPrefix(name, root+".") {
			return true
		}
	}
	return false
}

// sumOverwriteZeroToZeroNoteV18 marks the root rebind of a sum overwrite
// whose previous and new values both carry no owner, as a second
// `value = Wrapped.empty`. Like the V14 rebind it mints no release authority;
// it names the checked assignment the overwrite would otherwise leave out.
const sumOverwriteZeroToZeroNoteV18 = "sum overwrite checked zero-owner to zero-owner rebind"

// finishSumOverwriteNoLeafV18 closes a sum overwrite whose RHS moved no
// release leaf. When the RHS is a payload-less case or none and no generation
// of the target or the RHS is still bound, it records one checked zero-owner
// root rebind: the V14 rebind after a released previous value, else the
// zero-to-zero rebind. Otherwise it refuses with a stable diagnostic. It never
// returns with no operation for the new value.
func (b *builder) finishSumOverwriteNoLeafV18(
	stmt *frontend.AssignStmt, target string, temporary string, oldDropped bool,
) {
	if _, live := b.releaseBindingForValue(target); live {
		b.setReleaseError(sumOverwriteRootLeftLiveNoteV18, target)
		return
	}
	if !b.sumOverwriteZeroOwnerRHSV18(stmt.Value, target, temporary) {
		b.setReleaseError(sumOverwriteNoLeafNoteV18, target)
		return
	}
	if oldDropped {
		b.recordGuardedSumZeroOwnerRebindV14(stmt, target, temporary)
		return
	}
	b.addOperation(Operation{
		Kind: OpAssign, Source: sourceString(stmt.At),
		Inputs: []string{temporary}, Outputs: []string{target},
		Note: sumOverwriteZeroToZeroNoteV18,
	})
}

// sumOverwriteZeroOwnerRHSV18 reports a checked RHS that carries no owner:
// none for an optional target, or a payload-less case of the target's own
// enum. The RHS walk must have bound nothing under the temporary.
func (b *builder) sumOverwriteZeroOwnerRHSV18(
	value frontend.Expr, target string, temporary string,
) bool {
	if b == nil || value == nil {
		return false
	}
	if _, born := b.releaseBindingForValue(temporary); born || b.sumLeafBoundV18(temporary) ||
		b.sumLeafBoundV18(target) {
		return false
	}
	typeName := b.typeNameForValuePath(target)
	info := b.types[typeName]
	if info == nil {
		return false
	}
	switch rhs := value.(type) {
	case *frontend.NoneLitExpr:
		return info.Kind == semantics.TypeOptional
	case *frontend.FieldAccessExpr:
		if info.Kind != semantics.TypeEnum || rhs.EnumType != typeName {
			return false
		}
		caseInfo, found := info.CaseMap[rhs.Field]
		return found && len(caseInfo.PayloadTypes) == 0
	}
	return false
}

// structLeafBranchSuccessorV18 extends guardedSumBranchSuccessorV17 to a
// dotted owner: one owned slice leaf of a direct struct local, as in
// `var b: Box = Box(data: fill())` with `b = Box(data: fill2())` on one arm.
// Every reaching arm must still hold one generation of the same leaf with the
// same type and descriptor. All generations live in the one field slot of the
// local, so one release at the join's cleanup closes whichever reached it.
// The release dataflow verifier still checks the binding group on every path.
func (p *cleanupPlanBuilder) structLeafBranchSuccessorV18(
	incoming cleanupPlanItem, arms []cleanupPlanState,
) bool {
	if p == nil || p.builder == nil || !p.builder.fn.CanonicalAggregateReleaseV1 ||
		len(p.loops) != 0 || len(arms) < 2 || incoming.conditional != nil ||
		len(incoming.guardIDs) != 0 || !p.builder.structLeafOwnerPathV18(incoming.ownerPath) {
		return false
	}
	base, ok := p.builder.releaseBindingByID[incoming.releaseBindingID]
	if !ok || base.DescriptorID == "" || len(base.DropFlags) != 0 ||
		base.ValueID != valueID(ValueLocal, incoming.ownerPath) ||
		!plirOwnedAllocationSliceType(base.TypeName) ||
		base.TypeName != p.builder.typeNameForValuePath(incoming.ownerPath) {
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
		if matches != 1 || match.kind != incoming.kind || match.conditional != nil ||
			match.releaseDescriptorID != incoming.releaseDescriptorID ||
			!slices.Equal(match.guardIDs, incoming.guardIDs) {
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

// structLeafOwnerPathV18 reports a dotted path whose root is a direct local
// and whose every prefix names a struct, so the path is one field slot.
func (b *builder) structLeafOwnerPathV18(path string) bool {
	root, _, dotted := strings.Cut(path, ".")
	if b == nil || !dotted || root == "" || strings.Contains(path, "$") {
		return false
	}
	if _, local := b.fn.Locals[root]; !local {
		return false
	}
	parts := strings.Split(path, ".")
	for index := 1; index < len(parts); index++ {
		info := b.types[b.typeNameForValuePath(strings.Join(parts[:index], "."))]
		if parts[index] == "" || info == nil || info.Kind != semantics.TypeStruct {
			return false
		}
	}
	return true
}

// ownedStringRootBranchSuccessorV20 proves that every path reaching a branch
// join still owns one generation of the same direct owned String local. A path
// that reassigned the String holds the copy it made and released the incoming
// generation on its own edge; a path that left it alone holds the incoming
// generation. All generations share the one local slot and its leaf String
// descriptor, so one owned_value release at the join reads that slot and frees
// whichever generation reached it. ownedStringCleanupGenerationV7 rewrites the
// kept owner to the slot's current generation, and the release dataflow
// verifier still checks the String binding group on every path.
//
// A root String is the String analogue of structLeafBranchSuccessorV18: no
// guard tokens, no dotted field path, and a single-token leaf descriptor rather
// than an owned slice. An arm that moved the String out holds no owner for it
// and fails the agreement, so no release is kept for a path that already gave
// the String away.
func (p *cleanupPlanBuilder) ownedStringRootBranchSuccessorV20(
	incoming cleanupPlanItem, arms []cleanupPlanState,
) bool {
	if p == nil || p.builder == nil || !p.builder.fn.CanonicalAggregateReleaseV1 ||
		!p.builder.fn.ExplicitMemoryRuntimeV2 || len(p.loops) != 0 || len(arms) < 2 ||
		incoming.ownerPath == "" || incoming.conditional != nil ||
		len(incoming.guardIDs) != 0 || incoming.kind != cleanupKindOwnedValue ||
		!p.builder.ownedStringRootOwnerPathV20(incoming.ownerPath) {
		return false
	}
	base, ok := p.builder.releaseBindingByID[incoming.releaseBindingID]
	if !ok || !ownedStringLeafBindingV20(base) ||
		releaseDataflowValuePathV1(base.ValueID) != incoming.ownerPath {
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
		if matches != 1 || match.kind != incoming.kind || match.conditional != nil ||
			match.releaseDescriptorID != incoming.releaseDescriptorID ||
			!slices.Equal(match.guardIDs, incoming.guardIDs) {
			return false
		}
		binding, found := p.builder.releaseBindingByID[match.releaseBindingID]
		if !found || !ownedStringLeafBindingV20(binding) ||
			binding.DescriptorID != base.DescriptorID ||
			releaseDataflowValuePathV1(binding.ValueID) != incoming.ownerPath {
			return false
		}
		changed = changed || binding.ID != base.ID
	}
	return changed
}

// ownedStringRootOwnerPathV20 reports a direct, undotted local name.
func (b *builder) ownedStringRootOwnerPathV20(path string) bool {
	if b == nil || path == "" || strings.ContainsAny(path, ".$") {
		return false
	}
	_, local := b.fn.Locals[path]
	return local
}

// ownedStringLeafBindingV20 reports a single-token owned String binding with no
// retained drop flags: one String allocation held whole in one slot.
func ownedStringLeafBindingV20(binding ReleaseBindingV1) bool {
	return binding.TypeName == "str" && binding.DescriptorID != "" &&
		len(binding.Tokens) == 1 && len(binding.DropFlags) == 0
}
