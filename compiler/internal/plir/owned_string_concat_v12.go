package plir

import (
	"fmt"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/semantics"
)

const ownedStringConcatBuiltinV12 = "string_concat_v12"

// walkOwnedStringConcatV12 materializes the checked concatenation as one
// allocation intent. Its operands are borrowed reads; the result has its own
// release binding and does not transfer either input binding.
func (b *builder) walkOwnedStringConcatV12(
	expr *frontend.BinaryExpr,
	targetName string,
) bool {
	if b == nil || expr == nil || targetName == "" ||
		!b.fn.ExplicitMemoryRuntimeV2 || !b.fn.StringConcatExprsV12[expr] {
		return false
	}
	b.walkExpr(expr.Left, "")
	b.walkExpr(expr.Right, "")
	output := valueID(ValueAllocIntent, targetName)
	site := targetName
	if _, duplicate := b.values[output]; duplicate {
		if targetName != "$return" {
			b.setReleaseError("plir: duplicate String concatenation target %q", targetName)
			return true
		}
		// Each return path births its own result. Like a second copy site, a
		// later return concatenation keeps its own allocation value, and its
		// operation births the return owner on this path.
		site = fmt.Sprintf("concat_%d_%d", expr.At.Line, expr.At.Col)
	}
	owner := output
	output = valueID(ValueAllocIntent, site)
	first := b.values[owner]
	value := Value{
		ID:     output,
		Kind:   ValueAllocIntent,
		Type:   "str",
		Source: sourceString(expr.At),
		Region: "allocation:" + site,
		Alloc: &AllocIntent{
			ElementType:         "u8",
			ElementSize:         1,
			LengthExpr:          exprPath(expr.Left) + ".len+" + exprPath(expr.Right) + ".len",
			ZeroGuardStatus:     "valid_empty_no_allocator",
			NegativeGuardStatus: "reject_before_allocation",
			OverflowGuardStatus: "reject_before_allocation",
			Builtin:             ownedStringConcatBuiltinV12,
			Source:              sourceString(expr.At),
		},
		Provenance: Provenance{Kind: ProvenanceAllocation, Root: site},
		Lifetime:   Lifetime{Birth: sourceString(expr.At), Owner: site},
		Borrow:     BorrowNone,
		Mutable:    true,
		Escape:     EscapeConservative,
	}
	b.addValue(value)
	opIndex := len(b.ops)
	b.addOperation(Operation{
		Kind:    OpAllocIntent,
		Source:  sourceString(expr.At),
		Inputs:  []string{exprPath(expr.Left), exprPath(expr.Right)},
		Outputs: []string{owner},
		Note:    "owned String concatenation creates independent storage",
	})
	b.addFact(Fact{Kind: FactOwned, ValueID: output, Reason: "concatenation result owns storage"})
	b.addFact(Fact{
		Kind:    FactProvenanceKnown,
		ValueID: output,
		Reason:  "concatenation creates new allocation provenance",
	})
	b.addFact(Fact{
		Kind:    FactLenStable,
		ValueID: output,
		Reason:  "concatenation result metadata belongs to its allocation",
	})
	b.addFact(Fact{Kind: FactRegionAlive, ValueID: output, Region: value.Region})

	descriptorID, err := semantics.OwnedAllocationDescriptorIDV1("str")
	if err != nil {
		b.setReleaseError("plir: String concatenation descriptor: %v", err)
		return true
	}
	birthID := fmt.Sprintf("%s:output:0", b.ops[opIndex].ID)
	binding := releasecontract.ReleaseBindingV1{
		ID:           fmt.Sprintf("binding:%s:%s", b.fn.Name, birthID),
		FunctionID:   b.fn.Name,
		ValueID:      owner,
		BirthID:      birthID,
		TypeName:     "str",
		DescriptorID: descriptorID,
		Tokens: releaseAllocationIntentTokenBindings(
			b.releasePool,
			descriptorID,
			"owner-token:"+birthID,
			owner,
		),
		DropFlags: releaseAlwaysSetDropFlags(b.releasePool, descriptorID),
	}
	finalized, err := releasecontract.FinalizeReleaseBindingV1(binding, b.releasePool)
	if err == nil {
		err = b.addCallResultReleaseValues(finalized, targetName, b.ops[opIndex])
	}
	if born, found := b.values[owner]; found && site != targetName {
		// The return owner keeps the first site's source, so each site still
		// finds exactly one allocation plan row by builtin and source.
		born.Source = first.Source
		b.values[owner] = born
	}
	if err == nil {
		err = b.registerReleaseBinding(finalized, targetName)
	}
	if err != nil {
		b.setReleaseError("plir: String concatenation release binding: %v", err)
		return true
	}
	b.appendReleaseBirth(targetName, finalized.ID)
	b.ops[opIndex].ReleaseUses = append(b.ops[opIndex].ReleaseUses, ReleaseUseV1{
		Role:         ReleaseUseProduce,
		BindingID:    finalized.ID,
		DescriptorID: finalized.DescriptorID,
	})
	return true
}

// ownedStringConcatStoresTargetV16 reports whether a let initializer is a
// checked String concatenation, which walkOwnedStringConcatV12 births
// directly into the let target. A separate local assignment would be a
// second, unbound definition of the same owner.
func (b *builder) ownedStringConcatStoresTargetV16(expr frontend.Expr) bool {
	concat, ok := expr.(*frontend.BinaryExpr)
	return ok && b != nil && b.fn.ExplicitMemoryRuntimeV2 && b.fn.StringConcatExprsV12[concat]
}
