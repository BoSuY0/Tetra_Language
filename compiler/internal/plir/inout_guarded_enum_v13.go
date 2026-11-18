package plir

import (
	"strings"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/semantics"
)

// guardedStructArgumentClaimsV13 hands over the leaf claims of a struct with
// a guarded enum field when a caller frame consumes it. Such a struct has no
// root binding: its construction moved each live leaf in as its own binding.
// The claim is exact only when every leaf is live at its own path with its
// own leaf descriptor, and no ancestor of a leaf holds a wider binding that
// the leaves would duplicate. An inactive enum case has no birth to hand
// over, so such a struct keeps its refusal. The callee receives the whole
// guarded descriptor, as for a consumed sum.
func (b *builder) guardedStructArgumentClaimsV13(
	root, typeName, descriptorID string,
) ([]aggregateParamReleaseClaimV1, bool) {
	if b == nil || !b.fn.ExplicitMemoryRuntimeV2 || !b.fn.CanonicalAggregateReleaseV1 ||
		b.frameIsReleaseQuarantinedV1() || root == "" || strings.Contains(root, ".") {
		return nil, false
	}
	if info := b.types[typeName]; info == nil || info.Kind != semantics.TypeStruct {
		return nil, false
	}
	if _, bound := b.releaseBindingForValue(root); bound {
		return nil, false
	}
	leaves, supported := semantics.OwnedReleaseGuardedLeavesV2(typeName, b.types)
	if !supported || len(leaves) == 0 {
		return nil, false
	}
	// The callee's inherited tokens follow the descriptor's leaf order, so
	// the claims are placed in that order and every leaf must be live.
	order := releaseAllocationLeafPaths(b.releasePool, descriptorID)
	if len(order) != len(leaves) {
		return nil, false
	}
	claims := make([]aggregateParamReleaseClaimV1, len(order))
	placed := make([]bool, len(order))
	guarded := false
	for _, leaf := range leaves {
		if leaf.TypeName == "island" || !plirOwnedAllocationSliceType(leaf.TypeName) ||
			b.guardedStructAncestorBoundV13(root, leaf.Path) {
			return nil, false
		}
		guarded = guarded || len(leaf.Guards) != 0
		path := root + "." + leaf.Path
		binding, live := b.releaseBindingForValue(path)
		releasePath, exact := b.checkedSumReleasePathV3(descriptorID, leaf.Path)
		if !live || !exact {
			return nil, false
		}
		leafDescriptor := b.releaseDescriptorLeafIDV1(descriptorID, releasePath)
		if leafDescriptor == "" || binding.DescriptorID != leafDescriptor {
			return nil, false
		}
		slot := -1
		for index, candidate := range order {
			if candidate == releasePath {
				slot = index
			}
		}
		if slot < 0 || placed[slot] {
			return nil, false
		}
		placed[slot] = true
		claims[slot] = aggregateParamReleaseClaimV1{
			path, leaf.TypeName, leafDescriptor, ":" + leaf.Path,
		}
	}
	if !guarded {
		return nil, false
	}
	return claims, true
}

func (b *builder) guardedStructAncestorBoundV13(root, leafPath string) bool {
	parts := strings.Split(leafPath, ".")
	prefix := root
	for _, part := range parts[:len(parts)-1] {
		prefix += "." + part
		if _, bound := b.releaseBindingForValue(prefix); bound {
			return true
		}
	}
	return false
}

// inoutGuardedEnumWritebackV13 admits a fresh replacement of an inout
// guarded heap enum when the checker proved the callee's exact writeback
// shape and bound the enum's own release root to that parameter.
func (b *builder) inoutGuardedEnumWritebackV13(index int) bool {
	if b == nil || !b.fn.ExplicitMemoryRuntimeV2 || b.fn.ThrowsType != "" {
		return false
	}
	proved, exact := semantics.CheckedInoutGuardedEnumWritebackV13(b.fn, b.funcs, b.types)
	sig := b.funcs[b.fn.Name]
	return exact && proved == index && index < len(sig.ParamReleaseDescriptors) &&
		sig.ParamReleaseDescriptors[index] != nil
}

