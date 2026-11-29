package lower

import (
	"strings"

	"tetra_language/compiler/internal/callabi"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/plir"
	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/semantics"
)

// heapSumReleaseLeafV12 resolves the descriptor path separator used by nested
// sums without changing the semantic leaf path used by the physical ABI. The
// release binding must authenticate the same unique token and normalized path.
func heapSumReleaseLeafV12(
	binding canonicalReleaseBinding,
	path string,
) (canonicalReleaseLeaf, bool) {
	if leaf, found := canonicalReleaseLeafForPath(binding.leaves, path); found {
		return leaf, true
	}
	if path == "" || strings.Contains(path, "/") {
		return canonicalReleaseLeaf{}, false
	}
	var selected canonicalReleaseLeaf
	found := 0
	for _, leaf := range binding.leaves {
		if !strings.Contains(leaf.path, "/") ||
			strings.ReplaceAll(leaf.path, "/", ".") != path {
			continue
		}
		tokens := 0
		for _, token := range binding.binding.Tokens {
			if strings.ReplaceAll(token.LeafPath, "/", ".") == path &&
				token.TokenValueID == leaf.tokenValueID {
				tokens++
			}
		}
		if tokens != 1 {
			return canonicalReleaseLeaf{}, false
		}
		selected = leaf
		found++
	}
	return selected, found == 1
}

// heapEnumConstructorCallTokensV12 replays the one-leaf constructor source
// proof against the physical CallABI load. The release-plan annotation alone
// cannot prove that the hidden token lane loaded the authenticated token.
func (f *canonicalReleaseFunction) heapEnumConstructorCallTokensV12(
	fn ir.IRFunc,
	index int,
	ref ir.IRReleasePlanRefV1,
) (bool, bool) {
	if f == nil || f.sourceCheckedProgramV1 == nil || index <= 0 ||
		index >= len(fn.Instrs) {
		return false, false
	}
	op, found := f.operations[ref.ActionID]
	if !found || op.Kind != plir.OpCall || op.CallDispatch != plir.CallDispatchDirect ||
		len(op.Inputs) == 0 {
		return false, false
	}
	sig, found := f.sourceCheckedProgramV1.FuncSigs[op.CallTarget]
	if !found || len(sig.ParamTypes) != 1 || len(sig.ParamOwnership) != 1 ||
		len(sig.ParamReleaseDescriptors) != 1 || sig.ParamOwnership[0] != "consume" ||
		sig.ParamReleaseDescriptors[0] == nil ||
		sig.ParamReleaseDescriptors[0].Kind != releasecontract.DescriptorRefConcrete {
		return false, false
	}
	var checked semantics.CheckedFunc
	matches := 0
	for _, candidate := range f.sourceCheckedProgramV1.Funcs {
		if candidate.Name == f.name {
			checked, matches = candidate, matches+1
		}
	}
	root := ""
	var local semantics.LocalInfo
	for _, input := range op.Inputs {
		candidate, known := checked.Locals[input]
		if !known || candidate.TypeName != sig.ParamTypes[0] {
			continue
		}
		if root != "" {
			return false, false
		}
		root, local = input, candidate
	}
	if matches != 1 || root == "" || local.Mutable || local.ActorField ||
		local.TypeName != sig.ParamTypes[0] {
		return false, false
	}
	leaves, supported := semantics.OwnedReleaseGuardedLeavesV2(local.TypeName, f.types)
	if !supported || len(leaves) != 1 ||
		!canonicalOwnedAllocationStorageType(leaves[0].TypeName) {
		return false, false
	}
	abi, err := deriveLinuxX64OwnerTokenLoweringABI(
		op.CallTarget, sig, f.types, f.sourceCheckedProgramV1.ReleaseDescriptors,
		"linux-x64", true,
	)
	if err != nil || abi == nil || len(abi.contract.ParamTokenSlots) != 1 {
		return false, false
	}
	token := abi.contract.ParamTokenSlots[0]
	path := strings.ReplaceAll(token.Lane.LeafPath, "/", ".")
	probe := &lowerer{canonicalRelease: f, locals: checked.Locals, types: f.types}
	want, proved := probe.heapEnumConstructorLeafTokenV12(root, path)
	if !proved {
		return false, false
	}
	binding, boundToken, bound := f.bindingForRef(ref)
	call := fn.Instrs[index]
	load := fn.Instrs[index-1]
	valid := bound && !binding.composite &&
		binding.storage == canonicalReleaseStorageAllocation && boundToken == want &&
		token.Lane.ParamIndex == 0 &&
		token.Lane.Kind == callabi.OwnerTokenLaneAuthorityV1 &&
		path == leaves[0].Path && call.Kind == ir.IRCall &&
		call.Name == op.CallTarget && call.CallABIDigest == abi.contract.Digest &&
		call.LogicalCallABIDigest == abi.contract.LogicalDigest &&
		call.ArgSlots == physicalParamSlots(sig.ParamSlots, abi) &&
		load.Kind == ir.IRLoadLocal && load.Local == want && want >= 0 &&
		want < fn.LocalSlots
	return true, valid
}

// heapEnumConstructorLeafTokenV12 follows one source-checked constructor leaf
// through PLIR provenance to the existing allocation binding. It neither
// creates a token nor accepts a root without an exact immutable constructor.
func (l *lowerer) heapEnumConstructorLeafTokenV12(
	root string,
	path string,
) (int, bool) {
	if l == nil || l.canonicalRelease == nil || root == "" || path == "" {
		return 0, false
	}
	f := l.canonicalRelease
	if f.sourceCheckedProgramV1 == nil {
		return 0, false
	}
	var checked *semantics.CheckedFunc
	for index := range f.sourceCheckedProgramV1.Funcs {
		candidate := &f.sourceCheckedProgramV1.Funcs[index]
		if candidate.Name == f.name {
			if checked != nil {
				return 0, false
			}
			checked = candidate
		}
	}
	local, known := l.locals[root]
	if checked == nil || checked.Decl == nil || !known || local.Mutable || local.ActorField ||
		!semantics.HeapEnumLocalConstructorLeafV12(
			checked.Decl, root, path, l.types, checked.Module, checked.Imports,
		) {
		return 0, false
	}
	leafType := ""
	if leaves, supported := semantics.OwnedReleaseGuardedLeavesV2(local.TypeName, l.types); supported {
		for _, leaf := range leaves {
			if leaf.Path == path {
				if leafType != "" {
					return 0, false
				}
				leafType = leaf.TypeName
			}
		}
	}
	name := root + "." + path
	owner := f.aliases[name]
	if leafType == "" || owner == "" || owner == name || strings.HasPrefix(owner, root+".") {
		return 0, false
	}
	found, token := 0, 0
	for _, binding := range f.bindings {
		if binding.composite || binding.localName != owner ||
			binding.binding.TypeName != leafType || binding.tokenValueID == "" {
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
