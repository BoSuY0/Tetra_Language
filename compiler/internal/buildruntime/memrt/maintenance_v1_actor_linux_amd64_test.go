//go:build linux && amd64

package memrt

import (
	"encoding/binary"
	"fmt"
	"testing"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

const actorBindGenerationForTest = uint64(0x100000007)

const (
	testRegRbx = 3
	testRegR12 = 12
	testRegR13 = 13
	testRegR14 = 14
	testRegR15 = 15
)

func emitTestMovRegReg(e *x64.Emitter, dst, src byte) {
	e.Emit(0x48|(src>>3)<<2|(dst>>3), 0x89, 0xc0|(src&7)<<3|(dst&7))
}

type actorBindMutationForTest struct {
	name, target string
	offset       int32
	value        uint64
	status       runtimeabi.MemoryRuntimeV2StatusCode
}

// Only the owner arena allocation and row publication are fixture code. Both
// directory bindings, Runtime domain open, and Actor binding authentication
// execute the production providers. This does not prove Actor activation.
func TestLinuxX64ActorTypedOwnerBindAuthenticatesRuntime(t *testing.T) {
	full, err := BuildLinuxX64V2FullObject()
	if err != nil {
		t.Fatal(err)
	}
	root := maintenanceExactRootProbeForTest(t, full)
	for _, surface := range []bool{false, true} {
		t.Run(fmt.Sprintf("surface-%v", surface), func(t *testing.T) {
			maintenance, err := BuildLinuxX64ActorMaintenanceObject(surface)
			if err != nil {
				t.Fatal(err)
			}
			main := actorTypedOwnerBindMainForTest(t, root, nil)
			path := linkMemoryRuntimeObjectsForTest(t, "actor-bind", main, full, maintenance)
			runLifecycleConcurrentRoundForTest(t, path, 0)
		})
	}
}

func TestLinuxX64ActorTypedOwnerBindRejectsSubstitution(t *testing.T) {
	full, err := BuildLinuxX64V2FullObject()
	if err != nil {
		t.Fatal(err)
	}
	maintenance, err := BuildLinuxX64ActorMaintenanceObject(false)
	if err != nil {
		t.Fatal(err)
	}
	root := maintenanceExactRootProbeForTest(t, full)
	stale := runtimeabi.MemoryRuntimeV2StatusStaleHandle
	invalid := runtimeabi.MemoryRuntimeV2StatusInvalidArgument
	for _, test := range []actorBindMutationForTest{
		{"descriptor-mask", "descriptor", 8, uint64(2)<<32 | 1, invalid},
		{"descriptor-zero-base", "descriptor", 16, 0, invalid},
		{"descriptor-interior-base", "descriptor", 16, 1, invalid},
		{"descriptor-wrapped-extent", "descriptor", 16, ^uint64(63), invalid},
		{"descriptor-zero-generation", "descriptor", 24, 0, invalid},
		{"descriptor-process-generation", "descriptor", 24, 1, stale},
		{"descriptor-truncated-generation", "descriptor", 24, 7, stale},
		{"descriptor-row-bytes", "descriptor", 32, uint64(512)<<32 | 3670016, invalid},
		{"descriptor-count", "descriptor", 40, uint64(8)<<32 | 4095, invalid},
		{"descriptor-state-offset", "descriptor", 40, 4096, invalid},
		{"descriptor-pair-offset", "descriptor", 48, uint64(16) << 32, invalid},
		{"descriptor-profile", "descriptor", 56, uint64(2)<<32 | 472, invalid},
		{"descriptor-digest", "descriptor", 64, 0, invalid},
		{"runtime-unbound", "directory",
			linuxX64MemoryTypedOwnerDirectoryBoundMaskOffset, 0, stale},
		{"runtime-entry-binding", "entry", 0, uint64(1)<<32 | 1, stale},
		{"runtime-entry-generation", "entry", 0, uint64(2)<<32 | 2, stale},
		{"runtime-entry-reserved", "entry", 0, uint64(1)<<32 | 10, stale},
		{"runtime-entry-class", "entry", 8, uint64(32)<<32 | 2, stale},
		{"runtime-entry-mask", "entry", 8, uint64(6)<<32 | 4, stale},
		{"runtime-entry-null", "entry", 16, 0, stale},
		{"runtime-entry-interior", "entry", 16, 1, stale},
		{"runtime-entry-overflow", "entry", 16, ^uint64(63), stale},
		{"runtime-entry-arena-generation", "entry", 24, 2, stale},
		{"runtime-entry-shape", "entry", 32, uint64(64)<<32 | 256, stale},
		{"runtime-entry-digest", "entry", 64, 0, stale},
		{"runtime-row-initializing", "row", 0, uint64(2)<<32 | 1, stale},
		{"runtime-row-quiescing", "row", 0, uint64(2)<<32 | 3, stale},
		{"runtime-row-wrong-handle", "row", 0, uint64(1)<<32 | 2, stale},
		{"runtime-row-generation", "row", 8, 7, stale},
		{"runtime-row-zero-domain", "row", 16, 0, stale},
		{"runtime-row-zero-authority", "row", 24, 0, stale},
		{"runtime-row-stale-domain", "row", 16, uint64(3)<<32 | 1, stale},
		{"runtime-row-stale-authority", "row", 24, uint64(9)<<32 | 1, stale},
		{"runtime-row-authority-ordinal", "row", 24, uint64(1)<<32 | 2, stale},
		{"runtime-row-process-domain", "row", 16,
			runtimeabi.MemoryProcessRootDomainHandleV2, stale},
		{"runtime-row-digest", "row", 32, 0, stale},
		{"runtime-domain-closing", "domain", 0, uint64(2)<<32 | 3, stale},
		{"runtime-domain-kind", "domain", 32, uint64(6)<<32 | 3, stale},
		{"runtime-domain-handle", "domain", 40, 2, stale},
		{"runtime-domain-generation", "domain", 48, 7, stale},
		{"runtime-domain-budget", "domain", 56, 1, stale},
		{"runtime-domain-parent", "domain", 16, 0, stale},
		{"runtime-domain-parent-authority", "domain", 24, 0, stale},
		{"runtime-authority-state", "authority", 0, uint64(1)<<32 | 3, stale},
		{"runtime-authority-domain", "authority", 8, 0, stale},
		{"runtime-authority-provider", "authority", 16, 0, stale},
		{"runtime-authority-epoch", "authority", 24, 0, stale},
		{"runtime-authority-digest", "authority", 32, 0, stale},
	} {
		t.Run(test.name, func(t *testing.T) {
			main := actorTypedOwnerBindMainForTest(t, root, &test)
			path := linkMemoryRuntimeObjectsForTest(t, test.name, main, full, maintenance)
			runLifecycleConcurrentRoundForTest(t, path, 0)
		})
	}
}

func actorTypedOwnerBindMainForTest(
	t *testing.T, root maintenanceRootProbeForTest, mutation *actorBindMutationForTest,
	exercises ...func(*x64.Emitter, *[]tobj.Reloc, *[]int),
) *tobj.Object {
	t.Helper()
	e := &x64.Emitter{}
	var relocs []tobj.Reloc
	var done []int
	emitMaintenanceTestPrologue(e)
	emitInitCallForTest(e, &relocs)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 1, &done)
	emitMaintenanceLoadExactRootForTest(e, &relocs, root)
	emitTestMovRegReg(e, testRegR15, testRegRax)
	shape, _ := runtimeabi.MemoryTypedOwnerArenaDescriptorForClassV2(
		runtimeabi.MemoryTypedOwnerResolverRuntimeV2, 1,
	)
	emitLifecycleMmapForTest(e, shape.ArenaBytes)
	emitLifecycleMmapCheckForTest(e, 2, &done)
	emitTestMovRegReg(e, testRegR12, testRegRax)
	emitActorBindDescriptorForTest(e, shape, testRegR12, 1)
	emitMaintenanceTypedOwnerBindCallForTest(e, &relocs)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 3, &done)
	emitTestMovRegReg(e, testRegRdi, testRegR12)
	e.AddRdiImm32(128)
	e.MovRaxImm64(uint64(2)<<32 | 1)
	e.MovMem64RdiDispRax(0)
	e.MovRaxImm64(actorBindGenerationForTest)
	e.MovMem64RdiDispRax(8)
	profile, err := tobj.NewObjectRequirementProfileV1("linux-x64",
		tobj.ObjectRequirementKernelMemrtV1|tobj.ObjectRequirementOwnerActorTaskV1)
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range profile.Rows {
		if row.Kind == tobj.ObjectContractActorRuntimeIntegratedV1 {
			emitMemoryRuntimeDigestAtRdi(e, row.Digest, 32)
		}
	}
	emitTestMovRegImm64(e, testRegRdi, runtimeabi.MemoryProcessRootDomainHandleV2)
	emitTestMovRegImm64(e, testRegRsi, linuxX64MemoryProcessAllocatorAuthorityHandle)
	e.MovEdxImm32(uint32(runtimeabi.MemoryDomainExternalV2))
	e.MovEcxImm32(uint32(runtimeabi.MemoryDomainOwnerRuntimeV2))
	emitTestMovRegImm64(e, testRegR8, 3)
	emitTestMovRegImm64(e, testRegR9, actorBindGenerationForTest)
	emitDomainOpenStackTailForTest(e, &relocs, 536870912)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 4, &done)
	emitTestMovRegReg(e, testRegR14, testRegRdx)
	emitTestMovRegReg(e, testRegRbx, testRegRcx)
	emitTestMovRegReg(e, testRegRdi, testRegR12)
	e.MovMem32RdiDispImm32(128, 2) // release Runtime handle 3 ACTIVE
	shape, _ = runtimeabi.MemoryTypedOwnerArenaDescriptorForClassV2(
		runtimeabi.MemoryTypedOwnerResolverActorTaskV2, actorBindGenerationForTest,
	)
	emitLifecycleMmapForTest(e, shape.ArenaBytes)
	emitLifecycleMmapCheckForTest(e, 5, &done)
	emitTestMovRegReg(e, testRegR13, testRegRax)
	emitActorBindDescriptorForTest(e, shape, testRegR13, actorBindGenerationForTest)
	if mutation != nil {
		emitActorBindMutationAddressForTest(e, mutation)
		e.MovRaxFromRdiDisp(0)
		e.MovMem64RspDispRax(96)
		e.MovRaxImm64(mutation.value)
		e.MovMem64RdiDispRax(0)
		emitMaintenanceTypedOwnerBindCallForTest(e, &relocs)
		emitLifecycleStatusCheckForTest(e, mutation.status, 6, &done)
		emitActorBindMutationAddressForTest(e, mutation)
		e.MovRaxFromRspDisp(96)
		e.MovMem64RdiDispRax(0)
		emitActorBindPublicationCheckForTest(e, false, &done)
	}
	emitMaintenanceTypedOwnerBindCallForTest(e, &relocs)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK, 7, &done)
	emitActorBindPublicationCheckForTest(e, true, &done)
	// Duplicate binding must preserve the exact bytes and release both locks.
	emitMaintenanceTypedOwnerBindCallForTest(e, &relocs)
	emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusStaleHandle, 8, &done)
	emitActorBindPublicationCheckForTest(e, true, &done)
	for _, exercise := range exercises {
		exercise(e, &relocs, &done)
	}
	// The mappings remain alive until this fixture process exits. This test
	// does not claim the separate Actor shutdown/freeze protocol is implemented.
	emitMaintenanceTestEpilogue(e, done)
	main := memoryRuntimeMainObjectForTest(e.Buf, relocs)
	main.RequirementProfile = &profile
	return main
}

