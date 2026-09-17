package plir

import (
	"fmt"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/semantics"
)

func (b *builder) materializeRawFreedV1(stmt *frontend.LetStmt) {
	op := b.addOperation(Operation{
		Kind: OpRawFreed, Source: sourceString(stmt.Value.Pos()),
		Outputs: []string{valueID(ValueLocal, stmt.Name)},
	})
	descriptorID := ""
	for _, descriptor := range b.releasePool.Descriptors {
		if semantics.MemoryRawReleaseDescriptorMatchesV1("raw.FreeResult", descriptor) {
			descriptorID = descriptor.ID
		}
	}
	binding, err := releasecontract.FinalizeReleaseBindingV1(ReleaseBindingV1{
		ID:         fmt.Sprintf("binding:%s:%s:output:0", b.fn.Name, op.ID),
		FunctionID: b.fn.Name, ValueID: op.Outputs[0], BirthID: op.ID + ":output:0",
		TypeName: "raw.FreeResult", DescriptorID: descriptorID,
	}, b.releasePool)
	if err != nil {
		b.setReleaseError("plir: inactive raw wrapper binding: %v", err)
		return
	}
	if err := b.addCallResultReleaseValues(binding, stmt.Name, op); err != nil {
		b.setReleaseError("%v", err)
		return
	}
	if err := b.registerReleaseBinding(binding, stmt.Name); err != nil {
		b.setReleaseError("%v", err)
		return
	}
	b.appendReleaseBirth(stmt.Name, binding.ID)
	b.ops[len(b.ops)-1].ReleaseUses = []ReleaseUseV1{{
		Role: ReleaseUseProduce, BindingID: binding.ID, DescriptorID: descriptorID,
	}}
}
