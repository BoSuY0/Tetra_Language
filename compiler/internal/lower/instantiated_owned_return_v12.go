package lower

import (
	"strings"

	"tetra_language/compiler/internal/callabi"
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/semantics"
)

func (l *lowerer) instantiatedOwnedConstructorReturnTokenV12(
	expr frontend.Expr,
	path string,
) (int, bool) {
	if l == nil || l.canonicalRelease == nil || expr == nil || path == "" {
		return 0, false
	}
	f := l.canonicalRelease
	checked, proof, proved := checkedInstantiatedOwnedConstructorReturnV12(f)
	if !proved || len(checked.Decl.Body) != 1 {
		return 0, false
	}
	ret, returned := checked.Decl.Body[0].(*frontend.ReturnStmt)
	if !returned || ret.Value != expr || ret.At != proof.ReturnPosition {
		return 0, false
	}
	path = strings.ReplaceAll(path, "/", ".")
	for _, leaf := range proof.Leaves {
		if leaf.ReturnPath != path {
			continue
		}
		binding, token, exact := instantiatedOwnedConstructorLeafBindingV12(
			f, checked, leaf,
		)
		local, found := l.locals[leaf.ParameterName]
		if !exact || !found || binding.local != local.Base {
			return 0, false
		}
		if leaf.ParameterPath == "" &&
			(local.TypeName != leaf.TypeName || local.SlotCount != 2) {
			return 0, false
		}
		if leaf.ParameterPath != "" &&
			(local.TypeName != leaf.ParameterType || local.SlotCount <= 0 ||
				!binding.composite) {
			return 0, false
		}
		return token, true
	}
	return 0, false
}

func (f *canonicalReleaseFunction) instantiatedOwnedConstructorReturnMatchesV12(
	fn ir.IRFunc,
	index int,
	binding canonicalReleaseBinding,
	ref ir.IRReleasePlanRefV1,
) bool {
	if f == nil || index < 0 || index >= len(fn.Instrs) ||
		fn.Instrs[index].Kind != ir.IRReturn || fn.Instrs[index].HasOwnerToken {
		return false
	}
	checked, proof, proved := checkedInstantiatedOwnedConstructorReturnV12(f)
	if !proved || releaseSource(proof.ReturnPosition) != ref.ActionSource ||
		releaseSource(fn.Instrs[index].Pos) != ref.ActionSource {
		return false
	}
	sig := f.sourceCheckedProgramV1.FuncSigs[f.name]
	abi, err := deriveLinuxX64OwnerTokenLoweringABI(
		f.name,
		sig,
		f.types,
		f.sourceCheckedProgramV1.ReleaseDescriptors,
		"linux-x64",
		true,
	)
	if err != nil || abi == nil || fn.ReturnSlots != abi.contract.ResultSlotCount {
		return false
	}
	seen := map[string]bool{}
	currentBinding := false
	wantTokens := 0
	for _, slot := range abi.contract.ResultSlots {
		switch slot.Kind {
		case callabi.LinuxX64SlotResultValueV2:
			continue
		case callabi.LinuxX64SlotResultTokenV2:
			if slot.Token == nil {
				return false
			}
			path := strings.ReplaceAll(slot.Token.LeafPath, "/", ".")
			var selected semantics.InstantiatedOwnedConstructorLeafV12
			matches := 0
			for _, leaf := range proof.Leaves {
				if leaf.ReturnPath == path {
					selected, matches = leaf, matches+1
				}
			}
			leafBinding, token, exact := instantiatedOwnedConstructorLeafBindingV12(
				f, checked, selected,
			)
			depth := fn.ReturnSlots - 1 - slot.Slot
			if matches != 1 || !exact || seen[path] ||
				!canonicalIslandInputSlotLocalV2(fn, index, token, depth) {
				return false
			}
			seen[path] = true
			wantTokens++
			currentBinding = currentBinding || leafBinding.binding.ID == binding.binding.ID
		default:
			return false
		}
	}
	return wantTokens == len(proof.Leaves) && len(seen) == wantTokens &&
		wantTokens != 0 && currentBinding
}

