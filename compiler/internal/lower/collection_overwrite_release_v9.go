package lower

import (
	"tetra_language/compiler/internal/allocplan"
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/plir"
	"tetra_language/compiler/internal/semantics"
)

// A checked enum overwrite can retire a collection through its original
// backing binding. The final alias map describes the replacement, so it must
// not rename the old release binding. Preserve the authenticated old plans
// and emit them after RHS evaluation, through the existing collection walk.
func (f *canonicalReleaseFunction) collectionOverwriteDropsV9(
	owner string, pos frontend.Position, drops []allocplan.ReleasePlanV1,
) bool {
	if f == nil || !f.collectionOptionalExplicitV4() || len(drops) == 0 {
		return false
	}
	info := f.types[f.collectionNestedPathTypeV7(owner)]
	if info == nil || info.Kind != semantics.TypeEnum {
		return false
	}
	assignment := false
	for _, raw := range f.sourceBody {
		stmt, direct := raw.(*frontend.AssignStmt)
		if !direct || stmt.At != pos || stmt.CompoundValue != nil || stmt.Op != 0 {
			continue
		}
		path, named := islandLocalPath(stmt.Target)
		assignment = named && path == owner
	}
	if !assignment {
		return false
	}
	for _, drop := range drops {
		binding, bound := f.bindings[drop.BindingID]
		typ := f.types[binding.binding.TypeName]
		operation, found := f.operations[drop.ActionID]
		expected, planned := f.expected[drop.ID]
		_, token := f.tokenLocals[binding.tokenValueID]
		if !bound || !planned || expected.Digest != drop.Digest || !token ||
			binding.storage != canonicalReleaseStorageAllocation || binding.slots != 2 ||
			binding.composite || typ == nil || typ.Kind != semantics.TypeSlice ||
			typ.CollectionValue == nil || typ.CollectionElement == nil ||
			len(typ.CollectionElement.OwnedLeaves) == 0 ||
			typ.CollectionValue.NestedV7 == nil || len(drop.GuardIDs) != 0 ||
			len(drop.Tokens) != 1 || drop.Tokens[0].TokenValueID != binding.tokenValueID ||
			len(drop.DropFlags) != 0 || !found || operation.Kind != plir.OpRelease ||
			operation.Source != releaseSource(pos) ||
			operation.Note != "owned overwrite drops previous value after RHS evaluation" ||
			len(operation.Inputs) != 1 || operation.Inputs[0] != binding.binding.ValueID ||
			len(operation.ReleaseUses) != 1 ||
			operation.ReleaseUses[0].BindingID != drop.BindingID ||
			operation.ReleaseUses[0].DescriptorID != drop.DescriptorID ||
			operation.ReleaseUses[0].Role != plir.ReleaseUseDrop {
			return false
		}
	}
	return true
}
