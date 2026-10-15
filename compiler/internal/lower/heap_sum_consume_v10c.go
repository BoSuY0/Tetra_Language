package lower

import (
	"strings"

	"tetra_language/compiler/internal/callabi"
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/plir"
	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/semantics"
)

// A whole consumed heap sum keeps its physical tag and one lane per possible
// owner leaf. The ordinary descriptor and dataflow proofs still decide each use.
func checkedHeapSumEntryV10c(
	checked semantics.CheckedFunc, binding releasecontract.ReleaseBindingV1,
	descriptor releasecontract.ReleaseDescriptorV1, source *semantics.CheckedProgram,
) bool {
	if source == nil || !checked.ExplicitMemoryRuntimeV2 || checked.Decl == nil ||
		checked.Async || checked.ThrowsType != "" || len(binding.DropFlags) != 0 ||
		binding.FunctionID != checked.Name || binding.DescriptorID != descriptor.ID ||
		descriptor.Action.Kind != releasecontract.ReleaseActionChildren ||
		(descriptor.Layout.Kind != releasecontract.ReleaseLayoutEnum &&
			descriptor.Layout.Kind != releasecontract.ReleaseLayoutOptional) {
		return false
	}
	sig := source.FuncSigs[checked.Name]
	for i, param := range checked.Decl.Params {
		if param.Ownership != "consume" || binding.ValueID != "param:"+param.Name ||
			binding.BirthID != "entry:param:"+param.Name || i >= len(sig.ParamTypes) ||
			i >= len(sig.ParamReleaseDescriptors) || sig.ParamTypes[i] != binding.TypeName {
			continue
		}
		ref := sig.ParamReleaseDescriptors[i]
		if ref == nil || ref.Kind != releasecontract.DescriptorRefConcrete ||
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
	return false
}

func checkedWholeHeapSumConsumeV10c(
	caller semantics.CheckedFunc, op plir.Operation, binding canonicalReleaseBinding,
	source *semantics.CheckedProgram, descriptors map[string]releasecontract.ReleaseDescriptorV1,
	programs ...*plir.Program,
) (string, bool) {
	if source == nil || !caller.ExplicitMemoryRuntimeV2 || !binding.composite ||
		len(binding.binding.DropFlags) != 0 || op.Kind != plir.OpCall ||
		op.CallDispatch != plir.CallDispatchDirect {
		return "", false
	}
	sig, found := source.FuncSigs[op.CallTarget]
	index, exact := erasedClosureConsumeParamV10(source, caller.Name, op, sig, binding)
	if !found || !exact || !releaseOperationOutputsOrInputsV10c(binding, op) {
		return "", false
	}
	for _, checked := range source.Funcs {
		if checked.Name != op.CallTarget || checked.Decl == nil || index >= len(checked.Decl.Params) {
			continue
		}
		param := checked.Decl.Params[index].Name
		for _, program := range programs {
			if program == nil {
				continue
			}
			for _, fn := range program.Funcs {
				if fn.Name != checked.Name {
					continue
				}
				for _, entry := range fn.ReleaseBindings {
					if entry.ValueID == "param:"+param &&
						entry.DescriptorID == binding.binding.DescriptorID &&
						checkedHeapSumEntryV10c(checked, entry, descriptors[entry.DescriptorID], source) &&
						len(entry.Tokens) == len(binding.binding.Tokens) {
						return strings.ReplaceAll(entry.Tokens[0].LeafPath, "/", "."), true
					}
				}
			}
		}
	}
	return "", false
}

func releaseOperationOutputsOrInputsV10c(binding canonicalReleaseBinding, op plir.Operation) bool {
	for _, input := range op.Inputs {
		if input == binding.localName || input == binding.binding.ValueID {
			return true
		}
	}
	return false
}

// Check all physical input lanes, including zero lanes of inactive variants.
// A representative consume annotation alone cannot prove whole-value transport.
func (f *canonicalReleaseFunction) heapSumWholeCallTokensV10c(
	fn ir.IRFunc, index int, ref ir.IRReleasePlanRefV1,
) (bool, bool) {
	if f == nil || f.sourceCheckedProgramV1 == nil {
		return false, false
	}
	source := f.sourceCheckedProgramV1
	binding, bound := f.bindings[ref.BindingID]
	op := f.operations[ref.ActionID]
	info := f.types[binding.binding.TypeName]
	if !bound || !binding.composite || info == nil ||
		(info.Kind != semantics.TypeEnum && info.Kind != semantics.TypeOptional) {
		return false, false
	}
	sig, found := source.FuncSigs[op.CallTarget]
	param, exact := erasedClosureConsumeParamV10(source, f.name, op, sig, binding)
	if !found || !exact {
		return false, false // A payload-only consume retains its predecessor proof.
	}
	abi, err := deriveLinuxX64OwnerTokenLoweringABI(op.CallTarget, sig, f.types,
		source.ReleaseDescriptors, "linux-x64", true)
	if err != nil || abi == nil || index < 0 || index >= len(fn.Instrs) {
		return true, false
	}
	call := fn.Instrs[index]
	tokens := abi.contract.ParamTokenSlots
	if call.Kind != ir.IRCall || call.Name != op.CallTarget ||
		call.CallABIDigest != abi.contract.Digest ||
		call.LogicalCallABIDigest != abi.contract.LogicalDigest ||
		call.ArgSlots != physicalParamSlots(sig.ParamSlots, abi) || index < len(tokens) {
		return true, false
	}
	seen := map[string]bool{}
	for i, token := range tokens {
		if token.Lane.ParamIndex != param {
			continue
		}
		path := strings.ReplaceAll(token.Lane.LeafPath, "/", ".")
		leaf, found := canonicalReleaseLeafForPath(binding.leaves, path)
		load := fn.Instrs[index-len(tokens)+i]
		if !found || seen[path] || token.Lane.Kind != callabi.OwnerTokenLaneAuthorityV1 ||
			load.Kind != ir.IRLoadLocal || load.Local != leaf.tokenLocal ||
			leaf.tokenLocal < 0 || leaf.tokenLocal >= fn.LocalSlots {
			return true, false
		}
		seen[path] = true
	}
	return true, len(seen) == len(binding.leaves) && len(seen) != 0
}

func (l *lowerer) heapSumEntryTokenV10c(root, path string) (int, bool) {
	f := l.canonicalRelease
	if f == nil || f.sourceCheckedProgramV1 == nil {
		return 0, false
	}
	for _, binding := range f.bindings {
		if !binding.entry || !binding.composite || binding.localName != root {
			continue
		}
		for _, checked := range f.sourceCheckedProgramV1.Funcs {
			if checked.Name != f.name || !checkedHeapSumEntryV10c(checked, binding.binding,
				f.descriptors[binding.binding.DescriptorID], f.sourceCheckedProgramV1) {
				continue
			}
			leaf, found := canonicalReleaseLeafForPath(binding.leaves, path)
			return leaf.tokenLocal, found && leaf.tokenLocal >= 0 &&
				f.tokenLocals[leaf.tokenValueID] == leaf.tokenLocal
		}
	}
	return 0, false
}

func (f *canonicalReleaseFunction) heapSumForwardReturnV10c(
	fn ir.IRFunc, index int, binding canonicalReleaseBinding, ref ir.IRReleasePlanRefV1,
) bool {
	if f == nil || f.sourceCheckedProgramV1 == nil || !binding.composite || !binding.entry ||
		index < 0 || index >= len(fn.Instrs) || fn.Instrs[index].Kind != ir.IRReturn {
		return false
	}
	source := f.sourceCheckedProgramV1
	for _, checked := range source.Funcs {
		if checked.Name != f.name || checked.ReturnType != binding.binding.TypeName ||
			!checkedHeapSumEntryV10c(checked, binding.binding,
				f.descriptors[binding.binding.DescriptorID], source) {
			continue
		}
		if len(checked.Decl.Body) != 1 {
			return false
		}
		ret, returned := checked.Decl.Body[0].(*frontend.ReturnStmt)
		if !returned || releaseSource(ret.At) != ref.ActionSource {
			return false
		}
		root, named := ret.Value.(*frontend.IdentExpr)
		if !named || root.Name != binding.localName {
			return false
		}
		sig := source.FuncSigs[f.name]
		if sig.ReturnReleaseDescriptor == nil ||
			sig.ReturnReleaseDescriptor.DescriptorID != binding.binding.DescriptorID {
			return false
		}
		abi, err := deriveLinuxX64OwnerTokenLoweringABI(f.name, sig, f.types,
			source.ReleaseDescriptors, "linux-x64", true)
		if err != nil || abi == nil || fn.ReturnSlots != abi.contract.ResultSlotCount ||
			fn.Instrs[index].HasOwnerToken {
			return false
		}
		seen := map[string]bool{}
		for _, slot := range abi.contract.ResultSlots {
			depth := fn.ReturnSlots - 1 - slot.Slot
			switch slot.Kind {
			case callabi.LinuxX64SlotResultValueV2:
				if slot.Slot >= binding.slots ||
					!canonicalIslandInputSlotLocalV2(fn, index, binding.local+slot.Slot, depth) {
					return false
				}
			case callabi.LinuxX64SlotResultTokenV2:
				if slot.Token == nil {
					return false
				}
				path := strings.ReplaceAll(slot.Token.LeafPath, "/", ".")
				leaf, found := canonicalReleaseLeafForPath(binding.leaves, path)
				if !found || seen[path] ||
					!canonicalIslandInputSlotLocalV2(fn, index, leaf.tokenLocal, depth) {
					return false
				}
				seen[path] = true
			default:
				return false
			}
		}
		return len(seen) == len(binding.leaves) && len(seen) != 0
	}
	return false
}
