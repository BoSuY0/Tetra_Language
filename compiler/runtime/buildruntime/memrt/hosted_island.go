package memrt

import (
	"crypto/sha256"
	"encoding/binary"
	"fmt"

	"tetra_language/compiler/ir/format/tobj"
	"tetra_language/compiler/runtime/runtimeabi"
)

var buildHostedIslandMemory = tobj.CacheObject(
	(memoryProviderBuilder{hosted: true, hostedIsland: true}).buildDomainMoveCandidateObject,
)

// BuildLinuxX64HostedIslandObject is for dynamic executables that use Islands.
// Its private arena is demand-paged NOBITS storage. Initialization writes only
// the header. The executable linker authenticates this variant separately.
func BuildLinuxX64HostedIslandObject() (*tobj.Object, error) {
	return buildHostedIslandMemory()
}

func configureHostedIslandLifecycle(regions *memoryRuntimeLifecycleRegions) error {
	if linuxX64MemoryLifecycleBSSBytes%linuxX64MemoryIslandHeaderBytes != 0 ||
		runtimeabi.MemoryTypedOwnerIslandMappingBytesV2%linuxX64MemoryIslandHeaderBytes != 0 {
		return fmt.Errorf("hosted Island storage must occupy whole pages")
	}
	profile, err := tobj.NewObjectRequirementProfileV1("linux-x64", islandConsumerRequirementsV2)
	if err != nil {
		return err
	}
	var layout, backing [32]byte
	for _, row := range profile.Rows {
		switch row.Kind {
		case tobj.ObjectContractIslandLayoutV1:
			layout = row.Digest
		case tobj.ObjectContractIslandBackingProviderV1:
			backing = row.Digest
		}
	}
	if layout == ([32]byte{}) || backing == ([32]byte{}) {
		return fmt.Errorf("hosted Island configuration lacks its layout or backing identity")
	}
	p := regions.rdata[linuxX64MemoryLifecycleProfileOffset:][:linuxX64MemoryLifecycleProfileBytes]
	c := regions.rdata[linuxX64MemoryLifecycleConfigurationOffset:]
	c = c[:linuxX64MemoryLifecycleConfigurationBytes]
	binary.LittleEndian.PutUint32(p[linuxX64MemoryLifecycleProfileExpectedBoundMaskOffset:],
		linuxX64MemoryIslandOwnerClassBit)
	binary.LittleEndian.PutUint64(c[linuxX64MemoryLifecycleConfigurationExpectedBoundMaskOffset:],
		linuxX64MemoryIslandOwnerClassBit)
	binary.LittleEndian.PutUint64(c[linuxX64MemoryLifecycleConfigurationIslandVirtualCapOffset:],
		linuxX64MemoryRootIslandDebugVirtualCap)
	copy(c[linuxX64MemoryLifecycleConfigurationIslandLayoutDigestOffset:], layout[:])
	copy(c[linuxX64MemoryLifecycleConfigurationIslandProviderDigestOffset:], backing[:])
	regions.profileDigest = sha256.Sum256(p)
	regions.configurationDigest = sha256.Sum256(c)
	return nil
}

