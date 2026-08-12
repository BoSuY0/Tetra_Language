package memrt

import (
	"fmt"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

// BuildLinuxX64MaintenanceObject builds only the separately selected Kernel
// extension namespace.  It never changes the frozen eighteen-symbol provider
// set selected by the __tetra_memory_ prefix.
func BuildLinuxX64MaintenanceObject() (*tobj.Object, error) {
	contracts := runtimeabi.MemoryRuntimeMaintenanceSymbolContractsV1()
	if len(contracts) != 2 {
		return nil, fmt.Errorf("MEMRT3001 maintenance contract must contain two symbols")
	}
	emitter := &x64.Emitter{}
	symbols := make([]tobj.Symbol, 0, len(contracts))
	for _, contract := range contracts {
		if !contract.HasExactABI() {
			return nil, fmt.Errorf("MEMRT3002 maintenance contract %q is not exact", contract.Name)
		}
		symbols = append(symbols, tobj.Symbol{
			Name: contract.Name, Section: tobj.SymbolSectionCodeV1,
			Offset: uint32(len(emitter.Buf)), HasSignature: true,
			ParamSlots: contract.ParamSlots, ReturnSlots: contract.ReturnSlots,
			HasContractDigest: true, ContractDigest: contract.Digest,
		})
		switch contract.Name {
		case runtimeabi.MemoryRuntimeWorkerMaintenanceV1Symbol:
			emitMemoryRuntimeWorkerMaintenanceV1(emitter)
		case runtimeabi.MemoryRuntimeTypedOwnerBindV1Symbol:
			emitMemoryRuntimeTypedOwnerBindV1(emitter)
		default:
			return nil, fmt.Errorf("MEMRT3003 unknown maintenance symbol %q", contract.Name)
		}
	}
	profile, err := tobj.NewObjectRequirementProfileV1(
		"linux-x64",
		tobj.ObjectRequirementKernelMemrtV1,
	)
	if err != nil {
		return nil, err
	}
	object := &tobj.Object{
		Target: "linux-x64", Module: runtimeabi.MemoryRuntimeMaintenanceModuleV1,
		Code: emitter.Buf, Symbols: symbols, RequirementProfile: &profile,
	}
	if err := ValidateMaintenanceObject(object); err != nil {
		return nil, err
	}
	return object, nil
}

// The public companion entry performs the complete contract-level argument
// and current-worker authentication before reporting bounded work.  The
// remote-drain mutation is linked by the Kernel integration phase; until that
// selector is present, a requested drain returns BUSY instead of fabricating
// progress or touching an unauthenticated provider root.
func emitMemoryRuntimeWorkerMaintenanceV1(e *x64.Emitter) {
	e.Emit(0xfc) // cld
	e.TestRdiRdi()
	invalidPatches := []int{e.JzRel32()}
	e.Emit(0x48, 0xf7, 0xc7, 0xff, 0x01, 0x00, 0x00) // test rdi, 511
	invalidPatches = append(invalidPatches, e.JnzRel32())
	e.CmpRsiImm32(1)
	invalidPatches = append(invalidPatches, e.JlRel32())
	e.CmpRsiImm32(64)
	invalidPatches = append(invalidPatches, e.JgRel32())
	e.CmpRdxImm32(1)
	invalidPatches = append(invalidPatches, e.JaRel32())
	e.MovRaxFromRdiDisp(linuxX64MemoryWorkerSelfOffset)
	e.CmpRaxRdi()
	notAttachedPatches := []int{e.JnzRel32()}
	e.MovEaxFromRdiDisp(linuxX64MemoryWorkerControlOffset)
	e.Emit(0x83, 0xe0, 0x03) // and eax, state mask
	e.CmpEaxImm32(int32(linuxX64MemoryWorkerStateActive))
	notAttachedPatches = append(notAttachedPatches, e.JnzRel32())
	e.TestRdxRdx()
	noDrainAt := e.JzRel32()
	// A Kernel-selected drain helper is required before mutation is legal.
	emitMemoryMaintenanceStatusV1(e, runtimeabi.MemoryRuntimeV2StatusBusy)
	busyDoneAt := e.JmpRel32()

	noDrainOff := len(e.Buf)
	emitMemoryMaintenanceStatusV1(e, runtimeabi.MemoryRuntimeV2StatusOK)
	noDrainDoneAt := e.JmpRel32()

	notAttachedOff := len(e.Buf)
	emitMemoryMaintenanceStatusV1(e, runtimeabi.MemoryRuntimeV2StatusWorkerNotAttached)
	notAttachedDoneAt := e.JmpRel32()

	invalidOff := len(e.Buf)
	emitMemoryMaintenanceStatusV1(e, runtimeabi.MemoryRuntimeV2StatusInvalidArgument)
	doneOff := len(e.Buf)
	patchMemoryRuntimeJump(e, noDrainAt, noDrainOff)
	for _, at := range invalidPatches {
		patchMemoryRuntimeJump(e, at, invalidOff)
	}
	for _, at := range notAttachedPatches {
		patchMemoryRuntimeJump(e, at, notAttachedOff)
	}
	for _, at := range []int{busyDoneAt, noDrainDoneAt, notAttachedDoneAt} {
		patchMemoryRuntimeJump(e, at, doneOff)
	}
}

func emitMemoryMaintenanceStatusV1(
	e *x64.Emitter,
	status runtimeabi.MemoryRuntimeV2StatusCode,
) {
	e.MovEaxImm32(uint32(status))
	e.XorEdxEdx()
	e.Ret()
}

// typed_owner_bind copies exactly 96 bytes before examining any descriptor
// field.  The actual EMPTY->BINDING->ACTIVE publication needs the selected
// full-provider root, so an otherwise valid descriptor reports BUSY until the
// Kernel integration selector supplies that single authority.
func emitMemoryRuntimeTypedOwnerBindV1(e *x64.Emitter) {
	e.Emit(0xfc) // cld
	e.TestRdiRdi()
	invalidPatches := []int{e.JzRel32()}
	e.Emit(0x48, 0xf7, 0xc7, 0x07, 0x00, 0x00, 0x00) // test rdi, 7
	invalidPatches = append(invalidPatches, e.JnzRel32())
	e.CmpRsiImm32(96)
	invalidPatches = append(invalidPatches, e.JnzRel32())
	e.PushRbp()
	e.MovRbpRsp()
	e.SubRspImm32(96)
	for offset := int32(0); offset < 96; offset += 8 {
		e.MovRaxFromRdiDisp(offset)
		e.MovMem64RbpDispRax(-96 + offset)
	}
	e.MovEaxFromRbpDisp(-96)
	e.CmpEaxImm32(2)
	invalidFramePatches := []int{e.JnzRel32()}
	e.MovEaxFromRbpDisp(-92)
	e.CmpEaxImm32(96)
	invalidFramePatches = append(invalidFramePatches, e.JnzRel32())
	e.MovEaxFromRbpDisp(-88)
	e.CmpEaxImm32(1)
	invalidFramePatches = append(invalidFramePatches, e.JlRel32())
	e.CmpEaxImm32(6)
	invalidFramePatches = append(invalidFramePatches, e.JgRel32())
	e.MovEaxImm32(uint32(runtimeabi.MemoryRuntimeV2StatusBusy))
	e.Leave()
	e.Ret()
	invalidFrameOff := len(e.Buf)
	e.MovEaxImm32(uint32(runtimeabi.MemoryRuntimeV2StatusInvalidArgument))
	e.Leave()
	e.Ret()
	invalidOff := len(e.Buf)
	e.MovEaxImm32(uint32(runtimeabi.MemoryRuntimeV2StatusInvalidArgument))
	e.Ret()
	for _, at := range invalidPatches {
		patchMemoryRuntimeJump(e, at, invalidOff)
	}
	for _, at := range invalidFramePatches {
		patchMemoryRuntimeJump(e, at, invalidFrameOff)
	}
}

func ValidateMaintenanceObject(object *tobj.Object) error {
	if object == nil || object.Target != "linux-x64" ||
		object.Module != runtimeabi.MemoryRuntimeMaintenanceModuleV1 {
		return fmt.Errorf("MEMRT3004 invalid maintenance object identity")
	}
	contracts := runtimeabi.MemoryRuntimeMaintenanceSymbolContractsV1()
	if len(object.Symbols) != len(contracts) || len(object.Code) == 0 {
		return fmt.Errorf("MEMRT3005 maintenance object is not the exact two-symbol provider")
	}
	for index, contract := range contracts {
		symbol := object.Symbols[index]
		if symbol.Name != contract.Name || symbol.Section != tobj.SymbolSectionCodeV1 ||
			!symbol.HasSignature || symbol.ParamSlots != contract.ParamSlots ||
			symbol.ReturnSlots != contract.ReturnSlots || !symbol.HasContractDigest ||
			symbol.ContractDigest != contract.Digest {
			return fmt.Errorf("MEMRT3006 maintenance symbol %q does not match its exact ABI", contract.Name)
		}
	}
	if object.RequirementProfile == nil ||
		!object.RequirementProfile.HasRequirement(tobj.ObjectRequirementKernelMemrtV1) {
		return fmt.Errorf("MEMRT3007 maintenance object lacks its typed Kernel memrt requirement")
	}
	return tobj.ValidateObjectRequirementProfileV1(*object.RequirementProfile)
}
