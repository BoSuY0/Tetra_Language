//go:build linux && amd64

package memrt

import (
	"bytes"
	"testing"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

// The caller abandons construction after all six rows have been marked
// initialized, but before the one exposure latch commits. This is a fixture
// failure point; the aborts and accounting checks run against real Memory.
func TestLinuxX64ActorChildAllInitializedBeforeCommitRollback(t *testing.T) {
	full, err := BuildLinuxX64V2FullObject()
	if err != nil {
		t.Fatal(err)
	}
	before, err := tobj.MarshalObject(full)
	if err != nil {
		t.Fatal(err)
	}
	root := maintenanceExactRootProbeForTest(t, full)
	child := actorChildInstrumentedForTest(t, false)
	maintenance, err := BuildLinuxX64ActorMaintenanceObject(false)
	if err != nil {
		t.Fatal(err)
	}
	main := actorTypedOwnerBindMainForTest(t, root, nil,
		func(e *x64.Emitter, relocs *[]tobj.Reloc, done *[]int) {
			emitActorChildInjectRootPhaseForTest(e, relocs)
			var charged uint32
			for kind := 1; kind <= runtimeabi.MemoryActorChildCountV1; kind++ {
				descriptor, _ := runtimeabi.MemoryActorChildDescriptorForKindV1(
					runtimeabi.MemoryActorChildKindV1(kind))
				emitActorChildCreateKindForTest(e, relocs, kind,
					runtimeabi.MemoryActorChildCreateV1Symbol)
				emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK,
					uint32(10+kind), done)
				charged += uint32(descriptor.Extent)
				emitActorChildTokenCallForTest(e, relocs, kind,
					runtimeabi.MemoryActorChildMarkInitializedV1Symbol)
				emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK,
					uint32(20+kind), done)
			}
			emitActorChildDomainCountersForTest(e, charged,
				runtimeabi.MemoryActorChildCountV1, 30, done)
			for kind := runtimeabi.MemoryActorChildCountV1; kind >= 1; kind-- {
				descriptor, _ := runtimeabi.MemoryActorChildDescriptorForKindV1(
					runtimeabi.MemoryActorChildKindV1(kind))
				emitActorChildTokenCallForTest(e, relocs, kind,
					runtimeabi.MemoryActorChildAbortV1Symbol)
				emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK,
					uint32(40+kind), done)
				charged -= uint32(descriptor.Extent)
				emitActorChildDomainCountersForTest(e, charged, uint32(kind-1),
					uint32(50+kind), done)
			}
			emitActorChildTokenCallForTest(e, relocs, 1,
				runtimeabi.MemoryActorChildAbortV1Symbol)
			emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusStaleHandle,
				60, done)
			emitActorChildCloseAfterAbortForTest(e, relocs, done)
		})
	path := linkMemoryRuntimeObjectsForTest(t, "actor-child-all-initialized-abort",
		main, full, maintenance, child)
	runLifecycleConcurrentRoundForTest(t, path, 0)
	after, err := tobj.MarshalObject(full)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatal("all-initialized rollback changed the full Memory provider")
	}
}

func emitActorChildPhaseAddressForTest(e *x64.Emitter, relocs *[]tobj.Reloc) {
	at := e.LeaRaxRipDisp()
	*relocs = append(*relocs, tobj.Reloc{Kind: tobj.RelocDataDisp32,
		At: uint32(at), Name: actorChildFixturePhaseV1})
	e.MovRdiRax()
}

