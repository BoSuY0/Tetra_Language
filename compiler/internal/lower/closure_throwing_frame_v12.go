package lower

import (
	"fmt"
	"sort"
	"strings"

	"tetra_language/compiler/internal/callabi"
	"tetra_language/compiler/internal/frontend"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/plir"
	"tetra_language/compiler/internal/releasecontract"
	"tetra_language/compiler/internal/semantics"
)

// bindThrowingClosureFrameCallTokensV12 maps the enclosing result ABI leaf to
// the direct erased-carrier binding. The PLIR binding is rooted at that enum
// field so the existing guarded CFG proof remains the only release authority.
func (l *lowerer) bindThrowingClosureFrameCallTokensV12(
	path string,
	typeName string,
	call *frontend.CallExpr,
) (bool, error) {
	if l == nil || call == nil || !l.physicalOwnerTokenEnabled ||
		l.canonicalRelease == nil {
		return false, nil
	}
	tokens := l.callResultLeafOwnerTokens[call]
	sig, found := l.funcs[call.Name]
	field, carrierFound := semantics.ThrowingClosureFrameCarrierV12(typeName, l.types)
	if len(tokens) == 0 || !found || sig.ReturnType != typeName ||
		!semantics.ThrowingClosureFrameProducerV12(sig, l.types) ||
		!carrierFound {
		return false, nil
	}
	short := field.TypeName[strings.LastIndex(field.TypeName, ".")+1:]
	if field.Name == "" || field.FunctionTypeValue ||
		!strings.HasPrefix(short, "__v7_closure_erased_") {
		return false, nil
	}
	leaves, supported := semantics.ClosureAggregateLeavesV10(typeName, l.types)
	if !supported || len(leaves) != len(tokens) {
		return true, fmt.Errorf(
			"%s: throwing closure frame result token shape mismatch",
			frontend.FormatPos(call.At),
		)
	}
	paths := make([]string, 0, len(tokens))
	for leaf := range tokens {
		paths = append(paths, leaf)
	}
	sort.Strings(paths)
	for _, leaf := range paths {
		prefix := field.Name + "."
		relative, scoped := strings.CutPrefix(leaf, prefix)
		if !scoped || relative == "" {
			return true, fmt.Errorf(
				"%s: throwing closure frame result leaf is outside its carrier",
				frontend.FormatPos(call.At),
			)
		}
		destination := -1
		candidateID := ""
		matches := 0
		for _, plan := range l.canonicalRelease.expected {
			if plan.Role != plir.ReleaseUseProduce ||
				plan.ActionSource != releaseSource(call.At) {
				continue
			}
			binding := l.canonicalRelease.bindings[plan.BindingID]
			if !binding.composite || binding.localName != path+"."+field.Name ||
				binding.binding.TypeName != field.TypeName {
				continue
			}
			canonicalLeaf, found := canonicalReleaseLeafForPath(binding.leaves, relative)
			if !found || canonicalLeaf.tokenValueID == "" {
				continue
			}
			local, found := l.canonicalRelease.tokenLocals[canonicalLeaf.tokenValueID]
			if !found || candidateID != "" && candidateID != canonicalLeaf.tokenValueID ||
				destination >= 0 && destination != local {
				return true, fmt.Errorf(
					"%s: throwing closure frame result authority is ambiguous",
					frontend.FormatPos(call.At),
				)
			}
			candidateID = canonicalLeaf.tokenValueID
			destination = local
			matches++
		}
		if destination < 0 || matches != 1 {
			return true, fmt.Errorf(
				"%s: throwing closure frame result leaf has no exact release binding",
				frontend.FormatPos(call.At),
			)
		}
		destinationPath := joinIslandSlicePath(path, leaf)
		l.islandSliceOwnerTokens[destinationPath] = destination
		l.emit(ir.IRInstr{Kind: ir.IRLoadLocal, Local: tokens[leaf], Pos: call.At})
		l.emit(ir.IRInstr{Kind: ir.IRStoreLocal, Local: destination, Pos: call.At})
	}
	return true, nil
}

