package memrt

import (
	"bytes"
	"fmt"

	"tetra_language/compiler/codegen/backend/x64"
	"tetra_language/compiler/ir/format/tobj"
	"tetra_language/compiler/runtime/runtimeabi"
)

// BuildLinuxX64IslandBackingObject constructs the sealed companion's native
// payload. Construction alone does not authorize private-root access. Runtime
// selection and the linker bind this exact object, its exact Island consumer
// and the full Memory provider before executable placement.
func BuildLinuxX64IslandBackingObject() (*tobj.Object, error) {
	return linuxX64IslandBackingObject()
}

// BuildLinuxX64HostedIslandBackingObject uses the hosted main worker instead
// of accessing the system thread pointer. The linker pins this variant.
func BuildLinuxX64HostedIslandBackingObject() (*tobj.Object, error) {
	return linuxX64HostedIslandBackingObject()
}

var linuxX64IslandBackingObject = tobj.CacheObject(
	func() (*tobj.Object, error) { return buildLinuxX64IslandBackingObject(false) },
)
var linuxX64HostedIslandBackingObject = tobj.CacheObject(
	func() (*tobj.Object, error) { return buildLinuxX64IslandBackingObject(true) },
)

func buildLinuxX64IslandBackingObject(hosted bool) (*tobj.Object, error) {
	e := &x64.Emitter{}
	var symbols []tobj.Symbol
	var relocs []tobj.Reloc
	for index, contract := range runtimeabi.MemoryRuntimeIslandBackingSymbolContractsV1() {
		symbols = append(symbols, tobj.Symbol{
			Name: contract.Name, Section: tobj.SymbolSectionCodeV1, Offset: uint32(len(e.Buf)),
			HasSignature: true, ParamSlots: contract.ParamSlots, ReturnSlots: contract.ReturnSlots,
			HasContractDigest: true, ContractDigest: contract.Digest,
		})
		emitIslandBackingV1(islandBackingEmitterV1{
			e: e, closing: index == 1, hosted: hosted,
			loadRoot: func() {
				at := emitLinuxX64MemoryRootAddress(e)
				relocs = append(relocs, tobj.Reloc{
					Kind: tobj.RelocDataDisp32, At: uint32(at),
					Name: runtimeabi.MemoryRuntimePrivateProcessRootRelocationV1,
				})
			},
		})
	}
	profile, err := tobj.NewObjectRequirementProfileV1("linux-x64",
		tobj.ObjectRequirementUsesMemoryV1|tobj.ObjectRequirementOwnerIslandV1|
			tobj.ObjectRequirementIslandBackingV1)
	if err != nil {
		return nil, err
	}
	object := &tobj.Object{Target: "linux-x64", Module: runtimeabi.MemoryRuntimeIslandBackingModuleV1,
		Code: e.Buf, Symbols: symbols, Relocs: relocs, RequirementProfile: &profile}
	if err := ValidateIslandBackingObject(object); err != nil {
		return nil, err
	}
	return object, nil
}

// ValidateIslandBackingObject checks the closed symbol, physical-call and
// requirement shape. Executable-byte identity is an additional trust check,
// not something a module name or this shape validator can grant.
func ValidateIslandBackingObject(object *tobj.Object) error {
	if object == nil || object.Target != "linux-x64" ||
		object.Module != runtimeabi.MemoryRuntimeIslandBackingModuleV1 {
		return fmt.Errorf("ISLANDBACKING3001 invalid backing object identity")
	}
	contracts := runtimeabi.MemoryRuntimeIslandBackingSymbolContractsV1()
	if len(object.Symbols) != 2 || len(object.Code) == 0 || len(object.Relocs) != 2 ||
		len(object.Data) != 0 || len(object.RData) != 0 || object.BSSBytes != 0 ||
		object.BSSAlign != 0 || object.RDataAlign != 0 {
		return fmt.Errorf("ISLANDBACKING3002 backing object is not the two-symbol companion")
	}
	for index, contract := range contracts {
		symbol := object.Symbols[index]
		if symbol.Name != contract.Name || symbol.Section != tobj.SymbolSectionCodeV1 ||
			!symbol.HasSignature || symbol.ParamSlots != contract.ParamSlots ||
			symbol.ReturnSlots != contract.ReturnSlots || !symbol.HasContractDigest ||
			symbol.ContractDigest != contract.Digest || uint64(symbol.Offset) >= uint64(len(object.Code)) ||
			(index == 0 && symbol.Offset != 0) || (index == 1 && symbol.Offset == 0) {
			return fmt.Errorf("ISLANDBACKING3003 backing symbol %d violates its exact ABI", index)
		}
	}
	profile := object.RequirementProfile
	if profile == nil || profile.Target != "linux-x64" || len(profile.Rows) != 18 ||
		profile.Requirements != tobj.ObjectRequirementUsesMemoryV1|
			tobj.ObjectRequirementOwnerIslandV1|tobj.ObjectRequirementIslandBackingV1 {
		return fmt.Errorf("ISLANDBACKING3004 backing object lacks its exact 18-row closure")
	}
	if err := tobj.ValidateObjectRequirementProfileV1(*profile); err != nil {
		return fmt.Errorf("ISLANDBACKING3004 backing requirement closure: %w", err)
	}
	for index, relocation := range object.Relocs {
		rootLoad := runtimeabi.MemoryRuntimePrivateProcessRootLoadV1()
		start, end := object.Symbols[index].Offset, uint32(len(object.Code))
		if index == 0 {
			end = object.Symbols[1].Offset
		}
		if relocation.Kind != tobj.RelocDataDisp32 ||
			relocation.Name != runtimeabi.MemoryRuntimePrivateProcessRootRelocationV1 ||
			relocation.Addend != 0 || uint64(relocation.At) < uint64(start)+3 ||
			uint64(relocation.At)-3+uint64(len(rootLoad)) > uint64(end) ||
			!bytes.Equal(object.Code[relocation.At-3:relocation.At-3+uint32(len(rootLoad))], rootLoad) {
			return fmt.Errorf("ISLANDBACKING3005 backing root binding %d is invalid", index)
		}
	}
	return nil
}
