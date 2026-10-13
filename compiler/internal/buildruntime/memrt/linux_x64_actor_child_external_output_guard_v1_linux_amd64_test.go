//go:build linux && amd64

package memrt

import (
	"testing"

	"tetra_language/compiler/internal/backend/x64"
	"tetra_language/compiler/internal/format/tobj"
	"tetra_language/compiler/internal/runtimeabi"
)

// The selected caller must separately prove output writability and absence
// of aliases with every other live arena. This fixture proves only the local
// guards for the source-derived regions enumerated by zeroCreateOutputV1.
func TestLinuxX64ActorChildRejectsAuthenticatedOutputRanges(t *testing.T) {
	full, err := BuildLinuxX64V2FullObject()
	if err != nil {
		t.Fatal(err)
	}
	root := maintenanceExactRootProbeForTest(t, full)
	maintenance, err := BuildLinuxX64ActorMaintenanceObject(false)
	if err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{
		"root-slot", "root", "domain-arena", "authority-arena",
		"runtime-owner-arena", "lifecycle-bss", "ledger-header", "ledger-last-row",
	} {
		t.Run(target, func(t *testing.T) {
			child := actorChildInstrumentedForTest(t, false)
			child.Symbols = append(child.Symbols, tobj.Symbol{
				Name: actorChildFixtureLedgerV1, Section: tobj.SymbolSectionDataV1,
				Offset: actorChildFixtureLedgerOffsetV1,
			})
			main := actorTypedOwnerBindMainForTest(t, root, nil,
				func(e *x64.Emitter, relocs *[]tobj.Reloc, done *[]int) {
					emitActorChildInjectRootPhaseForTest(e, relocs)
					switch target {
					case "root-slot", "lifecycle-bss", "ledger-header", "ledger-last-row":
						name := actorChildFixtureRootSlotV1
						if target == "lifecycle-bss" {
							name = actorChildFixturePhaseV1
						} else if target == "ledger-header" || target == "ledger-last-row" {
							name = actorChildFixtureLedgerV1
						}
						at := e.LeaRaxRipDisp()
						*relocs = append(*relocs, tobj.Reloc{
							Kind: tobj.RelocDataDisp32, At: uint32(at), Name: name,
						})
						if target == "ledger-header" {
							e.AddRaxImm32(88) // unused header qword, seeded below
						} else if target == "ledger-last-row" {
							e.AddRaxImm32(runtimeabi.MemoryActorChildLedgerBytesV1 - 8)
						}
					case "root":
						emitTestMovRegReg(e, testRegRax, testRegR15)
						e.AddRaxImm32(linuxX64MemoryRootGenerationOffset)
					case "domain-arena", "authority-arena":
						emitTestMovRegReg(e, testRegRdi, testRegR15)
						if target == "domain-arena" {
							e.MovRaxFromRdiDisp(linuxX64MemoryRootDomainArenaOffset)
						} else {
							e.MovRaxFromRdiDisp(linuxX64MemoryRootAllocatorAuthorityArenaOffset)
							e.AddRaxImm32(linuxX64MemoryRootAllocatorAuthorityArenaSize - 8)
						}
					case "runtime-owner-arena":
						emitTestMovRegReg(e, testRegRax, testRegR12)
						e.AddRaxImm32(2 * 64) // active Runtime handle-3 row
					}
					if target == "ledger-header" || target == "ledger-last-row" ||
						target == "authority-arena" {
						e.MovRdiRax()
						e.MovRaxImm64(0x6c65646765724d31)
						e.MovMem64RdiDispRax(0)
						e.MovRaxRdi()
					}
					e.MovMem64RspDispRax(80)
					e.MovRdiRax()
					e.MovRaxFromRdiDisp(0)
					e.TestRaxRax()
					nonzero := e.JnzRel32()
					emitLifecycleFailureForTest(e, 70, done)
					patchMemoryRuntimeJump(e, nonzero, len(e.Buf))
					e.MovMem64RspDispRax(88)
					emitTestMovRegReg(e, testRegRdi, testRegR14)
					emitTestMovRegReg(e, testRegRsi, testRegRbx)
					emitTestMovRegImm64(e, testRegRdx, actorBindGenerationForTest)
					e.MovEcxImm32(1)
					emitTestMovRegRsp(e, testRegR8, 80)
					emitRuntimeCallForTest(e, relocs, runtimeabi.MemoryActorChildCreateV1Symbol)
					emitLifecycleStatusCheckForTest(e,
						runtimeabi.MemoryRuntimeV2StatusInvalidArgument, 71, done)
					emitTestMovRegRsp(e, testRegRdi, 80)
					e.MovRaxFromRdiDisp(0)
					e.MovRdxFromRspDisp(88)
					e.Emit(0x48, 0x39, 0xd0) // cmp protected qword, saved qword
					unchanged := e.JzRel32()
					emitLifecycleFailureForTest(e, 72, done)
					patchMemoryRuntimeJump(e, unchanged, len(e.Buf))
					emitActorChildDomainCountersForTest(e, 0, 0, 73, done)
					at := e.LeaRaxRipDisp()
					*relocs = append(*relocs, tobj.Reloc{
						Kind: tobj.RelocDataDisp32, At: uint32(at), Name: actorChildFixtureLedgerV1,
					})
					e.MovRdiRax()
					e.MovRaxFromRdiDisp(runtimeabi.MemoryActorChildHeaderStateOffsetV1)
					e.TestRaxRax()
					empty := e.JzRel32()
					emitLifecycleFailureForTest(e, 74, done)
					patchMemoryRuntimeJump(e, empty, len(e.Buf))
					emitActorChildCloseAfterAbortForTest(e, relocs, done)
				})
			path := linkMemoryRuntimeObjectsForTest(t, "actor-child-out-range-"+target,
				main, full, maintenance, child)
			runLifecycleConcurrentRoundForTest(t, path, 0)
		})
	}
}

