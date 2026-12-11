package driver

import (
	"crypto/sha256"
	"encoding/binary"

	"tetra_language/compiler/ir/callabi"
	"tetra_language/compiler/ir/format/tobj"
	"tetra_language/compiler/ir/lower"
	"tetra_language/compiler/ir/model"
	"tetra_language/compiler/ir/physicalabi"
	"tetra_language/compiler/link/linker"
	"tetra_language/compiler/sema/semantics"
)

const brokerEntryName = "__tetra_broker_entry"

// A static, broker-only program has one immutable descriptor. Bind it to the
// validated broker (including its purpose and sink registries) and main. This
// descriptor conveys no consent: the gate must consume a real grant on entry
// to every consent-protected function. Surface uses its own live registry.
func (native nativeBuildTarget) brokerEntry(
	objects []*Object, main string, provider *Object,
) (*Object, error) {
	slots, err := linker.BrokerEntrySlots(objects, main)
	if err != nil || slots == 0 {
		return nil, err
	}
	h := sha256.New()
	h.Write([]byte("tetra.broker.context.v1\x00" + main + "\x00"))
	for _, data := range [][]byte{provider.Code, provider.RData} {
		sum := sha256.Sum256(data)
		h.Write(sum[:])
	}
	digest := h.Sum(nil)
	context := callabi.PrivacyCallContextV1{
		DescriptorHandle: 1<<32 | 1,
		RegistryHandle:   callabi.PrivacyRegistryHandleV1, RegistryGeneration: 1,
	}
	for i := range context.DescriptorDigestQwords {
		context.DescriptorDigestQwords[i] = binary.LittleEndian.Uint64(digest[i*8:])
	}
	if err := callabi.ValidatePrivacyCallContextV1(context); err != nil {
		return nil, err
	}
	params := slots - callabi.LinuxX64PrivacyContextSlotCountV3
	entry := ir.IRFunc{
		Name: brokerEntryName, ParamSlots: params, LocalSlots: params, ReturnSlots: 1,
	}
	if params != 0 {
		abi, err := physicalabi.DeriveLinuxX64FunctionV3(entry.Name, semantics.FuncSig{
			ReturnType: "i32", ReturnSlots: 1, ReturnRegionParam: -1, ReturnResourceParam: -1,
			Effects: []string{"mem"},
		}, map[string]*semantics.TypeInfo{"i32": {SlotCount: 1}})
		if err != nil {
			return nil, err
		}
		entry.RequiresContractDigest = true
		entry.ContractDigest = abi.LogicalFunctionContractDigest
		entry.RequiresCallABIDigest = true
		entry.CallABIDigest = abi.PhysicalDigest
		entry.LogicalCallABIDigest = abi.LogicalDigest
		entry.RequiresMemDomain = true
		entry.MemoryDomainLocal = abi.MemoryDomainSlot
		entry.AllocatorAuthorityLocal = abi.AllocatorAuthoritySlot
		entry.SourceValueBaseLocal = abi.SourceValueBaseSlot
	}
	for slot := 0; slot < params; slot++ {
		entry.Instrs = append(entry.Instrs, ir.IRInstr{Kind: ir.IRLoadLocal, Local: slot})
	}
	words := []uint64{context.DescriptorHandle, context.RegistryHandle,
		context.RegistryGeneration, context.Ordinal}
	for _, word := range append(words, context.DescriptorDigestQwords[:]...) {
		entry.Instrs = append(entry.Instrs, ir.IRInstr{Kind: ir.IRConstI64, Imm64: word})
	}
	entry.Instrs = append(entry.Instrs,
		ir.IRInstr{Kind: ir.IRCall, Name: main, ArgSlots: slots, RetSlots: 1},
		ir.IRInstr{Kind: ir.IRReturn})
	if err := lower.VerifyFunc(entry); err != nil {
		return nil, err
	}
	obj, err := native.codegen([]ir.IRFunc{entry}, nil)
	if err != nil {
		return nil, err
	}
	obj.Target, obj.Module = native.triple, brokerEntryName
	if err := attestCompilerGeneratedNativeObject(native, obj); err != nil {
		return nil, err
	}
	err = finalizeCompilerGeneratedObjectsV9([]*Object{obj}, native.triple,
		tobj.ObjectRequirementUsesPrivacyV1)
	return obj, err
}
