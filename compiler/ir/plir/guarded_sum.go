package plir

import (
	"strings"
	"tetra_language/compiler/frontend/syntax"
	"tetra_language/compiler/ir/releasecontract"
	"tetra_language/compiler/sema/semantics"
)

// guardedSumZeroOwnerRebindNoteV14 marks the root rebind after a guarded sum
// local released every owned leaf of its old case and its new case owns none.
const guardedSumZeroOwnerRebindNoteV14 = "guarded sum checked zero-owner root rebind"

// recordGuardedSumZeroOwnerRebindV14 records that the root now holds a
// payload-less case. The old leaves stay released and no owner is minted.
// The release verifier retires aliases of the old leaves at this assignment,
// so a later tag test of the root is not a read of released storage, while a
// read through a binder bound before the overwrite stays a use after release.
func (b *builder) recordGuardedSumZeroOwnerRebindV14(
	stmt *frontend.AssignStmt,
	target string,
	temporary string,
) {
	b.addOperation(Operation{
		Kind: OpAssign, Source: sourceString(stmt.At),
		Inputs: []string{temporary}, Outputs: []string{target},
		Note: guardedSumZeroOwnerRebindNoteV14,
	})
}

// inoutGuardedEnumLeafAliasedV14 reports whether a name outside the lent
// root, such as a match binder or a let view of the payload, still holds the
// lent leaf's binding. The callee releases that leaf, so such a view would be
// read after release once the call returns; the lend keeps its refusal.
func (b *builder) inoutGuardedEnumLeafAliasedV14(root, bindingID string) bool {
	for name, id := range b.releaseBindingByValue {
		if prefix, path, found := strings.Cut(name, ":"); found && guardedSumValueKindV14(prefix) {
			name = path
		}
		if id == bindingID && name != root && !strings.HasPrefix(name, root+".") {
			return true
		}
	}
	return false
}

func guardedSumValueKindV14(prefix string) bool {
	switch ValueKind(prefix) {
	case ValueView, ValueAllocIntent, ValueLocal, ValueParam:
		return true
	}
	return false
}

// guardedStructMatchConsumeV15 reports the match form of a proved v13
// guarded struct consume callee. Its control flow is one closed match whose
// arms each return; the checker proved that every arm keeps the consumed
// struct whole, so the release dataflow verifier decides its lifecycle.
func (b *builder) guardedStructMatchConsumeV15() bool {
	if b == nil || b.fn.Decl == nil || len(b.fn.Decl.Body) != 1 {
		return false
	}
	if _, matched := b.fn.Decl.Body[0].(*frontend.MatchStmt); !matched {
		return false
	}
	_, proved := semantics.GuardedStructConsumeCalleeV13(b.fn, b.funcs[b.fn.Name], b.types)
	return proved
}

// guardedStructSumDescriptorV15 admits a struct root to the guarded release
// group rule when its guards come only from direct sum children. The struct
// drop runs each child's own descriptor, and a sum child's discriminant, not
// the static path, decides which of its payload leaves runs, exactly as for
// a whole enum root. The struct itself carries no guard.
func guardedStructSumDescriptorV15(
	descriptor releasecontract.ReleaseDescriptorV1,
	descriptors map[string]releasecontract.ReleaseDescriptorV1,
) bool {
	if descriptor.Action.Kind != releasecontract.ReleaseActionChildren ||
		descriptor.Layout.Kind != releasecontract.ReleaseLayoutStruct ||
		len(descriptor.Guards) != 0 {
		return false
	}
	sums := 0
	for _, child := range descriptor.Children {
		if len(child.Guards) != 0 || child.Repeat != nil || child.TypeParamIndex != nil {
			return false
		}
		nested, found := descriptors[child.DescriptorID]
		if !found {
			return false
		}
		switch nested.Layout.Kind {
		case releasecontract.ReleaseLayoutEnum:
			if nested.Action.Kind != releasecontract.ReleaseActionChildren {
				return false
			}
			sums++
		default:
			if len(descriptorScopedReleaseGuardIDs(child.DescriptorID, descriptors)) != 0 {
				return false
			}
		}
	}
	return sums != 0
}

// guardedSumStructFieldTargetV16 reports a direct field of an explicit-v2
// local whose struct type holds guarded heap enum fields, when that field is
// one of the guarded enums. Its leaves are tracked under the field path, so
// the sum overwrite releases the old case's leaves under the field's own tag
// and installs the new case's leaves under the same paths.
func (b *builder) guardedSumStructFieldTargetV16(target string) bool {
	if b == nil || !b.fn.ExplicitMemoryRuntimeV2 {
		return false
	}
	root, field, dotted := strings.Cut(target, ".")
	if !dotted || root == "" || field == "" || strings.Contains(field, ".") {
		return false
	}
	local, found := b.fn.Locals[root]
	v15 := found && !semantics.GuardedSumStructV16(local.TypeName, b.types) &&
		semantics.AggregateOverwriteStructV15(local.TypeName, b.types)
	if !found || !semantics.GuardedSumStructV16(local.TypeName, b.types) && !v15 {
		return false
	}
	for _, param := range b.fn.Decl.Params {
		if param.Name == root {
			return false
		}
	}
	info := b.types[local.TypeName]
	fieldInfo, known := info.FieldMap[field]
	return known && (semantics.GuardedOwnedSliceEnumV13(fieldInfo.TypeName, b.types) ||
		semantics.GuardedStructPayloadEnumV14(fieldInfo.TypeName, b.types) ||
		v15 && semantics.AggregateOverwriteEnumV15(fieldInfo.TypeName, b.types))
}