// throwingClosureFrameStoredV12 proves the physical throwing ABI one slot at
// a time. Result values and the carrier token reach the frame only on success.
func (f *canonicalReleaseFunction) throwingClosureFrameStoredV12(
	fn ir.IRFunc,
	index int,
	binding canonicalReleaseBinding,
) bool {
	if f == nil || f.sourceCheckedProgramV1 == nil || !binding.composite ||
		binding.entry || binding.local < 0 || len(binding.leaves) == 0 ||
		index < 0 || index >= len(fn.Instrs) {
		return false
	}
	var caller semantics.CheckedFunc
	callerFound := false
	for _, checked := range f.sourceCheckedProgramV1.Funcs {
		if checked.Name == f.name {
			caller = checked
			callerFound = true
			break
		}
	}
	instr := fn.Instrs[index]
	sig, found := f.sourceCheckedProgramV1.FuncSigs[instr.Name]
	result := f.types[sig.ReturnType]
	field, carrierFound := semantics.ThrowingClosureFrameCarrierV12(sig.ReturnType, f.types)
	sourceBase, sourceErr := callabi.IRFunctionSourceValueBaseV3(fn)
	if !callerFound || instr.Kind != ir.IRCall || !found ||
		sourceErr != nil ||
		!semantics.ThrowingClosureFrameCallerV12(caller, f.sourceCheckedProgramV1) ||
		!semantics.ThrowingClosureFrameProducerV12(sig, f.types) ||
		result == nil || result.Kind != semantics.TypeStruct || !carrierFound {
		return false
	}
	root, direct := strings.CutSuffix(binding.localName, "."+field.Name)
	rootLocal, localFound := caller.Locals[root]
	rootBase := sourceBase + rootLocal.Base
	if !direct || root == "" || !localFound || rootLocal.TypeName != sig.ReturnType ||
		field.TypeName != binding.binding.TypeName ||
		binding.local != rootBase+field.Offset || binding.slots != field.SlotCount ||
		field.Offset < 0 || field.Offset+field.SlotCount > result.SlotCount {
		return false
	}
	rootDescriptor := releaseDescriptorByIDV12(
		f.sourceCheckedProgramV1.ReleaseDescriptors,
		sig.ReturnReleaseDescriptor.DescriptorID,
	)
	if len(rootDescriptor.Children) != 1 ||
		rootDescriptor.Children[0].Path != field.Name ||
		rootDescriptor.Children[0].DescriptorID != binding.binding.DescriptorID {
		return false
	}
	semanticLeaves, supported := semantics.ClosureAggregateLeavesV10(sig.ReturnType, f.types)
	if !supported || len(semanticLeaves) != len(binding.leaves) {
		return false
	}
	byPath := make(map[string]canonicalReleaseLeaf, len(binding.leaves))
	for _, leaf := range binding.leaves {
		path := strings.ReplaceAll(leaf.path, "/", ".")
		if path == "" || leaf.storage != canonicalReleaseStorageAllocation ||
			leaf.slots != 2 || leaf.tokenLocal < 0 || byPath[path].path != "" {
			return false
		}
		byPath[path] = leaf
	}
	for _, leaf := range semanticLeaves {
		relative, scoped := strings.CutPrefix(leaf.Path, field.Name+".")
		physical, exact := byPath[relative]
		if !scoped || !exact || physical.local != binding.local+leaf.Offset-field.Offset {
			return false
		}
		delete(byPath, relative)
	}
	if len(byPath) != 0 {
		return false
	}
	abi, err := deriveLinuxX64OwnerTokenLoweringABI(
		instr.Name,
		sig,
		f.types,
		f.sourceCheckedProgramV1.ReleaseDescriptors,
		"linux-x64",
		true,
	)
	if err != nil || abi == nil || !abi.contract.Throws ||
		abi.contract.ResultValueSlots != result.SlotCount ||
		abi.contract.InoutValueSlots != 0 || abi.contract.ErrorValueSlots != 1 ||
		abi.contract.StatusSlot != abi.contract.ResultSlotCount-1 ||
		len(abi.contract.ResultSlots) != abi.contract.ResultSlotCount ||
		instr.RetSlots != abi.contract.ResultSlotCount ||
		instr.ArgSlots != physicalParamSlots(sig.ParamSlots, abi) ||
		instr.CallABIDigest != abi.contract.Digest ||
		instr.LogicalCallABIDigest != abi.contract.LogicalDigest {
		return false
	}
	byPath = make(map[string]canonicalReleaseLeaf, len(binding.leaves))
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
			if valueOffset >= result.SlotCount {
				return false
			}
			destination = rootBase + valueOffset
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
			relative, scoped := strings.CutPrefix(path, field.Name+".")
			leaf, exact := byPath[relative]
			if !scoped || !exact || tokens[relative] {
				return false
			}
			destination = leaf.tokenLocal
			tokens[relative] = true
		case callabi.LinuxX64SlotErrorValueV2, callabi.LinuxX64SlotStatusV2:
			continue
		default:
			return false
		}
		if !canonicalThrowingIslandResultStoredV2(
			fn,
			index,
			canonicalReleaseBinding{local: destination, slots: 1},
			ir.IRIslandResultPlanV2{
				Slot: slot.Slot, StatusSlot: abi.contract.StatusSlot,
			},
		) {
			return false
		}
	}
	return values == result.SlotCount && valueOffset == result.SlotCount &&
		len(tokens) == len(binding.leaves)
}

func releaseDescriptorByIDV12(
	descriptors []releasecontract.ReleaseDescriptorV1,
	id string,
) releasecontract.ReleaseDescriptorV1 {
	for _, descriptor := range descriptors {
		if descriptor.ID == id {
			return descriptor
		}
	}
	return releasecontract.ReleaseDescriptorV1{}
}
