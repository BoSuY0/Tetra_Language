package plir

import (
	"fmt"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/semantics"
)

func (b *builder) materializeRawMatchV1(stmt *frontend.MatchStmt) {
	freed, rejected, ok := semantics.CanonicalRawFreeResultMatchV1(stmt)
	if !ok {
		b.setReleaseError("plir: raw match has no resolved exhaustive cases")
		return
	}
	parent := stmt.Value.(*frontend.IdentExpr).Name
	consume, ok := b.terminalReleaseUseForValue(parent, ReleaseUseConsume, "")
	if !ok || b.releaseBindingByID[consume.BindingID].TypeName != "raw.FreeResult" {
		b.setReleaseError("plir: raw match has no live wrapper")
		return
	}
	pattern := stmt.Cases[rejected].Pattern.(*frontend.EnumCasePatternExpr)
	head := b.current
	freedBlock := b.newBlock("raw_freed", stmt.Cases[freed].At, false)
	rejectedBlock := b.newBlock("raw_rejected", stmt.Cases[rejected].At, false)
	b.addEdge(head, freedBlock)
	b.addEdge(head, rejectedBlock)
	outputs := []string{
		valueID(ValueLocal, pattern.Bindings[0]), valueID(ValueLocal, pattern.Bindings[1]),
	}
	b.addOperation(Operation{
		Kind: OpRawMatch, Source: sourceString(stmt.At), Inputs: []string{parent},
		Outputs:     outputs,
		RawMatch:    &RawMatchV1{FreedBlock: freedBlock, RejectedBlock: rejectedBlock},
		ReleaseUses: []ReleaseUseV1{consume},
	})
	opIndex := len(b.ops) - 1
	op := b.ops[opIndex]
	descriptorID := ""
	for _, descriptor := range b.releasePool.Descriptors {
		if semantics.MemoryRawReleaseDescriptorMatchesV1("raw.Allocation", descriptor) {
			descriptorID = descriptor.ID
		}
	}
	binding, err := releasecontract.FinalizeReleaseBindingV1(ReleaseBindingV1{
		ID:         fmt.Sprintf("binding:%s:%s:output:0", b.fn.Name, op.ID),
		FunctionID: b.fn.Name, ValueID: op.Outputs[0], BirthID: op.ID + ":output:0",
		TypeName: "raw.Allocation", DescriptorID: descriptorID,
	}, b.releasePool)
	if err != nil {
		b.setReleaseError("plir: raw match payload binding: %v", err)
		return
	}
	if err := b.addCallResultReleaseValues(binding, pattern.Bindings[0], op); err != nil {
		b.setReleaseError("%v", err)
		return
	}
	b.ops[opIndex].ReleaseUses = append(b.ops[opIndex].ReleaseUses, ReleaseUseV1{
		Role: ReleaseUseProduce, BindingID: binding.ID, DescriptorID: descriptorID,
	})
	base := cloneRawMatchAliasesV1(b.releaseBindingByValue)
	for i, arm := range stmt.Cases {
		b.releaseBindingByValue = cloneRawMatchAliasesV1(base)
		b.current = freedBlock
		if i == rejected {
			b.current = rejectedBlock
			if err := b.registerReleaseBinding(binding, pattern.Bindings[0]); err != nil {
				b.setReleaseError("%v", err)
				return
			}
			b.appendReleaseBirth(pattern.Bindings[0], binding.ID)
		}
		b.walkBlock(arm.Body)
		if !b.blocks[b.blockIndex[b.current]].Exit {
			b.setReleaseError("plir: raw match case is not terminal")
			return
		}
	}
	// The source predicate requires both arms to terminate. No live alias can
	// flow into an enclosing continuation after the terminal match.
	b.releaseBindingByValue = map[string]string{}
}

func cloneRawMatchAliasesV1(source map[string]string) map[string]string {
	result := make(map[string]string, len(source))
	for key, value := range source {
		result[key] = value
	}
	return result
}