func emitActorBindDescriptorForTest(
	e *x64.Emitter, shape runtimeabi.MemoryTypedOwnerArenaDescriptorV2,
	base byte, generation uint64,
) {
	for _, field := range []struct {
		offset int32
		value  uint64
	}{
		{0, uint64(96)<<32 | 2},
		{8, uint64(shape.OwnerKindMask)<<32 | uint64(shape.ResolverClass)},
		{24, generation}, {32, uint64(shape.RowBytes)<<32 | uint64(shape.ArenaBytes)},
		{40, uint64(shape.StateOffset)<<32 | uint64(shape.RowCount)},
		{48, uint64(shape.DomainOffset)<<32 | uint64(shape.GenerationOffset)},
		{56, uint64(shape.ResolverProfile)<<32 | uint64(shape.AuthorityOffset)},
	} {
		emitMaintenanceDescriptorQword(e, field.offset, field.value)
	}
	emitTestMovRegReg(e, testRegRax, base)
	e.MovMem64RspDispRax(16)
	for word := 0; word < 4; word++ {
		emitMaintenanceDescriptorQword(e, int32(64+word*8),
			binary.LittleEndian.Uint64(shape.LayoutDigest[word*8:(word+1)*8]))
	}
}

func emitActorBindMutationAddressForTest(e *x64.Emitter, m *actorBindMutationForTest) {
	switch m.target {
	case "descriptor":
		e.Emit(0x48, 0x89, 0xe7) // mov rdi, rsp
	case "row":
		emitTestMovRegReg(e, testRegRdi, testRegR12)
		e.AddRdiImm32(128)
	case "entry", "directory":
		emitTestMovRegReg(e, testRegRdi, testRegR15)
		e.AddRdiImm32(linuxX64MemoryRootTypedOwnerDirectoryOffset)
		if m.target == "entry" {
			e.AddRdiImm32(linuxX64MemoryTypedOwnerDirectoryEntriesOffset +
				3*linuxX64MemoryTypedOwnerDirectoryEntryBytes)
		}
	case "domain", "authority":
		emitTestMovRegReg(e, testRegRax, testRegR14)
		e.Emit(0x89, 0xc0) // mov eax, eax: low ordinal
		e.SubEaxImm32(1)
		emitTestMovRegReg(e, testRegRdi, testRegR15)
		if m.target == "domain" {
			e.ShlRaxImm8(7)
			e.AddRaxImm32(4096)
			e.MovRdxFromRdiDisp(linuxX64MemoryRootDomainArenaOffset)
		} else {
			e.ShlRaxImm8(6)
			e.MovRdxFromRdiDisp(linuxX64MemoryRootAllocatorAuthorityArenaOffset)
		}
		e.AddRaxRdx()
		e.MovRdiRax()
	default:
		panic("unknown Actor binding mutation target")
	}
	e.AddRdiImm32(m.offset)
}