func TestLinuxX64ActorChildOutputOverflowAndAdjacentSuccess(t *testing.T) {
	full, err := BuildLinuxX64V2FullObject()
	if err != nil {
		t.Fatal(err)
	}
	root := maintenanceExactRootProbeForTest(t, full)
	maintenance, err := BuildLinuxX64ActorMaintenanceObject(false)
	if err != nil {
		t.Fatal(err)
	}
	child := actorChildInstrumentedForTest(t, false)
	main := actorTypedOwnerBindMainForTest(t, root, nil,
		func(e *x64.Emitter, relocs *[]tobj.Reloc, done *[]int) {
			emitActorChildInjectRootPhaseForTest(e, relocs)
			emitTestMovRegReg(e, testRegRdi, testRegR14)
			emitTestMovRegReg(e, testRegRsi, testRegRbx)
			emitTestMovRegImm64(e, testRegRdx, actorBindGenerationForTest)
			e.MovEcxImm32(1)
			emitTestMovRegImm64(e, testRegR8, ^uint64(7))
			emitRuntimeCallForTest(e, relocs, runtimeabi.MemoryActorChildCreateV1Symbol)
			emitLifecycleStatusCheckForTest(e,
				runtimeabi.MemoryRuntimeV2StatusInvalidArgument, 80, done)
			emitActorChildDomainCountersForTest(e, 0, 0, 81, done)
			// The fixture output begins at the first byte after the ledger.
			emitActorChildCreateKindForTest(e, relocs, 1,
				runtimeabi.MemoryActorChildCreateV1Symbol)
			emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK,
				82, done)
			emitActorChildDomainCountersForTest(e, 262144, 1, 83, done)
			emitActorChildTokenCallForTest(e, relocs, 1,
				runtimeabi.MemoryActorChildAbortV1Symbol)
			emitLifecycleStatusCheckForTest(e, runtimeabi.MemoryRuntimeV2StatusOK,
				84, done)
			emitActorChildDomainCountersForTest(e, 0, 0, 85, done)
			emitActorChildCloseAfterAbortForTest(e, relocs, done)
		})
	path := linkMemoryRuntimeObjectsForTest(t, "actor-child-out-overflow-adjacent",
		main, full, maintenance, child)
	runLifecycleConcurrentRoundForTest(t, path, 0)
}

func TestLinuxX64ActorChildAuthenticationLeavesStackOutputUntouched(t *testing.T) {
	full, err := BuildLinuxX64V2FullObject()
	if err != nil {
		t.Fatal(err)
	}
	root := maintenanceExactRootProbeForTest(t, full)
	maintenance, err := BuildLinuxX64ActorMaintenanceObject(false)
	if err != nil {
		t.Fatal(err)
	}
	for _, seed := range []uint64{0, 0x8877665544332211} {
		name := "rax-zero"
		if seed != 0 {
			name = "rax-nonzero"
		}
		t.Run(name, func(t *testing.T) {
			child := actorChildInstrumentedForTest(t, false)
			main := actorTypedOwnerBindMainForTest(t, root, nil,
				func(e *x64.Emitter, relocs *[]tobj.Reloc, done *[]int) {
					emitActorChildInjectRootPhaseForTest(e, relocs)
					for offset := int32(0); offset < runtimeabi.MemoryActorChildOutBytesV1; offset += 8 {
						e.MovRaxImm64(0x617574686f757430 + uint64(offset))
						e.MovMem64RspDispRax(offset)
					}
					emitTestMovRegReg(e, testRegRdi, testRegR14)
					emitTestMovRegReg(e, testRegRsi, testRegRbx)
					emitTestMovRegImm64(e, testRegRdx, actorBindGenerationForTest+1)
					e.MovEcxImm32(1)
					e.LeaR8RspDisp(0)
					e.MovRaxImm64(seed)
					emitRuntimeCallForTest(e, relocs, runtimeabi.MemoryActorChildCreateV1Symbol)
					emitLifecycleStatusCheckForTest(e,
						runtimeabi.MemoryRuntimeV2StatusStaleHandle, 91, done)
					for offset := int32(0); offset < runtimeabi.MemoryActorChildOutBytesV1; offset += 8 {
						e.MovRaxFromRspDisp(offset)
						emitTestMovRegImm64(e, testRegRdx,
							0x617574686f757430+uint64(offset))
						e.Emit(0x48, 0x39, 0xd0)
						unchanged := e.JzRel32()
						emitLifecycleFailureForTest(e, 92, done)
						patchMemoryRuntimeJump(e, unchanged, len(e.Buf))
					}
					emitActorChildDomainCountersForTest(e, 0, 0, 93, done)
					emitActorChildCloseAfterAbortForTest(e, relocs, done)
				})
			path := linkMemoryRuntimeObjectsForTest(t, "actor-child-auth-stack-"+name,
				main, full, maintenance, child)
			runLifecycleConcurrentRoundForTest(t, path, 0)
		})
	}
}
