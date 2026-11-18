package lower

import (
	"strings"

	"tetra_language/compiler/internal/callabi"
	"tetra_language/compiler/internal/ir"
	"tetra_language/compiler/internal/semantics"
)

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
