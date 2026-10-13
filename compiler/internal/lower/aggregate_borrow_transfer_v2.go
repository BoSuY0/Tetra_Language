package lower

import (
	"strings"

	"tetra_language/compiler/internal/callabi"
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/semantics"
)

// A non-owning parameter can have no physical authority input lane. A direct
// borrowed return with an identity-only inout writeback still transports that
// view. Give its missing metadata an explicit zero slot; never mint an owner
// claim or replace a slot backed by a canonical release binding.
func (l *lowerer) bindAggregateBorrowInoutViewTokensV2(
	call *frontend.CallExpr, abi *linuxX64OwnerTokenLoweringABI,
) {
	if call == nil || abi == nil || l.canonicalRelease == nil ||
		l.canonicalRelease.sourceCheckedProgramV1 == nil {
		return
	}
	var caller *semantics.CheckedFunc
	for index := range l.canonicalRelease.sourceCheckedProgramV1.Funcs {
		fn := &l.canonicalRelease.sourceCheckedProgramV1.Funcs[index]
		if fn.Name == l.canonicalRelease.name {
			caller = fn
			break
		}
	}
	if caller == nil || caller.Decl == nil || !caller.ExplicitMemoryRuntimeV2 {
		return
	}
	callee, known := l.funcs[call.Name]
	leaves, supported := semantics.OwnedAllocationLeavesV1(callee.ReturnType, l.types)
	info := l.types[callee.ReturnType]
	if !known || callee.Async || callee.ThrowsType != "" ||
		callee.ReturnOwnership != "" && callee.ReturnOwnership != "borrow" ||
		info == nil || info.Kind != semantics.TypeStruct || !supported || len(leaves) != 1 {
		return
	}
	returnSource, exact := semantics.OwnedAllocationReturnSourceV1(callee, leaves[0], l.types)
	if !exact {
		return
	}
	for _, slot := range abi.contract.ParamTokenSlots {
		lane := slot.Lane
		index := lane.ParamIndex
		if lane.Site != callabi.OwnerTokenLaneSiteInoutV1 ||
			lane.Kind != callabi.OwnerTokenLaneAuthorityV1 || index < 0 ||
			index >= len(call.Args) || index >= len(callee.ParamOwnership) ||
			callee.ParamOwnership[index] != "inout" || returnSource.ParamIndex != index {
			continue
		}
		leaf := strings.ReplaceAll(lane.LeafPath, "/", ".")
		if index >= len(callee.ParamTypes) ||
			!aggregateBorrowPlainLeafV2(callee.ParamTypes[index], leaf, l.types) ||
			!aggregateBorrowIdentityLeafV2(callee, index, leaf) {
			continue
		}
		if _, found := l.aggregateLeafOwnerTokenV1(call.Args[index], leaf); found {
			continue
		}
		path, direct := islandLocalPath(call.Args[index])
		if !direct {
			continue
		}
		path = joinIslandSlicePath(path, leaf)
		root, field, _ := strings.Cut(path, ".")
		for parameter, param := range caller.Decl.Params {
			if param.Name != root || param.Ownership != "inout" && param.Ownership != "borrow" ||
				caller.InoutOwnedSlicesV2[parameter] ||
				param.Ownership == "inout" &&
					!aggregateBorrowIdentityLeafV2(l.funcs[caller.Name], parameter, field) {
				continue
			}
			claimed := false
			for _, binding := range l.canonicalRelease.bindings {
				claimed = claimed || binding.localName == root || strings.HasPrefix(binding.localName, root+".")
			}
			if claimed || l.aggregateBorrowHasEntryLaneV2(parameter, field) {
				continue
			}
			l.ensureIslandSliceOwnerToken(path, call.At)
		}
	}
}

func aggregateBorrowIdentityLeafV2(sig semantics.FuncSig, index int, leaf string) bool {
	sources := sig.InoutSliceOwnerSummary[index][leaf]
	return len(sources) == 1 && sources[0].ParamIndex == index && sources[0].ParamPath == leaf
}

func aggregateBorrowPlainLeafV2(typeName, path string, types map[string]*semantics.TypeInfo) bool {
	leaves, supported := semantics.OwnedAllocationLeavesV1(typeName, types)
	if !supported {
		return false
	}
	for _, leaf := range leaves {
		if leaf.Path == path && canonicalOwnedSliceType(leaf.TypeName) {
			return true
		}
	}
	return false
}

func (l *lowerer) aggregateBorrowHasEntryLaneV2(index int, leaf string) bool {
	if l.physicalOwnerTokenABI == nil {
		return false
	}
	for _, slot := range l.physicalOwnerTokenABI.contract.ParamTokenSlots {
		if slot.Lane.ParamIndex == index && slot.Lane.Kind == callabi.OwnerTokenLaneAuthorityV1 &&
			strings.ReplaceAll(slot.Lane.LeafPath, "/", ".") == leaf {
			return true
		}
	}
	return false
}
