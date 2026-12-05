package memrt

import (
	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

// BuildLinuxX64IslandBootstrapObject reuses the canonical directory binder,
// restricted to Island. Selection never imports the Kernel maintenance unit.
// Executable identity and entry-stub placement, not this builder, grant trust.
func BuildLinuxX64IslandBootstrapObject() (*tobj.Object, error) {
	return linuxX64IslandBootstrapObject()
}

var linuxX64IslandBootstrapObject = tobj.CacheObject(buildLinuxX64IslandBootstrapObject)

func buildLinuxX64IslandBootstrapObject() (*tobj.Object, error) {
	e := &x64.Emitter{}
	var relocs []tobj.Reloc
	rootAt := emitMemoryRuntimeTypedOwnerBindV1(maintenanceRuntimeEmitterV1{
		e: e, relocations: &relocs, islandOnly: true,
	})
	relocs = append(relocs, tobj.Reloc{Kind: tobj.RelocDataDisp32, At: uint32(rootAt),
		Name: runtimeabi.MemoryRuntimePrivateProcessRootRelocationV1})
	profile, err := tobj.NewObjectRequirementProfileV1("linux-x64", islandConsumerRequirementsV2)
	if err != nil {
		return nil, err
	}
	contract := runtimeabi.MemoryRuntimeIslandOwnerBindContractV1()
	return &tobj.Object{
		Target: "linux-x64", Module: runtimeabi.MemoryRuntimeIslandBootstrapModuleV1,
		Code: e.Buf, Relocs: relocs, RequirementProfile: &profile,
		Symbols: []tobj.Symbol{{
			Name: contract.Name, Section: tobj.SymbolSectionCodeV1, HasSignature: true,
			ParamSlots: contract.ParamSlots, ReturnSlots: contract.ReturnSlots,
			HasContractDigest: true, ContractDigest: contract.Digest,
			HasCallABIDigest: true, CallABIDigest: contract.PhysicalDigest,
		}},
	}, nil
}