// inoutGuardedEnumCallerLeavesV13 lends the leaves of a guarded heap enum to
// a v13 inout writeback callee. Only that proof lets a callee overwrite such
// an enum, and it writes back the one case that holds every owner. The
// callee's summary must say exactly that: each owner leaf is fresh or kept.
// The caller must hold every owner leaf live, in descriptor order, so each
// lent leaf is replaced at its own path; anything else keeps the refusal.
func (b *builder) inoutGuardedEnumCallerLeavesV13(
	root string, sig semantics.FuncSig, index int,
) ([]aggregateReleaseLeafV1, bool) {
	if b == nil || !b.fn.ExplicitMemoryRuntimeV2 || !b.fn.CanonicalAggregateReleaseV1 ||
		b.frameIsReleaseQuarantinedV1() || root == "" || strings.Contains(root, ".") ||
		sig.ThrowsType != "" || sig.Async || index >= len(sig.ParamTypes) ||
		index >= len(sig.ParamReleaseDescriptors) {
		return nil, false
	}
	typeName, ref := sig.ParamTypes[index], sig.ParamReleaseDescriptors[index]
	if ref == nil || ref.Kind != releasecontract.DescriptorRefConcrete ||
		!semantics.GuardedOwnedSliceEnumV13(typeName, b.types) &&
			!semantics.GuardedStructPayloadEnumV14(typeName, b.types) {
		return nil, false
	}
	if _, bound := b.releaseBindingForValue(root); bound {
		return nil, false
	}
	guarded, supported := semantics.OwnedReleaseGuardedLeavesV2(typeName, b.types)
	summary := sig.InoutSliceOwnerSummary[index]
	order := releaseAllocationLeafPaths(b.releasePool, ref.DescriptorID)
	if !supported || len(guarded) == 0 || len(summary) != len(guarded) ||
		len(order) != len(guarded) {
		return nil, false
	}
	leaves := make([]aggregateReleaseLeafV1, len(order))
	placed := make([]bool, len(order))
	for _, leaf := range guarded {
		if !inoutGuardedEnumSummaryLeafV13(summary[leaf.ResourcePath], index, leaf.ResourcePath) {
			return nil, false
		}
		binding, live := b.releaseBindingForValue(root + "." + leaf.Path)
		releasePath, exact := b.checkedSumReleasePathV3(ref.DescriptorID, leaf.Path)
		if !live || !exact {
			return nil, false
		}
		descriptor := b.releaseDescriptorLeafIDV1(ref.DescriptorID, releasePath)
		if descriptor == "" || binding.DescriptorID != descriptor ||
			binding.TypeName != leaf.TypeName ||
			b.inoutGuardedEnumLeafAliasedV14(root, binding.ID) {
			return nil, false
		}
		slot := -1
		for position, candidate := range order {
			if candidate == releasePath {
				slot = position
			}
		}
		if slot < 0 || placed[slot] {
			return nil, false
		}
		placed[slot] = true
		leaves[slot] = aggregateReleaseLeafV1{leaf.Path, leaf.TypeName, descriptor}
	}
	return leaves, true
}

// inoutGuardedEnumSummaryLeafV13 accepts a writeback leaf that is either a
// fresh birth or the parameter's own leaf at the same path.
func inoutGuardedEnumSummaryLeafV13(
	sources []semantics.ResourceProvenance, index int, path string,
) bool {
	fresh := false
	for _, source := range sources {
		switch {
		case source.ParamIndex == semantics.SummaryParamNone:
			fresh = true
		case source.ParamIndex == index && source.ParamPath == path:
		default:
			return false
		}
	}
	return fresh
}

// dropInoutGuardedEnumRootV13 releases the lent enum of a proved v13 inout
// writeback callee before its fresh replacement is installed. The incoming
// value enters as one tag-guarded root binding, while the replacement case
// builds only leaf bindings, so the root has no successor and must drop here.
// Without the drop the return would write back both generations.
func (b *builder) dropInoutGuardedEnumRootV13(stmt *frontend.AssignStmt, target string) bool {
	if b == nil || b.fn.Decl == nil || target == "" || strings.Contains(target, ".") {
		return false
	}
	for index, param := range b.fn.Decl.Params {
		if param.Name != target || !b.inoutGuardedEnumWritebackV13(index) {
			continue
		}
		old, live := b.releaseBindingForValue(target)
		if !live {
			return false
		}
		use, ok := b.terminalReleaseUseForValue(target, ReleaseUseDrop, old.DescriptorID)
		if !ok {
			return false
		}
		b.addOperation(Operation{
			Kind: OpRelease, Source: sourceString(stmt.At), Inputs: []string{old.ValueID},
			Note:        "inout guarded enum overwrite drops the lent value after RHS evaluation",
			ReleaseUses: []ReleaseUseV1{use},
		})
		delete(b.releaseBindingByValue, target)
		return true
	}
	return false
}
