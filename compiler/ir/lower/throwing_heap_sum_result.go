package lower

import (
	"strconv"
	"strings"
	"tetra_language/compiler/frontend/syntax"
	"tetra_language/compiler/ir/callabi"
	"tetra_language/compiler/ir/model"
	"tetra_language/compiler/sema/semantics"
)

// Follow the producer's exact source leaf into its existing authority local.
// Enum constructors use direct owner payloads. Optional structs use checked
// local leaf aliases or a root binding that records every guarded leaf.
func (l *lowerer) throwingHeapSumFrameReturnTokenV12(
	expr frontend.Expr, path string,
) (int, bool) {
	if l == nil || l.canonicalRelease == nil || path == "" {
		return 0, false
	}
	f := l.canonicalRelease
	sig, found := l.funcs[f.name]
	if !found || sig.ReturnType != l.returnType ||
		!semantics.ThrowingHeapSumFrameProducerV12(sig, l.types) {
		return 0, false
	}
	path = strings.ReplaceAll(path, "/", ".")
	leaves, supported := semantics.ThrowingHeapSumFrameResultLeavesV12(
		sig.ReturnType, l.types,
	)
	leafType, matches := "", 0
	for _, leaf := range leaves {
		if leaf.Path == path {
			leafType = leaf.TypeName
			matches++
		}
	}
	if !supported || matches != 1 {
		return 0, false
	}
	if root, named := islandLocalPath(expr); named {
		local, known := l.locals[root]
		if !known || local.TypeName != sig.ReturnType {
			return 0, false
		}
		if owner := f.aliases[root+"."+path]; owner != "" &&
			owner != root+"."+path {
			found, token := 0, 0
			for _, binding := range f.bindings {
				if binding.composite || binding.localName != owner ||
					binding.binding.TypeName != leafType ||
					binding.tokenValueID == "" {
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
		found, token := 0, 0
		for _, binding := range f.bindings {
			if !binding.composite || binding.localName != root ||
				binding.binding.TypeName != sig.ReturnType {
				continue
			}
			for _, leaf := range binding.leaves {
				if strings.ReplaceAll(leaf.path, "/", ".") != path ||
					leaf.storage != canonicalReleaseStorageAllocation ||
					leaf.tokenLocal < 0 {
					continue
				}
				found++
				token = leaf.tokenLocal
			}
		}
		return token, found == 1
	}
	call, direct := expr.(*frontend.CallExpr)
	if !direct || call == nil {
		return 0, false
	}
	name, variant, exact := l.resolveEnumCaseConstructor(call)
	if !exact || name != sig.ReturnType || len(call.Args) != len(variant.PayloadTypes) {
		return 0, false
	}
	caseName, payloadText, nested := strings.Cut(path, ".")
	if !nested || caseName != variant.Name || strings.Contains(payloadText, ".") {
		return 0, false
	}
	payload, err := strconv.Atoi(payloadText)
	if err != nil || payload < 0 || payload >= len(call.Args) ||
		payload >= len(variant.PayloadSlots) || variant.PayloadSlots[payload] != 2 ||
		variant.PayloadTypes[payload] != leafType {
		return 0, false
	}
	return l.aggregateLeafOwnerTokenV1(call.Args[payload], "")
}

func (l *lowerer) throwingHeapSumFrameReleaseLeafV12(
	binding canonicalReleaseBinding, call *frontend.CallExpr, path string,
) (canonicalReleaseLeaf, bool) {
	if l == nil || call == nil || !binding.composite || binding.entry {
		return canonicalReleaseLeaf{}, false
	}
	sig, found := l.funcs[call.Name]
	if !found || !semantics.ThrowingHeapSumFrameProducerV12(sig, l.types) ||
		binding.binding.TypeName != sig.ReturnType ||
		binding.binding.DescriptorID != sig.ReturnReleaseDescriptor.DescriptorID {
		return canonicalReleaseLeaf{}, false
	}
	path = strings.ReplaceAll(path, "/", ".")
	leaves, supported := semantics.ThrowingHeapSumFrameResultLeavesV12(
		sig.ReturnType, l.types,
	)
	offset, matches := 0, 0
	for _, leaf := range leaves {
		if leaf.Path == path {
			offset = leaf.Offset
			matches++
		}
	}
	if !supported || matches != 1 {
		return canonicalReleaseLeaf{}, false
	}
	var result canonicalReleaseLeaf
	matches = 0
	for _, leaf := range binding.leaves {
		if strings.ReplaceAll(leaf.path, "/", ".") != path ||
			leaf.local != binding.local+offset ||
			leaf.storage != canonicalReleaseStorageAllocation ||
			leaf.tokenValueID == "" || leaf.tokenLocal < 0 {
			continue
		}
		result = leaf
		matches++
	}
	return result, matches == 1
}

// Prove every logical result slot and every conditional leaf authority slot
// separately. A failed call cannot write the destination root or its tokens;
// all stores must occur on the direct try's success edge.
func (f *canonicalReleaseFunction) throwingHeapSumFrameStoredV12(
	fn ir.IRFunc, index int, binding canonicalReleaseBinding,
) bool {
	if f == nil || f.sourceCheckedProgramV1 == nil || !binding.composite ||
		binding.entry || binding.local < 0 || binding.slots < 3 ||
		len(binding.leaves) < 1 || index < 0 || index >= len(fn.Instrs) {
		return false
	}
	explicit := false
	for _, checked := range f.sourceCheckedProgramV1.Funcs {
		explicit = explicit || checked.Name == f.name &&
			checked.ExplicitMemoryRuntimeV2 && checked.CanonicalAggregateReleaseV1
	}
	instr := fn.Instrs[index]
	sig, found := f.sourceCheckedProgramV1.FuncSigs[instr.Name]
	if !explicit || instr.Kind != ir.IRCall || !found ||
		!semantics.ThrowingHeapSumFrameProducerV12(sig, f.types) ||
		sig.ReturnType != binding.binding.TypeName ||
		sig.ReturnReleaseDescriptor.DescriptorID != binding.binding.DescriptorID {
		return false
	}
	semanticLeaves, supported := semantics.ThrowingHeapSumFrameResultLeavesV12(
		sig.ReturnType, f.types,
	)
	if !supported || len(semanticLeaves) != len(binding.leaves) {
		return false
	}
	physicalLeaves := make(map[string]canonicalReleaseLeaf, len(binding.leaves))
	for _, leaf := range binding.leaves {
		path := strings.ReplaceAll(leaf.path, "/", ".")
		if path == "" || leaf.storage != canonicalReleaseStorageAllocation ||
			leaf.slots != 2 || leaf.tokenLocal < 0 {
			return false
		}
		if _, duplicate := physicalLeaves[path]; duplicate {
			return false
		}
		physicalLeaves[path] = leaf
	}
	for _, leaf := range semanticLeaves {
		physical, exact := physicalLeaves[leaf.Path]
		if !exact || physical.local != binding.local+leaf.Offset {
			return false
		}
		delete(physicalLeaves, leaf.Path)
	}
	if len(physicalLeaves) != 0 {
		return false
	}
	abi, err := deriveLinuxX64OwnerTokenLoweringABI(
		instr.Name, sig, f.types,
		f.sourceCheckedProgramV1.ReleaseDescriptors, "linux-x64", true,
	)
	if err != nil || abi == nil || !abi.contract.Throws ||
		abi.contract.ResultValueSlots != binding.slots ||
		abi.contract.InoutValueSlots != 0 || abi.contract.ErrorValueSlots != 1 ||
		abi.contract.StatusSlot != abi.contract.ResultSlotCount-1 ||
		len(abi.contract.ResultSlots) != abi.contract.ResultSlotCount ||
		instr.RetSlots != abi.contract.ResultSlotCount ||
		instr.ArgSlots != physicalParamSlots(sig.ParamSlots, abi) ||
		instr.CallABIDigest != abi.contract.Digest ||
		instr.LogicalCallABIDigest != abi.contract.LogicalDigest {
		return false
	}
	byPath := make(map[string]canonicalReleaseLeaf, len(binding.leaves))
	for _, leaf := range binding.leaves {
		byPath[strings.ReplaceAll(leaf.path, "/", ".")] = leaf
	}
	valueOffset, values := 0, 0
	tokens := make(map[string]bool, len(binding.leaves))
	for slotIndex, slot := range abi.contract.ResultSlots {
		if slot.Slot != slotIndex {
			return false
		}
		destination := -1
		switch slot.Kind {
		case callabi.LinuxX64SlotResultValueV2:
			if valueOffset >= binding.slots {
				return false
			}
			destination = binding.local + valueOffset
			valueOffset++
			values++
		case callabi.LinuxX64SlotResultTokenV2:
			if slot.Token == nil ||
				slot.Token.Site != callabi.OwnerTokenLaneSiteResultV1 ||
				slot.Token.ParamIndex != callabi.OwnerTokenNoParamV1 ||
				slot.Token.Kind != callabi.OwnerTokenLaneAuthorityV1 {
				return false
			}
			path := strings.ReplaceAll(slot.Token.LeafPath, "/", ".")
			leaf, exact := byPath[path]
			if !exact || tokens[path] {
				return false
			}
			destination = leaf.tokenLocal
			tokens[path] = true
		case callabi.LinuxX64SlotErrorValueV2, callabi.LinuxX64SlotStatusV2:
			continue
		default:
			return false
		}
		if !canonicalThrowingIslandResultStoredV2(
			fn, index, canonicalReleaseBinding{local: destination, slots: 1},
			ir.IRIslandResultPlanV2{
				Slot: slot.Slot, StatusSlot: abi.contract.StatusSlot,
			},
		) {
			return false
		}
	}
	return values == binding.slots && valueOffset == binding.slots &&
		len(tokens) == len(binding.leaves)
}

// The ABI gives each source value and owner token an exact physical slot.
// Prove their storage separately on the success edge. No failure path can
// write any destination slot. The generic status-sensitive symbolic proof is
// used only for local storage, without creating Island result annotations.
func (f *canonicalReleaseFunction) throwingSingleHeapSumStoredV3(
	fn ir.IRFunc, index int, binding canonicalReleaseBinding,
) bool {
	if f.throwingClosureFrameStoredV12(fn, index, binding) {
		return true
	}
	if f == nil || f.sourceCheckedProgramV1 == nil || !binding.composite || binding.entry ||
		binding.local < 0 || binding.slots != 3 || len(binding.leaves) != 1 ||
		index < 0 || index >= len(fn.Instrs) {
		return false
	}
	explicit := false
	for _, checked := range f.sourceCheckedProgramV1.Funcs {
		explicit = explicit || checked.Name == f.name && checked.ExplicitMemoryRuntimeV2
	}
	instr := fn.Instrs[index]
	sig, found := f.sourceCheckedProgramV1.FuncSigs[instr.Name]
	if !explicit || instr.Kind != ir.IRCall || !found ||
		!semantics.ThrowingSingleHeapSumProducerV3(sig, f.types) ||
		sig.ReturnType != binding.binding.TypeName ||
		sig.ReturnReleaseDescriptor.DescriptorID != binding.binding.DescriptorID {
		return false
	}
	abi, err := deriveLinuxX64OwnerTokenLoweringABI(instr.Name, sig, f.types,
		f.sourceCheckedProgramV1.ReleaseDescriptors, "linux-x64", true)
	if err != nil || abi == nil || !abi.contract.Throws || abi.contract.ResultValueSlots != 3 ||
		abi.contract.InoutValueSlots != 0 || abi.contract.ErrorValueSlots != 1 ||
		abi.contract.StatusSlot != abi.contract.ResultSlotCount-1 ||
		instr.RetSlots != abi.contract.ResultSlotCount ||
		instr.ArgSlots != physicalParamSlots(sig.ParamSlots, abi) ||
		instr.CallABIDigest != abi.contract.Digest ||
		instr.LogicalCallABIDigest != abi.contract.LogicalDigest {
		return false
	}
	valueOffset, values, tokens := 0, 0, 0
	leaf := binding.leaves[0]
	for _, slot := range abi.contract.ResultSlots {
		destination := -1
		switch slot.Kind {
		case callabi.LinuxX64SlotResultValueV2:
			destination = binding.local + valueOffset
			valueOffset++
			values++
		case callabi.LinuxX64SlotResultTokenV2:
			if slot.Token == nil || slot.Token.Site != callabi.OwnerTokenLaneSiteResultV1 ||
				slot.Token.Kind != callabi.OwnerTokenLaneAuthorityV1 ||
				strings.ReplaceAll(slot.Token.LeafPath, "/", ".") != leaf.path || leaf.tokenLocal < 0 {
				return false
			}
			destination = leaf.tokenLocal
			tokens++
		case callabi.LinuxX64SlotErrorValueV2, callabi.LinuxX64SlotStatusV2:
			continue
		default:
			return false
		}
		if !canonicalThrowingIslandResultStoredV2(fn, index,
			canonicalReleaseBinding{local: destination, slots: 1},
			ir.IRIslandResultPlanV2{Slot: slot.Slot, StatusSlot: abi.contract.StatusSlot}) {
			return false
		}
	}
	return values == 3 && tokens == 1
}