func checkedInstantiatedOwnedConstructorReturnV12(
	f *canonicalReleaseFunction,
) (semantics.CheckedFunc, semantics.InstantiatedOwnedConstructorReturnProofV12, bool) {
	if f == nil || f.sourceCheckedProgramV1 == nil {
		return semantics.CheckedFunc{},
			semantics.InstantiatedOwnedConstructorReturnProofV12{}, false
	}
	var checked semantics.CheckedFunc
	matches := 0
	for _, candidate := range f.sourceCheckedProgramV1.Funcs {
		if candidate.Name == f.name {
			checked, matches = candidate, matches+1
		}
	}
	if matches != 1 {
		return semantics.CheckedFunc{},
			semantics.InstantiatedOwnedConstructorReturnProofV12{}, false
	}
	proof, proved := semantics.CheckedInstantiatedOwnedConstructorReturnV12(
		checked,
		f.sourceCheckedProgramV1.FuncSigs,
		f.types,
		f.sourceCheckedProgramV1.ReleaseDescriptors,
	)
	return checked, proof, proved
}

func instantiatedOwnedConstructorLeafBindingV12(
	f *canonicalReleaseFunction,
	checked semantics.CheckedFunc,
	leaf semantics.InstantiatedOwnedConstructorLeafV12,
) (canonicalReleaseBinding, int, bool) {
	if f == nil || leaf.ParameterName == "" || leaf.TypeName == "" ||
		leaf.ParameterType == "" || leaf.ParameterDescriptorID == "" ||
		leaf.LeafDescriptorID == "" {
		return canonicalReleaseBinding{}, 0, false
	}
	if leaf.ParameterPath != "" {
		return instantiatedOwnedConstructorCompositeLeafBindingV12(
			f, checked, leaf,
		)
	}
	if leaf.ParameterDescriptorID != leaf.LeafDescriptorID {
		return canonicalReleaseBinding{}, 0, false
	}
	local, found := checked.Locals[leaf.ParameterName]
	if !found || local.TypeName != leaf.TypeName ||
		local.TypeName != leaf.ParameterType || local.SlotCount != 2 {
		return canonicalReleaseBinding{}, 0, false
	}
	var matched canonicalReleaseBinding
	token, matches := 0, 0
	for _, binding := range f.bindings {
		if !binding.entry || binding.composite ||
			binding.storage != canonicalReleaseStorageAllocation ||
			binding.localName != leaf.ParameterName || binding.slots != 2 ||
			binding.binding.ValueID != "param:"+leaf.ParameterName ||
			binding.binding.BirthID != "entry:param:"+leaf.ParameterName ||
			binding.binding.TypeName != leaf.TypeName ||
			binding.binding.DescriptorID != leaf.ParameterDescriptorID ||
			len(binding.binding.DropFlags) != 0 || binding.tokenValueID == "" {
			continue
		}
		candidate, present := f.tokenLocals[binding.tokenValueID]
		if !present || candidate < 0 {
			return canonicalReleaseBinding{}, 0, false
		}
		matched, token, matches = binding, candidate, matches+1
	}
	return matched, token, matches == 1
}

func instantiatedOwnedConstructorCompositeLeafBindingV12(
	f *canonicalReleaseFunction,
	checked semantics.CheckedFunc,
	leaf semantics.InstantiatedOwnedConstructorLeafV12,
) (canonicalReleaseBinding, int, bool) {
	local, found := checked.Locals[leaf.ParameterName]
	if !found || local.TypeName != leaf.ParameterType || local.SlotCount <= 0 {
		return canonicalReleaseBinding{}, 0, false
	}
	lane, guards, leafID, exact := canonicalGuardedParamDescriptorPathV2(
		leaf.ParameterDescriptorID, leaf.ParameterPath, f.descriptors,
	)
	if !exact || leafID != leaf.LeafDescriptorID || lane == "" || len(guards) == 0 {
		return canonicalReleaseBinding{}, 0, false
	}
	var matched canonicalReleaseBinding
	token, matches := 0, 0
	for _, binding := range f.bindings {
		if !binding.entry || !binding.composite ||
			binding.localName != leaf.ParameterName ||
			binding.slots != local.SlotCount ||
			binding.binding.ValueID != "param:"+leaf.ParameterName ||
			binding.binding.BirthID != "entry:param:"+leaf.ParameterName ||
			binding.binding.TypeName != leaf.ParameterType ||
			binding.binding.DescriptorID != leaf.ParameterDescriptorID ||
			len(binding.binding.DropFlags) != 0 {
			continue
		}
		for _, authority := range binding.binding.Tokens {
			if strings.ReplaceAll(authority.LeafPath, "/", ".") !=
				strings.ReplaceAll(lane, "/", ".") || authority.TokenValueID == "" {
				continue
			}
			candidate, present := f.tokenLocals[authority.TokenValueID]
			if !present || candidate < 0 {
				return canonicalReleaseBinding{}, 0, false
			}
			matched, token, matches = binding, candidate, matches+1
		}
	}
	return matched, token, matches == 1
}