// The private authority is a test-only Data record. Mutations here exercise
// the emitted gate, but cannot prove a selected hidden Memory authority site.
func TestLinuxX64ActorChildRejectsPhaseTIDAndFullGeneration(t *testing.T) {
	full, err := BuildLinuxX64V2FullObject()
	if err != nil {
		t.Fatal(err)
	}
	root := maintenanceExactRootProbeForTest(t, full)
	child := actorChildInstrumentedForTest(t, false)
	maintenance, err := BuildLinuxX64ActorMaintenanceObject(false)
	if err != nil {
		t.Fatal(err)
	}
	main := actorTypedOwnerBindMainForTest(t, root, nil,
		func(e *x64.Emitter, relocs *[]tobj.Reloc, done *[]int) {
			emitActorChildInjectRootPhaseForTest(e, relocs)
			emitActorChildPhaseAddressForTest(e, relocs)
			e.MovRaxImm64(linuxX64MemoryLifecycleControlQuiescing)
			e.MovMem64RdiDispRax(0)
			emitActorChildCreateCallForTest(e, relocs)
			emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusShutDown,
				61, done)
			emitActorChildPhaseAddressForTest(e, relocs)
			e.MovRaxImm64(linuxX64MemoryLifecycleControlActive)
			e.MovMem64RdiDispRax(0)
			e.MovEaxFromRdiDisp(linuxX64MemoryLifecycleAuthorityMainTIDOffset)
			e.AddEaxImm32(1)
			e.MovMem32RdiDispEax(linuxX64MemoryLifecycleAuthorityMainTIDOffset)
			emitActorChildCreateCallForTest(e, relocs)
			emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusStaleHandle,
				62, done)
			emitActorChildPhaseAddressForTest(e, relocs)
			e.MovEaxImm32(linuxSysGettid)
			e.Syscall()
			e.MovMem32RdiDispEax(linuxX64MemoryLifecycleAuthorityMainTIDOffset)
			emitTestMovRegReg(e, testRegRdi, testRegR14)
			emitTestMovRegReg(e, testRegRsi, testRegRbx)
			emitTestMovRegImm64(e, testRegRdx, actorBindGenerationForTest+1)
			e.MovEcxImm32(uint32(runtimeabi.MemoryActorChildSidecarV1))
			e.LeaR8RspDisp(0)
			emitRuntimeCallForTest(e, relocs, runtimeabi.MemoryActorChildCreateV1Symbol)
			e.CmpRaxImm32(int32(runtimeabi.MemoryRuntimeV2StatusStaleHandle))
			staleOwner := e.JzRel32()
			e.AddEaxImm32(100)
			*done = append(*done, e.JmpRel32())
			patchMemoryRuntimeJump(e, staleOwner, len(e.Buf))
			emitActorChildCreateCallForTest(e, relocs)
			emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK,
				64, done)
			e.MovRaxFromRspDisp(runtimeabi.MemoryActorChildOutMappingGenerationV1)
			emitTestMovRegImm64(e, testRegRdx, 1<<32)
			e.Emit(0x48, 0x39, 0xd0)
			wide := e.JaRel32()
			emitLifecycleFailureForTest(e, 65, done)
			patchMemoryRuntimeJump(e, wide, len(e.Buf))
			e.MovRaxFromRspDisp(runtimeabi.MemoryActorChildOutTokenOffsetV1)
			emitTestMovRegImm64(e, testRegRdx, 1<<40)
			e.AddRaxRdx()
			e.MovRdiRax()
			emitRuntimeCallForTest(e, relocs, runtimeabi.MemoryActorChildMarkInitializedV1Symbol)
			emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusStaleHandle,
				66, done)
			emitTestMovRegRsp(e, testRegRdi, runtimeabi.MemoryActorChildOutTokenOffsetV1)
			emitRuntimeCallForTest(e, relocs, runtimeabi.MemoryActorChildAbortV1Symbol)
			emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK,
				67, done)
			emitActorChildDomainCountersForTest(e, 0, 0, 68, done)
			emitActorChildCloseAfterAbortForTest(e, relocs, done)
		})
	path := linkMemoryRuntimeObjectsForTest(t, "actor-child-gate-refusal",
		main, full, maintenance, child)
	runLifecycleConcurrentRoundForTest(t, path, 0)
}

