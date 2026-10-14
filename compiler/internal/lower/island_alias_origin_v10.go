package lower

import (
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/plir"
	"tetra_language/compiler/internal/semantics"
)

// This additional branch traces value copies through authenticated, by-value
// Island calls. The predecessor walker remains unchanged. Unknown calls,
// escaping local addresses, cycles and mixed predecessor origins still fail.
func (f *canonicalReleaseFunction) islandAliasInputLocalV10(
	fn ir.IRFunc, before, want int,
) bool {
	if f == nil || !fn.ExplicitMemoryRuntimeV2 || !fn.NativeIslandCapabilityV2 ||
		f.sourceCheckedProgramV1 == nil || before <= 0 || before >= len(fn.Instrs) ||
		want < 0 || want >= fn.LocalSlots {
		return false
	}
	labels := map[int]int{}
	for index, instr := range fn.Instrs {
		if instr.Kind == ir.IRLabel {
			if _, duplicate := labels[instr.Label]; duplicate {
				return false
			}
			labels[instr.Label] = index
		}
	}
	preds := make([][]int, len(fn.Instrs))
	for index, instr := range fn.Instrs {
		if instr.Kind == ir.IRJmp || instr.Kind == ir.IRJmpIfZero {
			target, found := labels[instr.Label]
			if !found {
				return false
			}
			preds[target] = append(preds[target], index)
		}
		if instr.Kind != ir.IRJmp && instr.Kind != ir.IRReturn && index+1 < len(fn.Instrs) {
			preds[index+1] = append(preds[index+1], index)
		}
	}
	type origin struct{ at, slot, local int }
	states, active := map[origin]uint8{}, map[int]bool{}
	var from func(origin) bool
	from = func(value origin) bool {
		if active[value.at] {
			return false
		}
		if status := states[value]; status != 0 {
			return status == 2
		}
		active[value.at] = true
		defer delete(active, value.at)
		if len(preds[value.at]) == 0 {
			return false
		}
		for _, index := range preds[value.at] {
			instr := fn.Instrs[index]
			next := value
			next.at = index
			if instr.Kind == ir.IRLocalAddr {
				return false
			}
			identity := false
			if instr.Kind == ir.IRCall {
				var proved bool
				identity, proved = f.islandValueOnlyCallV10(instr)
				if !proved {
					return false
				}
			}
			if value.local >= 0 {
				if instr.Kind == ir.IRStoreLocal && instr.Local == value.local {
					next.local, next.slot = -1, 0
				}
			} else {
				pop, push, known := stackEffect(instr)
				if !known || pop < 0 || push < 0 {
					return false
				}
				if push > value.slot {
					if instr.Kind == ir.IRCall && identity {
						// The exact one-parameter identity returns all source
						// slots in order. Any Memory prefix lies below them.
						next.slot = value.slot
					} else {
						if value.slot != 0 || instr.Kind != ir.IRLoadLocal ||
							instr.Local < 0 || instr.Local >= fn.LocalSlots {
							return false
						}
						if instr.Local == want {
							continue
						}
						next.local, next.slot = instr.Local, 0
					}
				} else {
					next.slot += pop - push
				}
			}
			if !from(next) {
				return false
			}
		}
		states[value] = 2
		return true
	}
	return from(origin{at: before, slot: 0, local: -1})
}

