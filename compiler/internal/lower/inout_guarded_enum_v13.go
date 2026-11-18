package lower

import (
	"strings"

	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/semantics"
)

// A consumed struct with a guarded enum field enters as one composite
// binding: one token lane per possible owner leaf. The guarded lanes are
// released by the enum tag, the unguarded lanes always. Only a callee the
// checker proved for this exact transfer may hold one.
func checkedGuardedStructConsumeEntryV13(
	checked semantics.CheckedFunc, binding releasecontract.ReleaseBindingV1,
	descriptor releasecontract.ReleaseDescriptorV1, source *semantics.CheckedProgram,
) bool {
	if source == nil || !checked.ExplicitMemoryRuntimeV2 || checked.Decl == nil ||
		checked.Async || checked.ThrowsType != "" || len(binding.DropFlags) != 0 ||
		binding.FunctionID != checked.Name || binding.DescriptorID != descriptor.ID ||
		descriptor.Action.Kind != releasecontract.ReleaseActionChildren ||
		descriptor.Layout.Kind != releasecontract.ReleaseLayoutStruct {
		return false
	}
	sig := source.FuncSigs[checked.Name]
	index, proved := semantics.GuardedStructConsumeCalleeV13(checked, sig, source.Types)
	if !proved || index >= len(checked.Decl.Params) || index >= len(sig.ParamTypes) ||
		index >= len(sig.ParamReleaseDescriptors) {
		return false
	}
	param := checked.Decl.Params[index]
	ref := sig.ParamReleaseDescriptors[index]
	if binding.ValueID != "param:"+param.Name || binding.BirthID != "entry:param:"+param.Name ||
		sig.ParamTypes[index] != binding.TypeName || ref == nil ||
		ref.Kind != releasecontract.DescriptorRefConcrete ||
		ref.DescriptorID != binding.DescriptorID {
		return false
	}
	leaves, supported := semantics.OwnedReleaseGuardedLeavesV2(binding.TypeName, source.Types)
	if !supported || len(leaves) == 0 || len(leaves) != len(binding.Tokens) {
		return false
	}
	paths := map[string]bool{}
	for _, token := range binding.Tokens {
		path := strings.ReplaceAll(token.LeafPath, "/", ".")
		if paths[path] || path == "" {
			return false
		}
		paths[path] = true
	}
	guarded := false
	for _, leaf := range leaves {
		if !canonicalOwnedAllocationStorageType(leaf.TypeName) || !paths[leaf.Path] {
			return false
		}
		guarded = guarded || len(leaf.Guards) != 0
	}
	return guarded
}

// registerGuardedStructMovedEnumTokensV13 names the token of each enum leaf
// that a proved v13 caller moved into a struct field. The struct literal
// moves the enum local, but its leaf binding keeps the enum local's name, so
// the consume call would otherwise find only the struct's own slice fields.
// The field's tracker slot is created up front under both its tracker path
// and its release path. The literal's move copies the enum local's leaf
// token into that one slot, so the consume lane reads the moved token.
func (f *canonicalReleaseFunction) registerGuardedStructMovedEnumTokensV13(l *lowerer) {
	if f == nil || l == nil || l.islandSliceOwnerTokens == nil ||
		!semantics.EnumFieldTransferCallerV13(f.sourceCheckedProgramV1, f.name) {
		return
	}
	var checked *semantics.CheckedFunc
	for index := range f.sourceCheckedProgramV1.Funcs {
		if f.sourceCheckedProgramV1.Funcs[index].Name == f.name {
			checked = &f.sourceCheckedProgramV1.Funcs[index]
		}
	}
	if checked == nil || checked.Decl == nil {
		return
	}
	for _, stmt := range checked.Decl.Body {
		let, local := stmt.(*frontend.LetStmt)
		if !local {
			continue
		}
		literal, isLiteral := let.Value.(*frontend.StructLitExpr)
		if !isLiteral {
			continue
		}
		info := f.types[checked.Locals[let.Name].TypeName]
		if info == nil || info.Kind != semantics.TypeStruct {
			continue
		}
		for _, init := range literal.Fields {
			source, named := init.Value.(*frontend.IdentExpr)
			field, found := info.FieldMap[init.Name]
			if !named || !found {
				continue
			}
			leaves, supported := semantics.OwnedReleaseGuardedLeavesV2(field.TypeName, f.types)
			if !supported {
				continue
			}
			for _, leaf := range leaves {
				if len(leaf.Guards) == 0 {
					continue
				}
				owner := source.Name + "." + leaf.Path
				if _, exact := f.movedEnumLeafTokenV13(owner, leaf.TypeName); !exact ||
					leaf.ResourcePath == "" {
					continue
				}
				prefix := let.Name + "." + init.Name + "."
				resource, release := prefix+leaf.ResourcePath, prefix+leaf.Path
				if _, taken := l.islandSliceOwnerTokens[resource]; taken {
					continue
				}
				if _, taken := l.islandSliceOwnerTokens[release]; taken {
					continue
				}
				token := l.ensureIslandSliceOwnerToken(resource, let.At)
				if token >= 0 {
					l.islandSliceOwnerTokens[release] = token
				}
			}
		}
	}
}

