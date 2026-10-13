package plir

import (
	"fmt"

	"tetra_language/compiler/internal/frontend"
)

const optionalRootInitialPayloadV4 = "optional root initial payload generation v4"

// A direct slice birth becomes a guarded optional slot before a loop can
// replace it. Both the entry and every successor generation name that slot.
func (b *builder) walkOptionalPayloadRootLetV4(stmt *frontend.LetStmt) bool {
	descriptor, supported := b.optionalRootSlotDescriptorV2(stmt.Name)
	if !supported || !b.optionalRootNeedsGuardedSlotV2(stmt) {
		return false
	}
	call, direct := stmt.Value.(*frontend.CallExpr)
	if !direct {
		return false
	}
	sig, found := b.funcSigForReleaseCall(call, call.Name)
	if !found || sig.ReturnType != b.types[b.typeNameForValuePath(stmt.Name)].ElemType ||
		sig.ReturnOwnership == "borrow" || sig.ThrowsType != "" {
		return false
	}
	temporary := fmt.Sprintf("%s$overwrite%d", stmt.Name, b.opSeq)
	b.walkExpr(stmt.Value, temporary)
	input := temporary + ".value"
	payload, live := b.releaseBindingForValue(input)
	if !live || payload.TypeName != sig.ReturnType {
		b.setReleaseError("plir: optional initial generation lacks exact payload birth")
		return true
	}
	transfer, found := b.terminalReleaseUseForValue(input, ReleaseUseTransfer, payload.DescriptorID)
	if !found {
		return true
	}
	index := b.recordLocalAssignmentPath(stmt.Name, input, stmt.At)
	b.ops[index].Note = optionalRootInitialPayloadV4
	b.ops[index].ReleaseUses = []ReleaseUseV1{transfer}
	b.produceOptionalRootSlotV2(index, stmt.Name, descriptor)
	b.rememberLocalProofMetadata(stmt.Name, stmt.Value)
	b.defineGuardedViewLocalV3(stmt.Name, "let", sourceString(stmt.At), 0)
	return true
}

// The checked call boundary consumes this exact root and produces the same
// optional type. The ordinary overwrite builder checks the consume, the live
// successor, and token continuity; it must not release the consumed input.
func (b *builder) optionalRootConsumeReturnReplacementV4(
	stmt *frontend.AssignStmt, root string,
) bool {
	call, direct := stmt.Value.(*frontend.CallExpr)
	if !direct {
		return false
	}
	sig, found := b.funcSigForReleaseCall(call, call.Name)
	if !found || sig.ReturnType != b.typeNameForValuePath(root) ||
		sig.ReturnOwnership == "borrow" || sig.ThrowsType != "" || len(call.Args) != 1 ||
		len(sig.ParamTypes) != 1 || sig.ParamTypes[0] != sig.ReturnType ||
		len(sig.ParamOwnership) != 1 || sig.ParamOwnership[0] != "consume" {
		return false
	}
	argument, named := call.Args[0].(*frontend.IdentExpr)
	return named && argument.Name == root
}