const actorChildFixtureLedgerV1 = "actor_child_fixture_ledger_v1"

// A caller's aligned output pointer must not be allowed to erase the private
// root slot or ledger while its owner generation is being rejected. The
// fixture exposes only those exact child-Data addresses for this mutation.
func TestLinuxX64ActorChildRejectsProtectedOutputAlias(t *testing.T) {
	full, err := BuildLinuxX64V2FullObject()
	if err != nil {
		t.Fatal(err)
	}
	root := maintenanceExactRootProbeForTest(t, full)
	maintenance, err := BuildLinuxX64ActorMaintenanceObject(false)
	if err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{"root", "ledger"} {
		t.Run(target, func(t *testing.T) {
			child := actorChildInstrumentedForTest(t, false)
			child.Symbols = append(child.Symbols, tobj.Symbol{
				Name: actorChildFixtureLedgerV1, Section: tobj.SymbolSectionDataV1,
				Offset: actorChildFixtureLedgerOffsetV1,
			})
			main := actorTypedOwnerBindMainForTest(t, root, nil,
				func(e *x64.Emitter, relocs *[]tobj.Reloc, done *[]int) {
					emitActorChildInjectRootPhaseForTest(e, relocs)
					if target == "ledger" {
						emitActorChildCreateKindForTest(e, relocs, 1,
							runtimeabi.MemoryActorChildCreateV1Symbol)
						emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK,
							70, done)
					}
					name := actorChildFixtureRootSlotV1
					kind := uint32(1)
					if target == "ledger" {
						name = actorChildFixtureLedgerV1
						kind = 2
					}
					emitTestMovRegReg(e, testRegRdi, testRegR14)
					emitTestMovRegReg(e, testRegRsi, testRegRbx)
					emitTestMovRegImm64(e, testRegRdx, actorBindGenerationForTest+1)
					e.MovEcxImm32(kind)
					at := e.LeaRaxRipDisp()
					*relocs = append(*relocs, tobj.Reloc{Kind: tobj.RelocDataDisp32,
						At: uint32(at), Name: name})
					emitTestMovRegReg(e, testRegR8, testRegRax)
					emitRuntimeCallForTest(e, relocs, runtimeabi.MemoryActorChildCreateV1Symbol)
					emitTestMovRspReg(e, 80, testRegRax)
					at = e.LeaRaxRipDisp()
					*relocs = append(*relocs, tobj.Reloc{Kind: tobj.RelocDataDisp32,
						At: uint32(at), Name: name})
					e.MovRdiRax()
					e.MovRaxFromRdiDisp(0)
					if target == "root" {
						emitTestMovRegReg(e, testRegRdx, testRegR15)
						e.Emit(0x48, 0x39, 0xd0)
					} else {
						e.CmpRaxImm32(int32(runtimeabi.MemoryActorChildLedgerOpenV1))
					}
					protected := e.JzRel32()
					emitLifecycleFailureForTest(e, 71, done)
					patchMemoryRuntimeJump(e, protected, len(e.Buf))
					if target == "ledger" {
						e.MovRaxFromRdiDisp(runtimeabi.MemoryActorChildHeaderCreatedMaskOffsetV1)
						e.CmpRaxImm32(1)
						mask := e.JzRel32()
						emitLifecycleFailureForTest(e, 72, done)
						patchMemoryRuntimeJump(e, mask, len(e.Buf))
						emitActorChildDomainCountersForTest(e, 262144, 1, 73, done)
					} else {
						emitActorChildDomainCountersForTest(e, 0, 0, 74, done)
					}
					e.MovRaxFromRspDisp(80)
					emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusStaleHandle,
						75, done)
				})
			path := linkMemoryRuntimeObjectsForTest(t,
				"actor-child-out-alias-"+target, main, full, maintenance, child)
			runLifecycleConcurrentRoundForTest(t, path, 0)
		})
	}
}