func (f *canonicalReleaseFunction) islandValueOnlyCallV10(instr ir.IRInstr) (bool, bool) {
	source := f.sourceCheckedProgramV1
	if source == nil || instr.Kind != ir.IRCall || instr.HasOwnerToken ||
		instr.HasConsumeOwnerToken || instr.ReleaseConsumePlan != (ir.IRReleasePlanRefV1{}) ||
		instr.ReleaseProducePlan != (ir.IRReleasePlanRefV1{}) || len(instr.IslandResultPlansV2) != 0 {
		return false, false
	}
	sig, found := source.FuncSigs[instr.Name]
	if !found || !sig.ReleaseContractLocal || sig.Async || sig.ThrowsType != "" ||
		sig.ReleaseLifecycleUnsupported != "" || len(sig.ParamTypes) != 1 {
		return false, false
	}
	var callee *semantics.CheckedFunc
	for index := range source.Funcs {
		if source.Funcs[index].Name == instr.Name {
			if callee != nil {
				return false, false
			}
			callee = &source.Funcs[index]
		}
	}
	if callee == nil || !callee.ExplicitMemoryRuntimeV2 || !callee.CanonicalAggregateReleaseV1 ||
		callee.Decl == nil || len(callee.Decl.Params) != 1 || callee.Decl.ExportName != "" ||
		callee.Decl.Closure || callee.Decl.Async || callee.Async {
		return false, false
	}
	identity := islandIdentityBodyV10(*callee, sig, f.types)
	if !identity && !islandBorrowAllocationBodyV10(*callee, sig) {
		return false, false
	}
	matched := false
	for _, op := range f.operations {
		logicalMatches := op.LogicalCallABIDigest == instr.LogicalCallABIDigest
		if !op.RequiresMemDomain {
			logicalMatches = op.LogicalCallABIDigest == ""
		}
		if op.Kind == plir.OpCall && op.Source == releaseSource(instr.Pos) &&
			op.CallTarget == instr.Name && logicalMatches &&
			op.RequiresMemDomain == instr.RequiresMemDomain {
			if matched {
				return false, false
			}
			matched = true
		}
	}
	if !matched {
		return false, false
	}
	abi, err := deriveLinuxX64OwnerTokenLoweringABI(instr.Name, sig, f.types,
		source.ReleaseDescriptors, "linux-x64", true)
	if err != nil {
		return false, false
	}
	if abi == nil {
		// The existing construction omits a Memory CallABI for a pure,
		// token-free identity. It must retain exactly its value-only layout.
		return identity, identity && !instr.RequiresMemDomain &&
			instr.CallABIDigest == "" && instr.LogicalCallABIDigest == "" &&
			instr.ArgSlots == callee.ParamSlots && instr.RetSlots == callee.ReturnSlots &&
			callee.ReturnSlots <= 4
	}
	if abi.contract.SRetFrame != nil ||
		physicalParamSlots(callee.ParamSlots, abi) != instr.ArgSlots ||
		abi.contract.ResultSlotCount != instr.RetSlots ||
		physicalCallABIDigest(abi) != instr.CallABIDigest ||
		logicalCallABIDigest(abi) != instr.LogicalCallABIDigest ||
		abi.contract.RequiresMemDomain != instr.RequiresMemDomain ||
		physicalSourceValueBaseSlot(abi)+callee.ParamSlots != instr.ArgSlots {
		return false, false
	}
	return identity, true
}

func islandIdentityBodyV10(
	fn semantics.CheckedFunc, sig semantics.FuncSig, types map[string]*semantics.TypeInfo,
) bool {
	if len(fn.Decl.Body) != 1 || len(sig.ParamOwnership) != 1 || sig.ParamOwnership[0] != "" ||
		sig.ReturnOwnership != "" || sig.ParamTypes[0] != sig.ReturnType ||
		fn.ParamSlots != fn.ReturnSlots || fn.ReturnSlots <= 0 {
		return false
	}
	exit, ok := fn.Decl.Body[0].(*frontend.ReturnStmt)
	if !ok {
		return false
	}
	value, ok := exit.Value.(*frontend.IdentExpr)
	if !ok || value.Name != fn.Decl.Params[0].Name {
		return false
	}
	leaves, supported := semantics.OwnedReleaseGuardedLeavesV2(sig.ReturnType, types)
	if !supported || len(leaves) == 0 {
		return false
	}
	for _, leaf := range leaves {
		if leaf.TypeName != "island" || len(leaf.Guards) != 0 {
			return false
		}
		provenance, proved := semantics.OwnedAllocationReturnSourceV1(sig,
			leaf.OwnedAllocationLeafV1, types)
		if !proved || provenance.ParamIndex != 0 || provenance.ParamPath != leaf.ResourcePath {
			return false
		}
	}
	return true
}

func islandBorrowAllocationBodyV10(fn semantics.CheckedFunc, sig semantics.FuncSig) bool {
	if len(sig.ParamOwnership) != 1 || sig.ParamOwnership[0] != "borrow" ||
		sig.ReturnOwnership != "borrow" || len(fn.Decl.Body) != 1 {
		return false
	}
	unsafe, ok := fn.Decl.Body[0].(*frontend.UnsafeStmt)
	if !ok || len(unsafe.Body) < 1 || len(unsafe.Body) > 2 {
		return false
	}
	exit, ok := unsafe.Body[len(unsafe.Body)-1].(*frontend.ReturnStmt)
	if !ok {
		return false
	}
	call, ok := exit.Value.(*frontend.CallExpr)
	if !ok || len(call.Args) != 2 {
		return false
	}
	switch call.Name {
	case "core.island_make_u8", "core.island_make_u16",
		"core.island_make_i32", "core.island_make_bool":
	default:
		return false
	}
	path, known := islandLocalPath(call.Args[0])
	if !known {
		return false
	}
	if len(unsafe.Body) == 2 {
		alias, ok := unsafe.Body[0].(*frontend.LetStmt)
		if !ok || alias.Mutable || alias.Name != path {
			return false
		}
		path, known = islandLocalPath(alias.Value)
		if !known {
			return false
		}
	}
	root := fn.Decl.Params[0].Name
	if path != root && (len(path) <= len(root) || path[:len(root)+1] != root+".") {
		return false
	}
	relative := ""
	if path != root {
		relative = path[len(root)+1:]
	}
	owners := sig.ReturnOwnerSummary[""]
	return len(owners) == 1 && owners[0].ParamIndex == 0 && owners[0].ParamPath == relative
}