func (f *canonicalReleaseFunction) movedEnumLeafTokenV13(owner, typeName string) (int, bool) {
	found, token := 0, 0
	for _, binding := range f.bindings {
		if binding.composite || binding.entry || binding.localName != owner ||
			binding.binding.TypeName != typeName || binding.tokenValueID == "" {
			continue
		}
		candidate, present := f.tokenLocals[binding.tokenValueID]
		if !present || candidate < 0 {
			return 0, false
		}
		found++
		token = candidate
	}
	return token, found == 1
}

// checkedInoutGuardedEnumEntryV13 admits the entry binding of an inout
// guarded heap enum only for a callee the checker proved for the v13
// writeback: one token lane per owner leaf, every leaf tag-guarded.
func checkedInoutGuardedEnumEntryV13(
	checked semantics.CheckedFunc, binding releasecontract.ReleaseBindingV1,
	descriptor releasecontract.ReleaseDescriptorV1, source *semantics.CheckedProgram,
) bool {
	if source == nil || !checked.ExplicitMemoryRuntimeV2 || checked.Decl == nil ||
		checked.Async || checked.ThrowsType != "" || len(binding.DropFlags) != 0 ||
		binding.FunctionID != checked.Name || binding.DescriptorID != descriptor.ID ||
		descriptor.Action.Kind != releasecontract.ReleaseActionChildren ||
		descriptor.Layout.Kind != releasecontract.ReleaseLayoutEnum {
		return false
	}
	index, proved := semantics.CheckedInoutGuardedEnumWritebackV13(
		checked, source.FuncSigs, source.Types,
	)
	sig := source.FuncSigs[checked.Name]
	if !proved || index >= len(checked.Decl.Params) || index >= len(sig.ParamTypes) ||
		index >= len(sig.ParamReleaseDescriptors) {
		return false
	}
	param, ref := checked.Decl.Params[index], sig.ParamReleaseDescriptors[index]
	if binding.ValueID != "param:"+param.Name || binding.BirthID != "entry:param:"+param.Name ||
		sig.ParamTypes[index] != binding.TypeName || ref == nil ||
		ref.Kind != releasecontract.DescriptorRefConcrete ||
		ref.DescriptorID != binding.DescriptorID {
		return false
	}
	leaves, supported := semantics.OwnedReleaseGuardedLeavesV2(binding.TypeName, source.Types)
	if !supported || len(leaves) == 0 || len(leaves) != len(binding.Tokens) {
		return false
	}
	paths := map[string]bool{}
	for _, token := range binding.Tokens {
		path := strings.ReplaceAll(token.LeafPath, "/", ".")
		if paths[path] || path == "" {
			return false
		}
		paths[path] = true
	}
	for _, leaf := range leaves {
		if !canonicalOwnedAllocationStorageType(leaf.TypeName) || len(leaf.Guards) == 0 ||
			!paths[leaf.Path] {
			return false
		}
	}
	return true
}

// shareInoutGuardedEnumWritebackTokensV13 keeps each fresh payload of a
// proved v13 inout writeback in the physical token slot of the lent leaf.
// The writeback returns the parameter's own slots, so a successor leaf with
// a separate token local would hand the caller the released token.
func (f *canonicalReleaseFunction) shareInoutGuardedEnumWritebackTokensV13() {
	if f == nil || f.sourceCheckedProgramV1 == nil {
		return
	}
	source := f.sourceCheckedProgramV1
	for _, checked := range source.Funcs {
		if checked.Name != f.name {
			continue
		}
		index, proved := semantics.CheckedInoutGuardedEnumWritebackV13(
			checked, source.FuncSigs, source.Types,
		)
		if !proved || checked.Decl == nil || index >= len(checked.Decl.Params) {
			return
		}
		param := checked.Decl.Params[index].Name
		entryTokens := map[string]int{}
		for _, binding := range f.bindings {
			if !binding.entry || !binding.composite ||
				binding.binding.ValueID != "param:"+param {
				continue
			}
			for _, token := range binding.binding.Tokens {
				local, found := f.tokenLocals[token.TokenValueID]
				if found && local >= 0 {
					path := strings.ReplaceAll(token.LeafPath, "/", ".")
					entryTokens[param+"."+path] = local
				}
			}
		}
		for _, binding := range f.bindings {
			if binding.composite || binding.entry || binding.tokenValueID == "" {
				continue
			}
			_, owner, _ := strings.Cut(binding.binding.ValueID, ":")
			if local, found := entryTokens[owner]; found {
				f.tokenLocals[binding.tokenValueID] = local
			}
		}
		return
	}
}