func emitActorBindPublicationCheckForTest(e *x64.Emitter, bound bool, done *[]int) {
	emitTestMovRegReg(e, testRegRdi, testRegR15)
	emitDomainCmpDwordAtRdi(e, linuxX64MemoryRootWorkerRegistryLockOffset, 0)
	check := func(at int) {
		emitLifecycleFailureForTest(e, 9, done)
		patchMemoryRuntimeJump(e, at, len(e.Buf))
	}
	check(e.JzRel32())
	e.AddRdiImm32(linuxX64MemoryRootTypedOwnerDirectoryOffset)
	e.MovRaxFromRdiDisp(linuxX64MemoryTypedOwnerDirectoryControlOffset)
	emitDomainMovRdxImm64(e, uint64(1)<<32|1)
	e.Emit(0x48, 0x39, 0xd0)
	check(e.JzRel32())
	mask := int32(8)
	control := uint64(1) << 32
	if bound {
		mask |= 1
		control |= 2
	}
	e.MovRaxFromRdiDisp(linuxX64MemoryTypedOwnerDirectoryBoundMaskOffset)
	e.CmpRaxImm32(mask)
	check(e.JzRel32())
	e.AddRdiImm32(linuxX64MemoryTypedOwnerDirectoryEntriesOffset)
	for offset := int32(0); offset < linuxX64MemoryTypedOwnerDirectoryEntryBytes; offset += 8 {
		e.MovRaxFromRdiDisp(offset)
		if offset == 0 {
			emitDomainMovRdxImm64(e, control)
		} else if bound && offset < 96 {
			e.MovRdxFromRspDisp(offset)
		} else {
			e.XorEdxEdx()
		}
		e.Emit(0x48, 0x39, 0xd0)
		check(e.JzRel32())
	}
}