// emitHostedIslandArenaInit preserves rdi (the root). It returns the patch
// location of the private binder call. The caller has not published admission.
func emitHostedIslandArenaInit(ctx memoryRuntimeLifecycleEmitter) int {
	e := ctx.e
	const descriptorBytes = runtimeabi.MemoryTypedOwnerDirectoryEntryBytesV2
	const island = runtimeabi.MemoryTypedOwnerResolverIslandV2
	owner, ok := runtimeabi.MemoryTypedOwnerArenaDescriptorForClassV2(island, 1)
	if !ok {
		panic("missing hosted Island owner shape")
	}
	emitMemoryRuntimeLifecycleRecordToR11(e, ctx.relocs, linuxX64MemoryLifecycleConfigurationOffset)
	emitFreezeCopy(e, freezeRegRdi, linuxX64MemoryRootIslandLayoutDigestOffset,
		memoryRuntimeLifecycleRecordReg, linuxX64MemoryLifecycleConfigurationIslandLayoutDigestOffset,
		32)
	emitFreezeCopy(e, freezeRegRdi, linuxX64MemoryRootIslandBackingProviderDigestOffset,
		memoryRuntimeLifecycleRecordReg,
		linuxX64MemoryLifecycleConfigurationIslandProviderDigestOffset, 32)
	emitFreezeStoreQword(e, freezeRegRdi, linuxX64MemoryRootExpectedDirectoryBoundMaskOffset,
		linuxX64MemoryIslandOwnerClassBit)
	e.PushRdi()
	e.SubRspImm32(descriptorBytes)
	emitMemoryRuntimeLifecycleRegionToRax(e, ctx.relocs, linuxX64MemoryLifecycleBSSBytes)
	e.MovRdiRax()
	for _, field := range []struct {
		offset int
		value  uint32
	}{
		{0, 1}, {4, linuxX64MemoryIslandHeaderBytes}, {8, uint32(island)},
		{12, owner.RowBytes}, {16, owner.RowCount}, {64, dynamicOwnerFreeNextOffset(island)},
	} {
		emitFreezeStoreDwordImm(e, freezeRegRdi, field.offset, field.value)
	}
	emitFreezeStoreQword(e, freezeRegRdi, linuxX64MemoryIslandHeaderGenerationOffset,
		owner.ArenaGeneration)
	emitHostedIslandDigestCopy(ctx, tobj.ObjectContractIslandLayoutV1,
		freezeRegRdi, linuxX64MemoryIslandHeaderLayoutDigestOffset)

	for _, field := range []struct {
		offset int
		value  uint32
	}{
		{0, runtimeabi.MemoryTypedOwnerDirectoryABIVersionV2}, {4, descriptorBytes},
		{8, uint32(island)}, {12, owner.OwnerKindMask},
		{32, owner.ArenaBytes}, {36, owner.RowBytes}, {40, owner.RowCount}, {44, owner.StateOffset},
		{48, owner.GenerationOffset}, {52, owner.DomainOffset}, {56, owner.AuthorityOffset},
		{60, owner.ResolverProfile},
	} {
		emitFreezeStoreDwordImm(e, freezeRegRsp, field.offset, field.value)
	}
	emitFreezeLeaReg(e, freezeRegRax, freezeRegRdi, linuxX64MemoryIslandHeaderBytes)
	emitFreezeStoreRax(e, freezeRegRsp, 16)
	emitFreezeStoreQword(e, freezeRegRsp, 24, owner.ArenaGeneration)
	emitHostedIslandDigestCopy(ctx, tobj.ObjectContractIslandOwnerLayoutV1, freezeRegRsp, 64)
	emitFreezeMovReg64(e, freezeRegRdi, freezeRegRsp)
	e.MovEsiImm32(descriptorBytes)
	bindAt := e.CallRel32()
	e.TestRaxRax()
	ready := e.JzRel32()
	emitMemoryRuntimeLifecycleFatal(e)
	patchMemoryRuntimeJump(e, ready, len(e.Buf))
	e.AddRspImm32(descriptorBytes)
	e.PopRdi()
	return bindAt
}

func emitHostedIslandDigestCopy(
	ctx memoryRuntimeLifecycleEmitter, kind tobj.ObjectContractKindV1, dst sha256Reg, offset int,
) {
	at := ctx.e.LeaRdxRipDisp()
	*ctx.relocs = append(*ctx.relocs, tobj.Reloc{
		Kind: tobj.RelocRDataDisp32, At: uint32(at), Name: tobj.ObjectContractKindSymbolV1(kind),
	})
	emitFreezeCopy(ctx.e, dst, offset, freezeRegRdx, 0, 32)
}

// Release the arena after Memory has unmapped every retained backing. Unlike
// the static trust product there is no external owner or handoff for this arena.
func emitHostedIslandArenaRelease(ctx memoryRuntimeLifecycleEmitter) {
	e := ctx.e
	emitMemoryRuntimeLifecycleRegionToRax(e, ctx.relocs, linuxX64MemoryLifecycleBSSBytes)
	e.MovRdiRax()
	e.MovEsiImm32(runtimeabi.MemoryTypedOwnerIslandMappingBytesV2)
	e.MovEaxImm32(linuxSysMunmap)
	e.Syscall()
}
