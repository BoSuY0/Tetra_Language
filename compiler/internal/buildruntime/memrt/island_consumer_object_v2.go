package memrt

import (
	"bytes"
	"fmt"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

// BuildLinuxX64IslandConsumerObject emits the complete source-operation
// payload. This is not selection or private-root authority. The linker must
// authenticate this exact consumer, the backing companion and the full Memory
// provider together before a source lowering can select any of these entries.
func BuildLinuxX64IslandConsumerObject() (*tobj.Object, error) {
	return linuxX64IslandConsumerObject()
}

var linuxX64IslandConsumerObject = tobj.CacheObject(buildLinuxX64IslandConsumerObject)

func buildLinuxX64IslandConsumerObject() (*tobj.Object, error) {
	e := &x64.Emitter{}
	var symbols []tobj.Symbol
	var relocs []tobj.Reloc
	loadRoot := func() {
		at := emitLinuxX64MemoryRootAddress(e)
		relocs = append(relocs, tobj.Reloc{Kind: tobj.RelocDataDisp32, At: uint32(at),
			Name: runtimeabi.MemoryRuntimePrivateProcessRootRelocationV1})
	}
	call := func(name string) {
		at := e.CallRel32()
		relocs = append(relocs, tobj.Reloc{Kind: tobj.RelocCallRel32, At: uint32(at), Name: name})
	}
	for _, contract := range runtimeabi.MemoryRuntimeIslandConsumerSymbolContractsV2() {
		symbols = append(symbols, tobj.Symbol{
			Name: contract.Name, Section: tobj.SymbolSectionCodeV1, Offset: uint32(len(e.Buf)),
			HasSignature: true, ParamSlots: contract.ParamSlots, ReturnSlots: contract.ReturnSlots,
			HasContractDigest: true, ContractDigest: contract.Digest,
			HasCallABIDigest: true, CallABIDigest: contract.PhysicalDigest,
		})
		switch contract.Name {
		case runtimeabi.MemoryRuntimeIslandNewV2Symbol, runtimeabi.MemoryRuntimeIslandNewDebugV2Symbol:
			emitIslandNewV2(islandNewEmitterV2{e: e, loadRoot: loadRoot, call: call,
				debug: contract.Name == runtimeabi.MemoryRuntimeIslandNewDebugV2Symbol})
		case runtimeabi.MemoryRuntimeIslandCloseRetryV2Symbol:
			emitIslandCloseRetryV2(e, loadRoot, call)
		default:
			emitIslandOperationV2(islandOperationEmitterV2{e: e, loadRoot: loadRoot, call: call,
				reset: contract.Name == runtimeabi.MemoryRuntimeIslandResetV2Symbol,
				drop:  contract.Name == runtimeabi.MemoryRuntimeIslandDropV2Symbol})
		}
	}
	profile, err := tobj.NewObjectRequirementProfileV1("linux-x64", islandConsumerRequirementsV2)
	if err != nil {
		return nil, err
	}
	object := &tobj.Object{Target: "linux-x64", Module: runtimeabi.MemoryRuntimeIslandConsumerModuleV2,
		Code: e.Buf, Symbols: symbols, Relocs: relocs, RequirementProfile: &profile}
	if err := ValidateIslandConsumerObject(object); err != nil {
		return nil, err
	}
	return object, nil
}

const islandConsumerRequirementsV2 = tobj.ObjectRequirementUsesMemoryV1 |
	tobj.ObjectRequirementOwnerIslandV1 | tobj.ObjectRequirementIslandBackingV1

// This validator proves the closed entry, call and requirement shape only.
// Executable-byte identity and same-link-unit closure are additional trust
// checks; neither this validator nor a module name authorizes private imports.
func ValidateIslandConsumerObject(object *tobj.Object) error {
	if object == nil || object.Target != "linux-x64" ||
		object.Module != runtimeabi.MemoryRuntimeIslandConsumerModuleV2 {
		return fmt.Errorf("ISLANDCONSUMER3001 invalid consumer object identity")
	}
	contracts := runtimeabi.MemoryRuntimeIslandConsumerSymbolContractsV2()
	if len(object.Symbols) != len(contracts) || len(object.Code) == 0 || len(object.Relocs) != 15 ||
		len(object.Data) != 0 || len(object.RData) != 0 || object.BSSBytes != 0 ||
		object.BSSAlign != 0 || object.RDataAlign != 0 {
		return fmt.Errorf("ISLANDCONSUMER3002 consumer is not the closed six-entry object")
	}
	for index, contract := range contracts {
		symbol := object.Symbols[index]
		if symbol.Name != contract.Name || symbol.Section != tobj.SymbolSectionCodeV1 ||
			!symbol.HasSignature || symbol.ParamSlots != contract.ParamSlots ||
			symbol.ReturnSlots != contract.ReturnSlots || !symbol.HasContractDigest ||
			symbol.ContractDigest != contract.Digest || !symbol.HasCallABIDigest ||
			symbol.CallABIDigest != contract.PhysicalDigest ||
			uint64(symbol.Offset) >= uint64(len(object.Code)) || (index == 0 && symbol.Offset != 0) ||
			(index > 0 && symbol.Offset <= object.Symbols[index-1].Offset) {
			return fmt.Errorf("ISLANDCONSUMER3003 consumer entry %d violates its exact ABI", index)
		}
	}
	profile := object.RequirementProfile
	if profile == nil || profile.Target != "linux-x64" || len(profile.Rows) != 18 ||
		profile.Requirements != islandConsumerRequirementsV2 {
		return fmt.Errorf("ISLANDCONSUMER3004 consumer lacks its exact 18-row closure")
	}
	if err := tobj.ValidateObjectRequirementProfileV1(*profile); err != nil {
		return fmt.Errorf("ISLANDCONSUMER3004 consumer requirement closure: %w", err)
	}
	return validateIslandConsumerRelocationsV2(object)
}

func validateIslandConsumerRelocationsV2(object *tobj.Object) error {
	root := runtimeabi.MemoryRuntimePrivateProcessRootRelocationV1
	open := runtimeabi.MemoryRuntimeDomainOpenV2Symbol
	close := runtimeabi.MemoryRuntimeDomainCloseV2Symbol
	backingOpen := runtimeabi.MemoryRuntimeIslandBackingOpenV1Symbol
	backingClose := runtimeabi.MemoryRuntimeIslandBackingCloseV1Symbol
	// Physical order includes constructor rollback before its normal body.
	imports := [][]string{{root, close, open, backingOpen}, {root, close, open, backingOpen},
		{root}, {root}, {root, close, backingClose}, {root, backingClose}}
	next := 0
	for index, names := range imports {
		start, end := uint64(object.Symbols[index].Offset), uint64(len(object.Code))
		if index+1 < len(object.Symbols) {
			end = uint64(object.Symbols[index+1].Offset)
		}
		previousEnd := start
		for _, name := range names {
			reloc := object.Relocs[next]
			next++
			at := uint64(reloc.At)
			if reloc.Name != name || reloc.Addend != 0 || at < previousEnd+1 || at+4 > end {
				return fmt.Errorf(
					"ISLANDCONSUMER3005 consumer relocation %d has invalid identity or bounds", next-1)
			}
			if name == root {
				load := runtimeabi.MemoryRuntimePrivateProcessRootLoadV1()
				if reloc.Kind != tobj.RelocDataDisp32 || at < start+3 || at-3+uint64(len(load)) > end ||
					!bytes.Equal(object.Code[at-3:at-3+uint64(len(load))], load) {
					return fmt.Errorf(
						"ISLANDCONSUMER3005 consumer entry %d has an invalid private-root load", index)
				}
				previousEnd = at - 3 + uint64(len(load))
			} else {
				if reloc.Kind != tobj.RelocCallRel32 || object.Code[at-1] != 0xe8 ||
					!bytes.Equal(object.Code[at:at+4], []byte{0, 0, 0, 0}) {
					return fmt.Errorf("ISLANDCONSUMER3005 consumer entry %d has an invalid direct call", index)
				}
				previousEnd = at + 4
			}
		}
	}
	return nil
}
