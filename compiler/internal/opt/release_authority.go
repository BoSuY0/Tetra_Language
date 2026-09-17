package opt

import "tetra_language/compiler/internal/ir"

// These instructions are lifecycle operations even when their machine opcode
// is an ordinary load, store or call. Scalar equivalence alone cannot justify
// deleting, copying or rebinding a release plan.
func hasReleaseAuthority(instr ir.IRInstr) bool {
	return instr.HasReleaseAuthorityV1()
}

func releaseAuthorityLocals(instrs []ir.IRInstr) map[int]bool {
	locals := map[int]bool{}
	for index, instr := range instrs {
		if instr.ReleasePlan.Role == "produce" && instr.HasOwnerToken &&
			(instr.Kind == ir.IRMakeSliceU8 || instr.Kind == ir.IRMakeSliceU16 ||
				instr.Kind == ir.IRMakeSliceI32) && index+2 < len(instrs) &&
			instrs[index+1].Kind == ir.IRStoreLocal && instrs[index+2].Kind == ir.IRStoreLocal &&
			instrs[index+1].Local == instrs[index+2].Local+1 {
			// The allocation birth proof binds both header slots. Inline
			// constructors can reload them immediately while evaluating siblings.
			locals[instrs[index+1].Local] = true
			locals[instrs[index+2].Local] = true
		}
		if instr.Kind == ir.IRDropOwned && hasReleaseAuthority(instr) && index > 0 &&
			instrs[index-1].Kind == ir.IRLoadLocal {
			// The source-bound drop proof names this exact pointer local.
			locals[instrs[index-1].Local] = true
		}
		if instr.HasOwnerToken {
			locals[instr.OwnerTokenLocal] = true
		}
		if instr.HasConsumeOwnerToken {
			locals[instr.ConsumeOwnerTokenLocal] = true
		}
		if hasReleaseAuthority(instr) &&
			(instr.Kind == ir.IRLoadLocal || instr.Kind == ir.IRStoreLocal) {
			locals[instr.Local] = true
		}
	}
	return locals
}
