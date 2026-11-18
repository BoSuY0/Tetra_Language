package plir

import (
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/semantics"
)

// ownedBranchLetTypeV16 admits a branch-born let of an owned allocation slice
// and, for a String, only a match whose arms ownedSliceArmBirthV2 then checks
// as fresh String births. A String catch keeps its own V12 walk.
func ownedBranchLetTypeV16(typeName string, value frontend.Expr) bool {
	if plirOwnedAllocationSliceType(typeName) {
		return true
	}
	_, match := value.(*frontend.MatchExpr)
	return typeName == "str" && match
}

// walkOwnedStringMatchArmV16 births one String match arm into the let target.
// recordCopyCall gives a second copy into the same local its own synthetic
// value, which keeps that site's allocation plan row and copy-loop proof. The
// arm's copy then writes the let target's value, so every arm's binding names
// one owner, as each arm of a []u8 match does with its make.
func (b *builder) walkOwnedStringMatchArmV16(value frontend.Expr, target string) bool {
	if b == nil || target == "" || b.typeNameForValuePath(target) != "str" {
		return false
	}
	return b.walkOwnedStringRebirthV16(value, target)
}

// walkOwnedStringReturnV16 births a later String copy return into the return
// owner. Each return path births the result once, so a second return site
// binds the same owner on its own path, as a second match arm does.
func (b *builder) walkOwnedStringReturnV16(value frontend.Expr) bool {
	if b == nil || !b.fn.ExplicitMemoryRuntimeV2 {
		return false
	}
	if sig, found := b.funcs[b.fn.Name]; !found || sig.ReturnType != "str" {
		return false
	}
	if _, born := b.values[valueID(ValueAllocIntent, "$return")]; !born {
		return false
	}
	return b.walkOwnedStringRebirthV16(value, "$return")
}

// walkOwnedStringRebirthV16 walks one fresh String copy into a target that an
// earlier path already birthed.
func (b *builder) walkOwnedStringRebirthV16(value frontend.Expr, target string) bool {
	call, direct := value.(*frontend.CallExpr)
	if !direct || call == nil || !semantics.OwnedStringMatchArmBirthV16(call) {
		return false
	}
	owner := valueID(ValueAllocIntent, target)
	first, seen := b.values[owner]
	start := len(b.ops)
	b.walkExpr(call, target)
	if b.releaseErr != nil || b.releaseCallOperationIndex(start, target) >= 0 {
		return true
	}
	index := len(b.ops) - 1
	if !seen || index < start || b.ops[index].Kind != OpAllocIntent ||
		len(b.ops[index].Outputs) != 1 || len(b.ops[index].ReleaseUses) != 0 {
		b.setReleaseError("plir: String rebirth of %q lacks one fresh copy", target)
		return true
	}
	name := call.Name
	if resolved, aliased := semantics.ResolveBuiltinAlias(name); aliased {
		name = resolved
	}
	b.ops[index].Outputs[0] = owner
	b.attachCallReleaseLifecycle(index, call, target, name)
	if born, found := b.values[owner]; found {
		// The owner keeps the first site's source, so each site still finds
		// exactly one allocation plan row by builtin and source.
		born.Source = first.Source
		b.values[owner] = born
	}
	return true
}
