package lower

import (
	"fmt"
	"reflect"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/physicalabi"
)

// Header words are ownership state at a result boundary. Freeze their checked
// evaluation and publication together with the corresponding token events.
// Existing nested witnesses retain their bytes and remain independently checked.
func (l *lowerer) sealInheritedSliceStatementV3(stmt frontend.Stmt, start int) error {
	f := l.canonicalRelease
	if f == nil || !l.inheritedMemoryCallABIV3 || start >= len(l.instrs) {
		return nil
	}
	required := false
	for _, instr := range l.instrs[start:] {
		for _, ref := range []ir.IRReleasePlanRefV1{
			instr.ReleasePlan, instr.ReleaseProducePlan, instr.ReleaseTransferPlan,
		} {
			binding, _, exists := f.bindingForRef(ref)
			if exists && !binding.composite && binding.storage == canonicalReleaseStorageAllocation &&
				(ref.Role == "produce" || ref.Role == "transfer") {
				required = true
			}
		}
	}
	if ret, returning := stmt.(*frontend.ReturnStmt); returning &&
		physicalabi.IsInheritedOwnedAllocationResultV3(l.funcs[f.name], l.types) {
		required = true
		last := l.instrs[len(l.instrs)-1]
		binding, token, exists := f.bindingForRef(last.ReleaseTransferPlan)
		if last.Kind != ir.IRReturn || !exists || binding.composite ||
			binding.storage != canonicalReleaseStorageAllocation || binding.slots != 2 ||
			binding.binding.TypeName != l.returnType || !last.HasOwnerToken ||
			last.OwnerTokenLocal != token {
			return fmt.Errorf("lower: inherited slice result has no exact source transfer")
		}
		if name, named := ret.Value.(*frontend.IdentExpr); named {
			expected := []ir.IRInstr{
				{Kind: ir.IRLoadLocal, Local: binding.local, Pos: ret.Value.Pos()},
				{Kind: ir.IRLoadLocal, Local: binding.local + 1, Pos: ret.Value.Pos()},
			}
			if binding.localName != name.Name || len(l.instrs)-start < len(expected) ||
				!reflect.DeepEqual(l.instrs[start:start+len(expected)], expected) {
				return fmt.Errorf("lower: inherited slice result changed its source headers")
			}
		} else if _, called := ret.Value.(*frontend.CallExpr); !called {
			return fmt.Errorf("lower: inherited slice result needs a named owner or checked producer")
		}
	}
	if !required {
		return nil
	}
	name := fmt.Sprintf("slice-lifecycle:%T:%s", stmt, releaseSource(stmt.Pos()))
	if f.inheritedSliceGroupsV3 == nil {
		f.inheritedSliceGroupsV3 = map[string][]ir.IRInstr{}
	}
	if len(f.inheritedSliceGroupsV3[name]) != 0 {
		return fmt.Errorf("lower: repeated inherited slice lifecycle source")
	}
	for index := start; index < len(l.instrs); index++ {
		instr := &l.instrs[index]
		if !instr.HasReleaseAuthorityV1() && !f.frozenAllocationInstructionV3(*instr) {
			instr.ReleaseInstallSource = name
		}
	}
	f.inheritedSliceGroupsV3[name] = append([]ir.IRInstr(nil), l.instrs[start:]...)
	return nil
}

func (f *canonicalReleaseFunction) frozenAllocationInstructionV3(instr ir.IRInstr) bool {
	contains := func(group []ir.IRInstr) bool {
		for _, frozen := range group {
			if reflect.DeepEqual(frozen, instr) {
				return true
			}
		}
		return false
	}
	for _, groups := range []map[string][]ir.IRInstr{
		f.aggregateOverwriteGroupsV1, f.cleanupGroupsV1, f.inheritedSliceGroupsV3,
	} {
		for _, group := range groups {
			if contains(group) {
				return true
			}
		}
	}
	for _, metadata := range f.callMetadataV1 {
		if contains(metadata.inputs) || contains(metadata.valueInputs) {
			return true
		}
	}
	for _, claim := range f.aggregateClaimsV1 {
		if claim != nil && contains(claim.inputs) {
			return true
		}
	}
	return false
}
